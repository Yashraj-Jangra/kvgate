# kvgate

[![CI](https://github.com/Yashraj-Jangra/kvgate/actions/workflows/ci.yml/badge.svg)](https://github.com/Yashraj-Jangra/kvgate/actions/workflows/ci.yml)

CPU-only, offline-first CI/CD regression gate for LLM VRAM and KV-cache budgets. Runs on standard CI runners in under 2 seconds and fails pull requests before a model swap, quantization change, `max_model_len` bump, or system-prompt expansion exceeds a target GPU budget.

**Docs:** [Architecture & Formulas](docs/architecture.md) | [Roadmap](docs/roadmap.md) | [Project Brief](PROJECT_BRIEF.md) | [Contributing](CONTRIBUTING.md) | [Changelog](CHANGELOG.md) | [Security](SECURITY.md)

## Quick start

```powershell
# Build from source (Go 1.27+, only external dep: gopkg.in/yaml.v3)
go build -o kvgate.exe ./cmd/kvgate

# Write a starter config
.\kvgate.exe init

# Run a single budget check against the bundled example
.\kvgate.exe check --config examples/kvgate.yaml

# Compare base vs head (model swap, prompt growth, or separate YAML configs)
.\kvgate.exe diff --base-config examples/kvgate.yaml --head-model testdata/llama2-7b-mha.json --format table
.\kvgate.exe diff --base-config examples/kvgate.yaml --base-prompt testdata/system-prompt-base.txt --head-prompt testdata/system-prompt-head.txt --format markdown
```

## Sample output

`kvgate check --config examples/kvgate.yaml` (exit `0`):

```text
kvgate check: PASS
  Model           LlamaForCausalLM (GQA, 32L, kv_heads=8, head_dim=128)
  Weights         14.96 GiB (8.03B params [estimated] @ bf16)
  GPU Budget      80.00 GiB (h100-80gb x1)
  Sequence        eff=8192 rounded=8192 (max_model_len=8192, block_size=16)
  Prompt          58 tokens (est., KV/seq=8.0 MiB, remaining=8134)
  KV Cache        128.0 KiB/tok | 1024.0 MiB/seq | 16.00 GiB @ conc=16 (bf16)
  Overhead Buffer 2.50 GiB (fixed 2.50 GiB + 0.0% VRAM)
  Peak VRAM       33.46 / 80.00 GiB (41.8% used, headroom +46.54 GiB)
  Max Concurrency 62 sequences

Assumptions:
  - GPU preset h100-80gb: nominal 80 GiB HBM3 (usable ~79.6 GiB after ECC).
  - Parameter count: 8.03B (estimated from dense SwiGLU architecture dimensions; set params_b for exact weights).
  - Units: binary GiB (1 GiB = 1024^3 bytes), matching PyTorch/vLLM reporting.
  - Overhead buffer (2.50 GiB fixed + 0.0% of VRAM = 2.50 GiB) is a rough estimate for CUDA context, activations, and allocator fragmentation.
  - KV cache rounds effective sequence length (8192 -> 8192) up to engine block_size=16; prefix caching/eviction is not modeled.
  - Prompt tokens (58): estimated (offline heuristic: word/digit/punct/utf8-byte; not tokenizer-exact).
```

`kvgate diff --base-config examples/kvgate.yaml --head-model testdata/llama2-7b-mha.json --format table` (exit `1`):

```text
kvgate diff: FAIL
  Metric                             Base             Head            Delta
  ---------------------- ---------------- ---------------- ----------------
  Model                  LlamaForCausalLM LlamaForCausalLM                -
  Attention                           GQA              MHA                -
  Weights                       14.96 GiB        12.55 GiB        -2.41 GiB
  KV / seq                     1024.0 MiB       4096.0 MiB      +3072.0 MiB
  KV total                      16.00 GiB        64.00 GiB       +48.00 GiB
  Peak VRAM                     33.46 GiB        79.05 GiB       +45.59 GiB
  Budget used                      41.8 %           98.8 %         +57.0 pp
  Max safe conc.                       62               16              -46
  Prompt tokens                        58               58               +0
  Peak delta pct: +136.27% (threshold: 5.00%)

Violations:
  - [KVG002] VRAM utilization 98.8% exceeds max_vram_pct 90.0%
  - [KVG006] peak VRAM increased by +136.27% (+45.59 GiB), exceeding max_vram_delta_pct 5.00%
```

## Subcommands & flags

- `kvgate init [--output kvgate.yaml] [--force]` — writes a starter config file.
- `kvgate check [--config kvgate.yaml] [--model-config path] [--prompt path] [--format table|json|markdown|sarif]`
- `kvgate diff [--base-config path] [--head-config path] [--base-model path] [--head-model path] [--base-prompt path] [--head-prompt path] [--format table|json|markdown|sarif]`
  - Supplying only `--base-config` (or only `--head-config`) reuses that file as the other side so prompt-only or model-only overrides stay concise.
- `kvgate version`

## Config reference (`kvgate.yaml`)

Relative `model_config` and `prompt_file` paths resolve relative to the directory containing the YAML file.

| Key | Default | Description |
| --- | --- | --- |
| `gpu` | `h100-80gb` | Preset: `h100-80gb`, `a100-80gb`, `a100-40gb`, `l40s-48gb`, `l4-24gb`, `rtx4090-24gb` |
| `vram_gb` | unset | Optional per-GPU VRAM override in binary GiB (`1024^3` bytes) |
| `gpu_count` | `1` | Pooled GPU count (ideal sharding assumed) |
| `model_config` | `""` | Path to Hugging Face `config.json` (required via YAML or CLI override) |
| `params_b` | unset | Explicit parameter count in billions (recommended for MoE models) |
| `weight_dtype` | `bf16` | `fp32`, `fp16`, `bf16`, `fp8`, `int8`, `int4` |
| `kv_dtype` | `bf16` | `fp16`, `bf16`, `fp8`, `int8` |
| `max_model_len` | `max_position_embeddings` | Serving engine maximum sequence length |
| `output_tokens` | `0` | Expected generation tokens per request (checked with `prompt_tokens`) |
| `block_size` | `16` | Engine KV block size for sequence rounding |
| `concurrency` | `1` | Target concurrent sequences |
| `prompt_file` | `""` | Optional system prompt or tool-schema UTF-8 file |
| `prompt_tokens` | unset | Exact token count override (bypasses offline heuristic) |
| `overhead_gb` | `2.5` | Fixed GiB buffer for CUDA context, activations, and fragmentation |
| `overhead_pct` | `0` | Extra percentage (`0`–`95`) of total VRAM reserved |
| `max_vram_pct` | unset | Fail (`KVG002`) if utilization exceeds this percentage |
| `max_prompt_tokens` | unset | Fail (`KVG004`) if prompt tokens exceed this cap |
| `min_concurrency` | unset | Fail (`KVG005`) if max safe concurrency drops below this value |
| `max_vram_delta_pct` | unset | Fail `diff` (`KVG006`) if peak VRAM grows more than this percentage |

## Exit codes & SARIF rules

| Exit code | Meaning |
| --- | --- |
| `0` | Pass (within budget and thresholds) |
| `1` | Gate failure (`KVG001`–`KVG006`) |
| `2` | Usage, IO, YAML/JSON parse, or config validation error |

Supported SARIF 2.1.0 rules: `KVG001` (budget overflow), `KVG002` (`max_vram_pct`), `KVG003` (`prompt + output > max_model_len`), `KVG004` (`max_prompt_tokens`), `KVG005` (`min_concurrency`), `KVG006` (`max_vram_delta_pct`).

## Supported attention layouts

- **MHA** (`num_key_value_heads == num_attention_heads`, or omitted)
- **GQA** (`1 < num_key_value_heads < num_attention_heads`)
- **MQA** (`num_key_value_heads == 1`)
- **MLA** (`kv_lora_rank > 0`, caches `kv_lora_rank + qk_rope_head_dim` per token per layer)
- **Sliding window** (`sliding_window` + optional `max_window_layers`, respecting `use_sliding_window: false`)

## GitHub Action

```yaml
- uses: Yashraj-Jangra/kvgate@main
  with:
    mode: diff
    base-config: examples/kvgate.yaml
    base-prompt: testdata/system-prompt-base.txt
    head-prompt: testdata/system-prompt-head.txt
    format: markdown
    comment: "true"
```

*(Pin to a release tag once `v0.1.0` is tagged.)*

## Notes on accuracy

`kvgate` is intentionally conservative and transparent:
- All VRAM figures use binary GiB (`1024^3` bytes).
- Overhead buffers are rough configurable estimates, not runtime CUDA measurements.
- Token counts from `--prompt` / `prompt_file` use a deterministic offline word/digit/punctuation/UTF-8-byte heuristic and are labeled as estimates unless `prompt_tokens` is provided.
- `int4` weight sizing uses raw `0.5` bytes/parameter without modeling quantization group scale metadata.
- Parameter counts estimated from `config.json` assume dense SwiGLU decoders; set `params_b` for MoE models.

## License

Apache-2.0 — see [LICENSE](LICENSE).
