# Architecture & Formulas

`kvgate` is intentionally simple and deterministic: given a YAML budget config, a Hugging Face `config.json`, and an optional prompt/tool-schema file, it computes peak VRAM in binary GiB (`1024^3` bytes) with zero GPU calls and zero network requests.

## Package layout

```text
cmd/kvgate/        CLI entrypoint (init, check, diff, version) and exit codes
internal/config/   Strict YAML parsing (KnownFields), defaults, bounds checks
internal/model/    HF config.json parsing (MHA, GQA, MQA, MLA, sliding window)
internal/tokens/   Offline prompt/tool-schema token heuristic + exact override
internal/budget/   GPU presets, memory math, KVG001-KVG006 rules, diff engine
internal/report/   table, json, markdown, and SARIF 2.1.0 formatters
```

## Memory sizing formulas

All VRAM capacities and outputs use binary units (`1 KiB = 1024 B`, `1 MiB = 1024^2 B`, `1 GiB = 1024^3 B`), matching PyTorch and vLLM reporting.

### 1. Model weights

```text
weight_bytes = params_b * 1e9 * bytes_per_weight_param
```

| `weight_dtype` | Bytes / param |
| --- | --- |
| `fp32` | `4.0` |
| `fp16`, `bf16` | `2.0` |
| `fp8`, `int8` | `1.0` |
| `int4` | `0.5` (raw; group scale/zero-point metadata adds ~5-15% in practice) |

If `params_b` is omitted, `internal/model` estimates dense SwiGLU decoder parameter count from `vocab_size`, `hidden_size`, `intermediate_size`, `num_hidden_layers`, attention dims, and `tie_word_embeddings`. MoE configs (`num_local_experts > 1` or `n_routed_experts > 1`) require explicit `params_b` in v0.1.

### 2. KV cache per token & sequence

Elements stored per token per layer depend on the attention layout:

- **MHA / GQA / MQA:** `num_key_value_heads * (head_dim + v_head_dim)` (`v_head_dim` defaults to `head_dim`; `num_key_value_heads` defaults to `num_attention_heads` with a warning).
- **MLA (`kv_lora_rank > 0`):** `kv_lora_rank + qk_rope_head_dim` (compressed latent cache sizing).

```text
effective_seq_len = max(max_model_len, prompt_tokens + output_tokens)
rounded_seq_len   = ceil(effective_seq_len / block_size) * block_size
kv_bytes_per_seq  = (full_layers * rounded_seq_len + sliding_layers * rounded_window)
                    * kv_elements_per_token_per_layer
                    * bytes_per_kv_elem
kv_total_bytes    = kv_bytes_per_seq * concurrency
```

When `sliding_window` is active (`use_sliding_window` not `false`), `max_window_layers` keeps that many layers at full sequence length and caps the remaining layers at `sliding_window` (rounded up to `block_size`).

### 3. Overhead buffer & peak VRAM

```text
overhead_bytes = overhead_gb * 1024^3 + total_vram_bytes * (overhead_pct / 100)
peak_bytes     = weight_bytes + kv_total_bytes + overhead_bytes
headroom_bytes = total_vram_bytes - peak_bytes
max_safe_conc  = floor((total_vram_bytes - weight_bytes - overhead_bytes) / kv_bytes_per_seq)
```

`overhead_gb` (default `2.5`) and `overhead_pct` (default `0`) are explicit, configurable buffers covering CUDA context, activations, and allocator fragmentation.

### 4. Prompt token estimation

When `prompt_tokens` is omitted, `internal/tokens` runs a deterministic offline heuristic based on words, digits, punctuation, newlines, and UTF-8 bytes. Output always marks heuristic counts as estimated.

## Gate rules & exit codes

| Rule | Scope | Trigger |
| --- | --- | --- |
| `KVG001` | `check`, `diff` | `peak_bytes > total_vram_bytes` |
| `KVG002` | `check`, `diff` | `vram_used_pct > max_vram_pct` |
| `KVG003` | `check`, `diff` | `prompt_tokens + output_tokens > max_model_len` |
| `KVG004` | `check`, `diff` | `prompt_tokens > max_prompt_tokens` |
| `KVG005` | `check`, `diff` | `max_safe_concurrency < min_concurrency` |
| `KVG006` | `diff` | `delta_peak_pct > max_vram_delta_pct` |

Exit codes: `0` pass, `1` gate violation (`KVG001`-`KVG006`), `2` CLI/IO/parse/validation error.

## Known v0.1 limitations

- Prefix caching, eviction policies, and dynamic batching queues are not modeled yet.
- Multi-GPU `gpu_count > 1` assumes ideal VRAM pooling without tensor-parallel communication buffers or replicated norms/embeddings.
- Quantization group-scale metadata for `int4` is noted as a warning rather than added automatically.
- `model_config` and `prompt_file` must be local files (no network fetches).
