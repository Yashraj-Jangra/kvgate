# Roadmap

`kvgate` starts as a small, dependable CPU-only CI gate. Future work builds strictly on top of deterministic, transparent math.

## v0.1 (current)
- Single Go CLI (`init`, `check`, `diff`, `version`) with `table`, `json`, `markdown`, and SARIF `2.1.0` reports.
- HF `config.json` sizing for MHA, GQA, MQA, MLA, and sliding-window layers.
- GPU presets, custom VRAM budgets, block-size rounding, configurable overhead buffers, and `KVG001`-`KVG006` CI rules.
- Composite GitHub Action (`action.yml`).

## v0.2 - Calibration & exact inputs
- `--calibrate` ingesting a single real staging snapshot (`torch.cuda`, vLLM, or SGLang metrics JSON) to tune overhead constants per GPU/engine.
- Optional local `tokenizer.json` exact token counting (keeping zero-network default).
- Multi-file prompt / tool-schema globs.
- MoE parameter estimation (`n_routed_experts`, `n_shared_experts`, `first_k_dense_replace`).
- `model.safetensors.index.json` header reader for exact weight sizing without downloading weight shards.

## v0.3 - Serving engine profiles
- Profiles for vLLM, SGLang, TensorRT-LLM, and llama.cpp memory quirks.
- LoRA adapter pool sizing and speculative decoding draft-model budgets.
- Prefix-cache sharing ratio scenarios and tensor/pipeline-parallel replication/NCCL buffers.
- Multi-tier KV offload hints (CPU DRAM / NVMe).

## v0.4 - Trace replay & preemption risk
- Lightweight trace replay (e.g., Mooncake-style request traces) to flag preemption-recomputation cascades, not just static peak VRAM.
- Sticky PR comment updates so repeated pushes update one comment instead of appending.

## Long-term / hosted possibilities
- Team policy dashboards, Slack/PR alerts, multi-repo GPU budget governance, and historical VRAM drift tracking across model releases.
