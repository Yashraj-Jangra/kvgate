# Changelog

All notable changes to `kvgate` will be documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project follows [Semantic Versioning](https://semver.org/).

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
