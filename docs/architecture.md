# Architecture & Formulas

`kvgate` is intentionally simple and deterministic: given a YAML budget config, a Hugging Face `config.json`, and an optional prompt/tool-schema file, it computes peak VRAM in binary GiB (`1024^3` bytes) with zero GPU calls and zero network requests.

## Package layout

```text
cmd/kvgate/        CLI entrypoint (init, inspect, check, diff, list, web, tui, version) and exit codes
internal/config/   Strict YAML parsing (KnownFields), defaults, bounds checks
internal/model/    HF config.json parsing (MHA, GQA, MQA, MLA, sliding window)
internal/tokens/   Offline prompt/tool-schema token heuristic + exact override
internal/budget/   GPU presets, memory math, KVG001-KVG008 rules, diff engine
internal/catalog/  Read-only fixture metadata and optional authenticated snapshots
internal/engine/   Versioned serving profiles and buffer assumptions
internal/optimize/ Bounded search with reproducible ranking and hard constraints
internal/deployment/ Static serving config generation and validation
internal/report/   table, json, markdown, and SARIF 2.1.0 formatters
internal/planner/  Interactive scenarios, comparisons, terminal dashboard and embedded web UI
```

## Memory sizing formulas

All VRAM capacities and outputs use binary units (`1 KiB = 1024 B`, `1 MiB = 1024^2 B`, `1 GiB = 1024^3 B`), matching PyTorch and vLLM reporting.

### 1. Model weights

```text
weight_bytes = params_b * 1e9 * bytes_per_weight_param
# Optional grouped layout overrides raw weight_bytes
groups = ceil(round(params_b * 1e9) / quant_group_size)
weight_bytes_grouped = groups * (ceil(quant_group_size * bytes_per_weight_param)
                                + quant_scale_bytes + quant_zero_bytes)
gpu_weight_bytes = weight_bytes - cpu_offload_gb * 1024^3
```

| `weight_dtype` | Bytes / param |
| --- | --- |
| `fp32` | `4.0` |
| `fp16`, `bf16` | `2.0` |
| `fp8`, `int8` | `1.0` |
| `int4` | `0.5` (raw, excluding group scales, zero points and unquantized layers) |

If `params_b` is omitted, `internal/model` uses a dense gated decoder approximation with family-specific handling for GPT-2, Falcon, Qwen3 and Mixtral. For each routed layer the expert and router term is `expert_count * hidden_size * (3 * expert_width + 1)`. All resident experts count. Other MoE layouts and nested text decoders require a total parameter override. See the [compatibility matrix](compatibility.md).

### 2. KV cache per token & sequence

Elements stored per token per layer depend on the attention layout:

- **MHA / GQA / MQA:** `num_key_value_heads * (head_dim + v_head_dim)` (`v_head_dim` defaults to `head_dim`; `num_key_value_heads` defaults to `num_attention_heads` with a warning).
- **MLA (`kv_lora_rank > 0`):** `kv_lora_rank + qk_rope_head_dim` (compressed latent cache sizing).

```text
effective_seq_len = max(max_model_len, prompt_tokens + output_tokens)
remaining_user_tokens = max(0, max_model_len - prompt_tokens - output_tokens)
rounded_seq_len   = ceil(effective_seq_len / block_size) * block_size
kv_bytes_per_seq  = (full_layers * rounded_seq_len + sliding_layers * rounded_window)
                    * kv_elements_per_token_per_layer
                    * bytes_per_kv_elem * kv_replication
kv_total_bytes    = kv_bytes_per_seq * concurrency
```

For sliding layers, round `min(effective_seq_len, sliding_window)` up to a block. Explicit `layer_types` take priority over window patterns and `max_window_layers`. The latter is treated as a count of full layers. Set `full_kv_cache: true` to reserve the full sequence across all layers.

With `tensor_parallel: true`, all devices form one group. Attention heads must split evenly across devices. KV heads must divide evenly or replicate evenly. Use `kv_replication = max(1, gpu_count / kv_heads)` with integer division and one logical KV head for compressed MLA. The default multiplier is one. All KV figures are aggregate sizes across devices.

### 3. Overhead buffer & peak VRAM

```text
global_buffer = overhead_gb * 1024^3 + total_vram_bytes * (overhead_pct / 100)
global_buffer += (communication_gb + draft_gb + lora_pool_gb) * 1024^3
overhead_bytes = global_buffer + sum(device_overhead_gb) * 1024^3
peak_bytes     = gpu_weight_bytes + kv_total_bytes + overhead_bytes
headroom_bytes = total_vram_bytes - peak_bytes
device_static = gpu_weight_bytes * weight_share + global_buffer / gpu_count
                + device_overhead_gb[i] * 1024^3
device_limit = floor((device_capacity_bytes - device_static) / (kv_bytes_per_seq / gpu_count))
max_safe_conc = max(0, min(device_limits))
```

`overhead_gb` (default `2.5`) and `overhead_pct` (default `0`) are explicit, configurable buffers covering CUDA context, activations, and allocator fragmentation.

### 4. Prompt token estimation

An exact prompt count bypasses files. Otherwise assemble the local files, tool schemas and optional template before applying a local WordLevel tokenizer or the labeled heuristic. See [inputs and limits](inputs.md).

## Interactive planning

The `web` and `tui` commands load inputs once at startup. They use the same `budget.Evaluate` and `budget.Diff` functions as the CLI. Without a config, the demo uses the bundled Llama 3 fixture, 8,192 tokens, a 1,024-token output reserve and 16 requests on one H100. The DeepSeek example supplies 671 billion parameters. Switching models resets the parameter override and context to the selected example's settings.

The forecast varies only concurrency. Its slope is the evaluated KV memory per request, and the intercept is weight memory plus overhead. A prompt that stays inside the reserved context can reduce available input without changing peak VRAM.

The fit suggestion searches for the greatest lower positive concurrency that passes all active gates. For fixed inputs, each rule is constant or becomes stricter as concurrency increases, so binary search suffices. A pinned baseline also applies the delta threshold. A failed prompt cap, for example, cannot be corrected by reducing concurrency.

## Gate rules & exit codes

| Rule | Scope | Trigger |
| --- | --- | --- |
| `KVG001` | `check`, `diff` | Any GPU exceeds its capacity |
| `KVG002` | `check`, `diff` | Busiest GPU exceeds `max_vram_pct` |
| `KVG003` | `check`, `diff` | `prompt_tokens + output_tokens > max_model_len` |
| `KVG004` | `check`, `diff` | `prompt_tokens > max_prompt_tokens` |
| `KVG005` | `check`, `diff` | `max_safe_concurrency < min_concurrency` |
| `KVG006` | `diff` | `delta_peak_pct > max_vram_delta_pct` |
| `KVG007` | `check`, `diff` | `cpu_offload_gb > cpu_budget_gb` |
| `KVG008` | `check`, `diff` | Busiest device exceeds its engine allocation |

Exit codes: `0` pass, `1` gate violation (`KVG001`-`KVG008`), `2` CLI/IO/parse/validation error.

## Known limitations

- Prefix caching, eviction policies, and dynamic batching queues are not modeled yet.
- KV and global buffers are evenly distributed. Explicit weight shares and per-device buffers model static placement. Add communication and replicated weight memory to the buffers.
- Group packing is flat and uniform. Individual tensor padding, mixed runtime formats and dynamic offload require separate allowances.
- `model_config` and `prompt_file` must be local files (no network fetches).
