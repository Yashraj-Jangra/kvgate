# kvgate Project Brief

## Overview
`kvgate` is a CPU-only, offline-first CI/CD regression gate for LLM VRAM and KV-cache budgets. It runs in under 2 seconds on standard CI runners and fails pull requests before a model swap, quantization change, `max_model_len` bump, or system-prompt expansion pushes peak VRAM past a target GPU budget.

## v0.1 Scope
- Single Go CLI (`init`, `check`, `diff`, `version`) with exit codes `0` (pass), `1` (gate failure), and `2` (config/IO/parse error).
- Hugging Face `config.json` parser supporting MHA, GQA, MQA, DeepSeek-style MLA (`kv_lora_rank`, `qk_rope_head_dim`, `qk_nope_head_dim`, `v_head_dim`), and sliding-window layers.
- Built-in GPU presets (`h100-80gb`, `a100-80gb`, `a100-40gb`, `l40s-48gb`, `l4-24gb`, `rtx4090-24gb`) plus custom `vram_gb` and `gpu_count` pooling.
- Deterministic weight (`fp32`/`fp16`/`bf16`/`fp8`/`int8`/`int4`) and KV-cache (`fp16`/`bf16`/`fp8`/`int8`) sizing with block-size rounding and explicit configurable overhead buffer.
- Offline prompt / tool-schema token estimation (labeled as heuristic) with exact override support.
- Output formats: terminal `table`, structured `json`, PR-ready `markdown`, and minimal valid `sarif` 2.1.0.
- Composite GitHub Action (`action.yml`) and starter/example configs.

## Non-Goals (v0.1)
- No GPU probing, live CUDA allocation, or kernel benchmarking.
- No network fetches to Hugging Face Hub or remote registries.
- No tokenizer downloads (`tiktoken` / `tokenizer.json` BPE engines) in v0.1.
- No exact modeling of PagedAttention prefix-sharing hit rates, dynamic batching queues, LoRA adapters, or MoE routing communication overhead.
- No claims of exact runtime peak VRAM matching; overhead buffers and parameter/token estimates are always labeled explicitly.

## Roadmap

The [product and engineering plan](PLAN.md) tracks milestones, design, dependencies and release checks beyond this original MVP brief.

## Commercial Angle
The CLI and GitHub Action stay open-source and fast for individual teams and OSS repos. A future hosted/team tier can monetize around calibrated fleet profiles (reconciling estimates against real vLLM/Prometheus telemetry), multi-repo budget governance, historical VRAM cost-per-token tracking across releases, and SSO/audit policy enforcement for inference platform teams.
