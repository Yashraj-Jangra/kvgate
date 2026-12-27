<h1><picture>
  <source media="(prefers-color-scheme: dark)" srcset="internal/planner/web/kvgate-dark.svg">
  <img src="internal/planner/web/kvgate.svg" alt="kvgate" width="255" height="64">
</picture></h1>

[![CI](https://github.com/Yashraj-Jangra/kvgate/actions/workflows/ci.yml/badge.svg)](https://github.com/Yashraj-Jangra/kvgate/actions/workflows/ci.yml)

CPU-only, offline-first planner and CI gate for LLM VRAM and KV-cache budgets. Estimate memory before deployment and check whether changes to your model, precision, context or prompts exceed configured limits.

[Public beta and migration notes](docs/beta.md) · [CPU benchmarks](benchmarks/README.md) · [Product and engineering plan](PLAN.md) · [Architecture and formulas](docs/architecture.md) · [Project brief](PROJECT_BRIEF.md) · [Contributing](CONTRIBUTING.md) · [Changelog](CHANGELOG.md) · [Security](SECURITY.md)

## Install a native build

[Download and verify the CLI](docs/distribution.md) for Linux, macOS or Windows. The guide covers signed checksums, dependencies, SDK files, package definitions and upgrading from v0.7.

## Run with Docker

The Linux image includes the Byte web UI, terminal dashboard and CLI. Docker selects AMD64, ARM64 or ARMv7 automatically. Pull and run the public image

```sh
docker pull ghcr.io/yashraj-jangra/kvgate:latest
docker run -d --name kvgate --restart unless-stopped --read-only -p 127.0.0.1:8787:8787 ghcr.io/yashraj-jangra/kvgate:latest
```

Open [the planner](http://127.0.0.1:8787/). From a checkout, `docker compose up -d` runs the same image with restricted privileges. To build locally, use `docker build -t kvgate:local .` and use `kvgate:local` in place of the registry image.

See the [Docker hosting guide](docs/docker.md) for a domain with HTTPS, custom ports, mounted models, CLI and TUI usage, upgrades and first-time GHCR setup. The default planner is stateless and unauthenticated. Keep it on loopback or behind an authenticated proxy.

### Team projects

The image includes optional [team mode](docs/teams.md) with guest, editor and administrator roles. Use **Projects** to save plans, share budget policies and compare calibration profiles. The regular Save button stays local to the current tab.

[Preview Projects](docs/projects.png) · [Compose, Helm, Portainer, Unraid and SSO](docs/hosting.md) · [Backup and restore](docs/teams.md#backup-recovery-and-schema-changes)

## API and client libraries

Start `kvgate web` and use the [v1 API and SDK guide](docs/api.md) for check, diff, optimize, simulate, model and hardware catalogs and readiness. The [OpenAPI contract](internal/planner/openapi.json) is also served at `/api/v1/openapi.json`. The API uses built-in model IDs, numeric settings and the existing planner authentication rules.

## Interactive planners

Explore a workload locally with the same memory estimates and gate rules as the CLI. Both interfaces include 18 example models and 22 device budgets in the [offline catalog](docs/catalog.md). See [compatibility, data sources and limits](docs/compatibility.md). No frontend build, GPU or external service is required.

```powershell
go build -o kvgate.exe ./cmd/kvgate
.\kvgate.exe list
.\kvgate.exe web
```

Open [the planner](http://127.0.0.1:8787/) at the address printed in the terminal. Stop it with Ctrl+C. Use `web --port 0` to pick an available port. To work from your own local model and prompt, start either interface with `--config path/to/kvgate.yaml`.

The planner follows your system theme by default. Use the sun, moon or monitor in the header to choose **Light**, **Dark** or **System**. The browser remembers your choice for that local address when storage is available. Changing themes preserves the workload and any pinned baseline.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/planner-dark.png">
  <img src="docs/planner.png" alt="Memory planner showing estimated VRAM use and the concurrency forecast for the bundled Llama 3 example">
</picture>

The bundled Llama 3 example starts at **33.46 GiB of 80 GiB** for 16 simultaneous requests. [Light preview](docs/planner.png) · [Dark preview](docs/planner-dark.png) · [Phone](docs/planner-mobile.png) · [Phone over budget](docs/planner-overflow.png) · [Pinned comparison](docs/compare.png) · [Design and browser checks](docs/interface.md)

- **Search commands** with `Ctrl K`, `⌘ K` or `/`. Find a model, GPU or action with the arrow keys and Enter. Escape closes the dialog.
- **Import** accepts a Hugging Face model config up to 48 KiB by file picker or drop. The planner sends the JSON to the server for analysis. Use a trusted server. Select a bundled model to leave the import.
- **Planner** shows weight, KV and overhead estimates. Click the forecast to try a new request count. Advanced settings include exact prompt tokens, output reserve, custom buffers and gate thresholds.
- **Save** names a snapshot. Compare several snapshots with the pinned and current plans. History holds the last 40 validated edits. Use Undo and Redo or `Ctrl Z` and `Ctrl Shift Z` outside input fields. Reload clears snapshots and history.
- **Overview** maps context and request count to peak memory. Select a cell to apply it. **Model explorer** shows attention, windows, cache blocks and any experts. **Settings** includes reduced motion and Byte previews.
- **Optimize** ranks by limiting headroom, concurrency or precision. It keeps the current workload, optionally tries INT8 weights and can double device count below eight when placement permits. Applying a choice rechecks the pinned baseline. Use the CLI for prices and custom search ranges.
- **Hardware** filters NVIDIA, AMD, Intel, Apple and AWS budgets by vendor and pass status. Apply a device or weight format to try it. Max concurrency uses physical capacity. The gate also checks configured thresholds.
- **Pin baseline** saves the current settings for comparison until reset or reload. If fewer requests can satisfy all checks, **Fit within limits** finds the highest request count that passes.
- **Share settings** in Export copies a link for built-in demo models and GPUs. It carries selected sizing and memory settings. It omits prompts, prompt constraints, the pinned plan, files and paths. Recipients use the demo prompt, so verify the new estimate.
- **Export plan** offers CSV, print or PDF through the browser, and a ZIP containing YAML, JSON, CSV, SARIF and Markdown reports, a diff when pinned and the bundled inputs in use. Extract to a new folder and run `kvgate check --config kvgate.yaml`. For local inputs, preserve the YAML's original relative paths. Files supplied at server startup stay on disk. A dropped model is included in the ZIP as `imported.json`. Review reported paths before sharing.

For a local Hugging Face model, skip the YAML setup and start with `kvgate web --model-config ./config.json`. This uses the model's declared context and one request. For a nested or unsupported weight layout add `--params-b` with the total resident parameter count. Use YAML to supply missing context limits. Both interfaces support these options.

### Terminal dashboard

```powershell
.\kvgate.exe tui --config examples/kvgate.yaml
```

For live keyboard control, run `kvgate tui --fullscreen` in an interactive terminal. Tab or 1–6 switches panels. Panel 6 previews a seeded replay. Use `/` to search models or the open list, arrows to move and Enter to select. Press `?` for help. Use `:` to enter settings, `+` or `-` to change requests and `q` to exit. Pipes and dumb terminals keep line mode.

**Try the bundled example in full screen**

| Keys | What changes |
| --- | --- |
| `p` | Pin 16 requests at 33.46 GiB. |
| `:requests 80` then Enter | The estimate rises to 97.46 GiB and fails the 80 GiB budget. |
| `f` | Fit selects 62 requests at 79.46 GiB. |
| `e` | Save `kvgate.zip` in the working directory. An existing archive is never replaced. |

In the default line mode, type one command per line and press Enter. Try `pin`, `gpu l4-24gb`, `fit`, then `restore`. The dashboard redraws after each change.

Byte appears on interactive terminals. A slow input load shows an activity indicator after 180 ms. Set `KVGATE_REDUCED_MOTION=1` for a static message. Set `NO_COLOR=1` for plain output. Pipes and dumb terminals automatically use plain text.

| Task | Commands |
| --- | --- |
| Compare options | `models`, `gpus`, `precision` |
| Set hardware or precision | `model 2`, `gpu a100-40gb`, `count 2`, `vram 32`, `weights int4`, `kv fp8` |
| Adjust workload | `context 4096`, `requests 8`, `+`, `-`, `output 512`, `prompt 128`, `prompt auto` |
| Model KV allocation | `tp on`, `tp off`, `fullkv on`, `fullkv off` |
| Explore and inspect | `pin`, `restore`, `unpin`, `fit`, `reset`, `notes`, `yaml`, `help`, `plan` |
| Exit | `q` returns 0 for a passing plan or 1 for a failing plan, including any pinned regression check. Startup and I/O errors return 2. |

Edits are in memory. Line mode prints YAML without writing files. Full screen writes only when you export. The native web planner binds to IPv4 loopback by default. Model estimates are static, and the planner does not probe installed hardware or check whether a particular inference engine supports a precision.

## Compare predictions with measurements

```sh
kvgate monitor --input examples/staging.json
kvgate calibrate --input examples/staging.json --holdout examples/holdout.json
```

[Preview the Calibration workspace](docs/calibration.png)

In **Calibration**, select **Load demo** and **Test demo holdout**. The synthetic example fits a +2 GiB correction using three paired measurements, then evaluates a separate workload. The [calibration guide](docs/calibration.md) explains how to collect redacted vLLM, SGLang and device metrics, save an advisory profile and inspect age, coverage and error.

Live sampling requires `monitor --url`. A monitoring outage has no effect on offline checks.

## Replay workloads and compare costs

```sh
kvgate simulate --seed 42 --requests 60
kvgate simulate --scenario examples/simulation.json --trace examples/trace.json --format json
```

[Preview the workload simulator](docs/simulator.png)

In the web **Simulator**, inspect peak GiB, blocked requests and cache pressure at each step. The default synthetic example completes 60 turns with a 21.721 GiB peak. This models changing sequence lengths. Keep using `check` for the full-context reservation gate.

Enter your own rental, purchase and electricity rates to see utilization scenarios and break-even ranges. Cost per million output tokens requires measured throughput. The [simulation guide](docs/simulation.md) explains trace privacy, assumptions, cost formulas and exit codes.

## Find a deployment plan

```sh
kvgate catalog search llama
kvgate engines
kvgate optimize --config examples/serve.yaml --gpus t4-16gb,h100-80gb --counts 1,2 --layouts tp --export best.yaml
kvgate check --config best.yaml
kvgate generate --config best.yaml --target compose --model meta-llama/Meta-Llama-3-8B > serving.yaml
docker compose -f serving.yaml config -q
```

The [optimizer](docs/optimize.md) keeps the original context, concurrency and precision floors unless you explicitly change them. Inspect rejected choices before selecting hardware. The [engine guide](docs/engines.md) covers seven versioned profiles and static vLLM, Ollama and Compose output. Review the actual model ID, precision and runtime before launching. The [catalog](docs/catalog.md) works offline. Only its explicit update command contacts a publisher.

## Quick start

```powershell
# Build from source (Go 1.25+, add -tags teams for SQLite)
go build -o kvgate.exe ./cmd/kvgate

# Write a starter config
.\kvgate.exe init

# Run a single budget check against the bundled example
.\kvgate.exe check --config examples/kvgate.yaml

# Compare base vs head (model swap, prompt growth, or separate YAML configs)
.\kvgate.exe diff --base-config examples/kvgate.yaml --head-model testdata/llama2-7b-mha.json --format table
.\kvgate.exe diff --base-config examples/kvgate.yaml --base-prompt testdata/system-prompt-base.txt --head-prompt testdata/system-prompt-head.txt --format markdown
```

Try [the two-device example](examples/placement.yaml) with `kvgate check --config examples/placement.yaml` or `kvgate web --config examples/placement.yaml`. It caps the prompt at 256 tokens. Compare it with a longer prompt using `kvgate diff --base-config examples/placement.yaml --head-prompt testdata/system-prompt-head.txt`. Inside the context reservation a prompt can violate its cap while peak memory stays flat.

## Sample output

These excerpts omit some evidence and assumptions.

`kvgate check --config examples/kvgate.yaml` (exit `0`):

```text
kvgate check: PASS
  Model           LlamaForCausalLM (GQA, 32L, kv_heads=8, head_dim=128)
  Weights         14.96 GiB (8.03B params [estimated] @ bf16)
  GPU Budget      80.00 GiB (h100-80gb x1)
  Sequence        eff=8192 rounded=8192 (max_model_len=8192, block_size=16)
  Prompt          58 tokens (est., KV/seq=8.0 MiB, remaining=7110)
  KV Cache        128.0 KiB/tok | 1024.0 MiB/seq | 16.00 GiB @ conc=16 (bf16)
  Overhead Buffer 2.50 GiB (fixed 2.50 GiB + 0.0% VRAM)
  Peak VRAM       33.46 / 80.00 GiB (41.8% used, headroom +46.54 GiB)
  Max Concurrency 62 sequences

Assumptions:
  - GPU preset h100-80gb: NVIDIA H100, nominal 80 GiB budget (HBM3). Set vram_gb for measured usable capacity.
  - Parameter count: 8.03B (estimated from dense SwiGLU architecture dimensions).
  - Units: binary GiB (1 GiB = 1024^3 bytes), matching PyTorch/vLLM reporting.
  - Overhead buffer (2.50 GiB fixed + 0.0% of VRAM = 2.50 GiB) is a rough estimate for device context, activations, and allocator fragmentation.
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

- `kvgate gate --targets FILE [--policy FILE] [--baseline FILE] [--snapshot FILE] [--format table|json|markdown|sarif]` checks up to 32 named budgets.
- `kvgate list [--format table|json]` — lists device IDs and example models.
- `kvgate monitor [--input JSON | --snapshot FILE | --url URL] [--output PATH]` inspects measurements and optionally saves a recording.
- `kvgate calibrate --input JSON [--config YAML] [--profile JSON | --save PATH] [--holdout JSON]` compares memory estimates with measurements.
- `kvgate simulate [--config path] [--scenario JSON] [--trace JSON | --seed N --requests N] [--format table|json]` runs an offline workload and optional cost comparison.
- `kvgate web [--config path | --model-config path [--params-b n]] [--port 8787] [--bind 127.0.0.1] [--origin URL]` starts the web planner. See [hosting](docs/docker.md) for container and proxy settings.
- `kvgate tui [--fullscreen] [--config path | --model-config path [--params-b n]]` — opens the terminal dashboard.
- `kvgate inspect [--verify] [--format table|json] PATH` measures a local checkpoint or summarizes its index.
- `kvgate init [--output kvgate.yaml] [--force]` — writes a starter config file.
- `kvgate check [--config kvgate.yaml] [--model-config path] [--prompt path] [--format table|json|markdown|sarif]`
- `kvgate diff [--base-config path] [--head-config path] [--base-model path] [--head-model path] [--base-prompt path] [--head-prompt path] [--format table|json|markdown|sarif]`
  - Supplying only `--base-config` (or only `--head-config`) reuses that file as the other side so prompt-only or model-only overrides stay concise.
- `kvgate version`

## Config reference (`kvgate.yaml`)

See [v0.2 inputs and migration](docs/inputs.md) for local tokenizers, prompt lists, tools, chat templates, checkpoint measurements, per-device placement, offload, uncertainty and quantization groups. Resolve local input paths relative to the YAML file.

| Key | Default | Description |
| --- | --- | --- |
| `gpu` | `h100-80gb` | Use a preset ID from `kvgate list` |
| `vram_gb` | unset | Optional per-GPU VRAM override in binary GiB (`1024^3` bytes) |
| `gpu_count` | `1` | Device count, equal weight shares by default |
| `tensor_parallel` | `false` | Treat all devices as one tensor-parallel group and include replicated KV heads |
| `full_kv_cache` | `false` | Reserve full context on every layer even if sliding attention is enabled |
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

The table covers static checks. For `simulate`, exit 1 means a replay failure or an exceeded rental limit. See [simulation decision rules](docs/simulation.md#automation-and-interpretation).

| Exit code | Meaning |
| --- | --- |
| `0` | Pass (within budget and thresholds) |
| `1` | Gate failure (`KVG001`–`KVG008`) |
| `2` | Usage, IO, YAML/JSON parse, or config validation error |

Supported SARIF 2.1.0 rules: `KVG001` (budget overflow), `KVG002` (`max_vram_pct`), `KVG003` (`prompt + output > max_model_len`), `KVG004` (`max_prompt_tokens`), `KVG005` (`min_concurrency`), `KVG006` (`max_vram_delta_pct`), `KVG007` (`cpu_budget_gb`), `KVG008` (engine allocation).

## Supported attention layouts

- **MHA** (`num_key_value_heads == num_attention_heads`, or omitted)
- **GQA** (`1 < num_key_value_heads < num_attention_heads`)
- **MQA** (`num_key_value_heads == 1`)
- **MLA** (`kv_lora_rank > 0`, caches `kv_lora_rank + qk_rope_head_dim` per token per layer)
- **Sliding window** (`sliding_window` + optional `max_window_layers`, respecting `use_sliding_window: false`)

## Inspect local checkpoints

```sh
kvgate inspect examples/model.safetensors.index.json
kvgate inspect --format json examples/model.safetensors.index.json
```

The synthetic example declares 1.500 GiB across three tensors in two shards. Replace it with a local [Hugging Face checkpoint index](https://huggingface.co/docs/transformers/main/en/big_models). By default the command reads only the index (up to 16 MiB) and never opens or downloads the shards. It reports the declared byte count in `metadata.total_size` and counts names in `weight_map`. Run `kvgate inspect --verify path/to/model.safetensors.index.json` when the actual shards are present. Inspect a standalone file with `kvgate inspect model.gguf` or `kvgate inspect model.safetensors`. These measure payload size independently of runtime memory. Use `check` for a budget verdict. Inspection exits 0 on success and 2 on invalid input.

## GitHub Action

See [CI integrations](docs/integrations.md) for multi-target checks, historical comparisons, organization limits, PR comments, SARIF upload, Slack, GitLab and Jenkins.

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

For reproducible workflows, replace `@main` with a reviewed commit SHA or a published version tag.

## Notes on accuracy

`kvgate` is intentionally conservative and transparent:
- All VRAM figures use binary GiB (`1024^3` bytes).
- Overhead buffers are rough configurable estimates, not runtime CUDA measurements.
- CLI prompt overrides use the labeled offline heuristic. YAML supports an exact count, a local WordLevel tokenizer or the heuristic.
- INT4 defaults to 0.5 bytes per parameter. Supply `quant_group_size` and `quant_scale_bytes` to include group padding and metadata.
- Weight estimates include model-specific GPT-2, Falcon, Qwen3 and Mixtral calculations. Supply `params_b` for nested text configs and other MoE layouts.

## License

Apache-2.0 — see [LICENSE](LICENSE).
