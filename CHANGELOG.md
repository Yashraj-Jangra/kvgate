# Changelog

All notable changes to `kvgate` will be documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project follows [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Planner and terminal

- Sort comparison results by peak, capacity or maximum requests with keyboard-accessible headers and a phone selector.
- Keep slider tracks and the capacity boundary visible with forced system colors.
- Load project scripts and styles only for team sessions.
- Illustrate weights, KV blocks and overhead in Help. Keep Byte visible in compact navigation, loading, recovery and empty states.
- Show excess GiB directly in the full-screen terminal and keep the memory key readable down to 32 columns.
- Browse saved plans and history as a grid, confirm removal from the tab, and use larger project actions on small screens.
- Step through replay and calibration samples using touch buttons or the keyboard. Keep row labels visible when scrolling wide results.
- Read the workload map as a table with token counts, requests, peak GiB and decision reasons. Each focused cell also reports those coordinates.
- Read per-option peak changes from the current plan in Compare and Hardware. Narrow panels group device, limits, decision and action together.
- Mark the memory capacity boundary on overflow and distinguish device limits, policy failures and stale estimates. Follow the compact budget link while editing a long mobile form.
- Keep the verdict and primary device controls together on phones. Tablets pair inputs below the result, with the full editor alongside results when space allows.
- Refresh light and dark palettes. Collapse the desktop sidebar or open the compact actions menu on small screens for appearance, undo, reset, pin and save.

## [0.9.0] - 2026-12-26

### Added

- Add keyboard controls and focus return to the mobile drawer. Audit all built-in offline workspaces with Chromium and axe-core.
- Publish a synthetic benchmark corpus, CPU regression reports, an isolated Docker demo and a beta feedback template. Update the terminal dependency within the Go 1.25 baseline.

### Changed

- Keep the TUI edit cursor and exit hints visible on small screens. `NO_COLOR` selects plain line mode even with `--fullscreen`.
- Bound local YAML, model metadata and prompt overrides. Oversized inputs return exit 2. See [input limits](docs/inputs.md).

- Publish prerelease containers by commit. Only stable builds on main advance `latest`. See the [candidate report and upgrade notes](docs/beta.md).

## [0.8.0] - 2026-12-26

### Added

- OpenAPI 3.1 contract for the v1 budget API, typed JSON errors, pagination, request limits and installable Python and TypeScript clients.
- Multi-target `kvgate gate` with required targets, organization limits, peak snapshots, historical drift and SARIF locations.
- Composite Action with a reusable PR status comment, optional Slack notifications and code scanning uploads. Included GitLab and Jenkins examples.
- Seven native CLI builds with licenses, SPDX inventories, checksums and GitHub build provenance. Tagged builds include Homebrew, Scoop and WinGet definitions.

### Compatibility

- Existing CLI commands, exit codes, planner endpoints and team storage remain available. The new API accepts bundled model IDs and numeric settings. It never reads caller-selected server files.
- The Action retains check and diff modes. Opt-in PR comments now link to the job summary and update a single bot-owned comment.

## [0.7.0] - 2026-12-26

### Added

- [Team projects](docs/teams.md) with explicit saves, revision history and sharing for built-in plans, calibration profiles and reusable budget policies.
- Administrator, editor and read-only guest roles, project-scoped API keys and authentication through a trusted SSO proxy. An audit log records project changes.
- Optional SQLite storage with retention, verified backups, restore to a new file and reversible schema migrations. Use `kvgate team --help` in the official image or a build with `-tags teams`.
- [Hosting recipes](docs/hosting.md) for Compose, Helm, Portainer and Unraid. Added readiness, Prometheus metrics and multi-architecture recovery tests.

### Compatibility

- Existing servers remain stateless and unauthenticated by default. Set both `KVGATE_DB` and `KVGATE_TEAM_FILE` to enable team mode. Team mode uses the built-in catalog. No automatic migration of local browser plans occurs.
- The default CLI excludes SQLite. Core offline checks, budget formulas and gate exit codes are unchanged.

## [0.6.0] - 2026-12-25

### Added

- [Calibration and optional monitoring](docs/calibration.md) with redacted JSON recordings and single-target vLLM, SGLang and device metrics in Prometheus text format.
- `kvgate monitor` for offline inspection and explicit, bounded live sampling with `--url`. Reports track memory, KV occupancy, queues, active requests, preemptions, time to first token and output rate across restarts.
- `kvgate calibrate` for residuals, coverage, profile age and held-out comparisons. Save a scoped profile explicitly or supply a local YAML prediction.
- A web Calibration panel with an interactive chart, keyboard controls, profile import and download, and a synthetic training and validation example.

### Compatibility

- Calibration is advisory. Existing offline commands, memory calculations and gate exit codes are unchanged. The web planner accepts redacted data files and cannot fetch a monitoring URL.

## [0.5.0] - 2026-12-25

### Added

- [Workload simulation](docs/simulation.md) with deterministic multi-turn bursts and numeric JSON traces. Inspect memory, waiting turns, cache pressure, prefix reuse, evictions, preemptions and fragmentation across scheduling steps.
- `kvgate simulate` with table and JSON reports, a web Simulator with a keyboard-accessible timeline, and a seeded preview in both terminal modes.
- Rental budgets, idle time, purchase break-even, electricity and quantization comparisons. Enter USD, INR, EUR or GBP rates and dated conversion inputs. Compare utilization, batch limits and uncertainty ranges.
- Automated CLI and container checks for replay, hosted simulation and missing throughput.

### Compatibility

Existing static checks and exit codes are unchanged. Simulation is offline and requires no new dependencies. Token cost requires measured fleet output throughput. User-supplied prices are optional unless enforcing a budget or comparing rental rates.

## [0.4.0] - 2026-12-25

### Added

- [Planner workspace](docs/interface.md) with Byte illustrations, keyboard search, a responsive layout, light and dark themes, reduced motion and a component preview.
- Named snapshots, pinned comparisons, 40-step undo and redo, workload heatmaps, device allocation, model diagrams and explanations for failed constraints.
- Interactive optimization by headroom, capacity and precision with optional INT8 weights. Applying a recommendation rechecks the pinned gate.
- Model JSON import, links limited to built-in demo settings, printable reports and CSV with provenance and warnings. ZIP now includes CSV and SARIF.
- Optional `tui --fullscreen` with keyboard panels, live changes, search, resizing and ZIP export. Existing line mode and CLI exit codes are unchanged.

### Compatibility

- Building now also uses Go’s `x/term` and `x/sys` modules. The binary still works offline. Interactive imports send the submitted JSON to the planner server. The ZIP includes that file. Review inputs before sharing.

## [0.3.0] - 2026-12-25

### Added

- [Constrained optimization](docs/optimize.md) across devices, count, placement, context, concurrency, weight and KV precision. Rank feasible choices by headroom, price, precision or capacity. Export a reproducible YAML plan with `--export`.
- A [versioned catalog](docs/catalog.md) with 22 device presets and 18 model fixtures, including Apple unified memory, AWS G5, GLM-4, Kimi K2, MiniMax M2 and Qwen3 embedding and reranking examples. Authenticated snapshot updates are opt-in and isolated from offline evaluation.
- [Engine profiles](docs/engines.md) for vLLM, llama.cpp, SGLang, TensorRT-LLM, Ollama, TGI and MLX-LM. KVG008 checks the effective engine allocation. Profiles reserve full contexts with no speculative prefix savings.
- Static vLLM, Ollama and Compose generation and drift checking. CI validates exported plans, configuration mappings and Compose syntax without starting inference.

### Compatibility

- Existing plans without an engine keep the generic cache policy. All added memory reservations default to zero. A passing plan estimates memory fit only. Validate engine, device and model compatibility before deployment.

## [0.2.0] - 2026-12-24

### Added

- Local checkpoint evidence and model revision labels in table, JSON, Markdown and SARIF reports. Disk size never overrides the runtime estimate.
- Multiple prompt files, JSON tool schemas, literal chat templates and optional local WordLevel counting. Exact counts still bypass prompt files.
- Per-device weight placement, additional buffers, static CPU offload with KVG007, overhead uncertainty and busiest-device gates.
- CLI and SARIF share a version. CI checks release tags and validates both passing and failing SARIF against the pinned 2.1.0 schema.
- Added per-side evidence, prompt KV and remaining input to diffs. Reports identify the busiest GPU and distinguish physical capacity from utilization policy.
- Added optional grouped INT4 and INT8 runtime sizing including scales, zero points and padding.
- Added bounded GGUF and safetensors inspection, including optional local index verification.
- Added a delayed terminal loading indicator for slow input files, a static mode and plain output when input or output is redirected.
- Added Byte loading feedback, reduced-motion support and startup retry for the web planner. Quick calculations skip the loading animation.
- Added a non-root Docker image, Compose deployment and GitHub Actions builds for Linux AMD64, ARM64 and ARMv7. The web planner supports a fixed external origin behind a reverse proxy and a health endpoint.
- Added a catalog of model fixtures and hardware budgets via `kvgate list --format json`, vendor and pass filters, and direct model input in both planners.
- Added mixed attention and nested text decoder parsing, GPT-2 and Falcon sizing, Qwen3 MoE and Mixtral weight estimates, optional tensor-parallel KV replication and full-context KV reservation.
- Added Windows, Linux and macOS CI coverage and lowered the minimum Go version to 1.25.
- Added local web and terminal planners with GPU and weight comparisons, pinned baselines, and a concurrency adjustment that respects gate thresholds.
- Added a browser forecast and downloadable YAML, fixture inputs and reports.

### Changed

- Tightened model and configuration validation. See [input migration](docs/inputs.md#input-migration) for null counts, duplicate fields and unsupported layouts.
- Made `init` create new files exclusively unless forced. Clarified CLI help, diff errors and parameter overrides.
- Rejected non-finite configuration values, extra YAML documents, invalid zero counts and sequence arithmetic overflow.
- Corrected `remaining_user_tokens` to reserve output tokens and include zero in JSON.
- JSON includes zero output reserves and new input and device fields. The aggregate utilization metric remains available. KVG002 uses the highest per-device utilization and KVG005 uses physical capacity.
- See the [v0.2 input guide](docs/inputs.md) for examples, supported file formats and limitations.

## [0.1.0] - 2026-12-24

Initial public MVP release of `kvgate`.

### Added
- Go CLI (`init`, `check`, `diff`, `version`) with deterministic CI exit codes (`0` pass, `1` fail, `2` error).
- Hugging Face `config.json` parser (`internal/model`) supporting MHA, GQA, MQA, DeepSeek-style MLA (`kv_lora_rank` + `qk_rope_head_dim`), and sliding-window layers (`sliding_window`, `max_window_layers`, `use_sliding_window`).
- Built-in GPU presets (`h100-80gb`, `a100-80gb`, `a100-40gb`, `l40s-48gb`, `l4-24gb`, `rtx4090-24gb`) plus custom `vram_gb` and `gpu_count` pooling.
- Weight (`fp32`, `fp16`, `bf16`, `fp8`, `int8`, `int4`) and KV-cache (`fp16`, `bf16`, `fp8`, `int8`) sizing with block-size rounding and explicit configurable overhead buffer (`overhead_gb`, `overhead_pct`).
- Gate rules `KVG001`-`KVG006` covering budget overflow, `max_vram_pct`, `max_model_len`, `max_prompt_tokens`, `min_concurrency`, and `diff` `max_vram_delta_pct`.
- Offline prompt / tool-schema token estimator (`internal/tokens`) with exact `prompt_tokens` override.
- Output formats (`internal/report`): `table`, `json`, `markdown`, and SARIF `2.1.0`.
- Composite GitHub Action (`action.yml`) with step summary output and optional PR comment posting.
- Bundled example config (`examples/kvgate.yaml`) and real-architecture fixtures under `testdata/`.
- OSS docs (`LICENSE`, `CONTRIBUTING.md`, `SECURITY.md`, `docs/architecture.md`, `docs/roadmap.md`), issue/PR templates, and GitHub Actions CI workflow.
