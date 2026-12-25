# Engine planning profiles

## Generate and verify deployment files

```sh
kvgate generate --config examples/serve.yaml --target vllm --model meta-llama/Meta-Llama-3-8B > vllm.yaml
kvgate generate --config examples/serve.yaml --target ollama --model llama3:8b > Modelfile
kvgate generate --config examples/serve.yaml --target compose --model meta-llama/Meta-Llama-3-8B > serving.yaml
kvgate generate --config examples/serve.yaml --target compose --model meta-llama/Meta-Llama-3-8B --validate serving.yaml
docker compose -f serving.yaml config -q
```

These commands only render or validate files. The model ID is a required operator assertion. Check license, architecture, precision, revision and available kernels before launching anything. Model access may require separate authorization. Use UTF-8 redirection. `--validate` checks the exact generated mapping including comments, allowing CRLF. Hand edits fail validation. A failed budget returns 1 and an unsupported mapping returns 2.

The generator applies the target profile if one is absent. It rejects mismatched profiles, uneven placement, host offload, drafts and LoRA pools. Extra communication memory stays a planning reserve. Use matching FP16 or BF16 weights and KV for vLLM, with 8, 16 or 32 token blocks. Multi-GPU generation requires tensor parallelism. Review the generated YAML for `vllm serve --config`. The [vLLM container](https://docs.vllm.ai/en/v0.10.0/deployment/docker.html) example binds only to localhost and uses a [Compose GPU reservation](https://docs.docker.com/compose/how-tos/gpu-support/). Set generation limits in requests.

[Ollama Modelfiles](https://docs.ollama.com/modelfile) use the supplied base model and its actual weight precision. The sample ID is illustrative. Confirm or replace the tag to match your planned precision. The supported mapping uses one GPU and FP16 KV. Set the server variables in the generated comments explicitly. Ollama allocation and prefix settings cannot be represented here.

## Profiles

Run `kvgate engines` for the exact versions and references. Omit `engine` to retain the generic cache calculation. All profiles reserve full contexts, even for windowed layers, and round each sequence to `block_size`. This conservative convention allows comparisons across engines without assuming eviction or prefix hits.

```yaml
engine:
  id: vllm
  allocation_pct: 90
  communication_gb: 0.5
  draft_gb: 2
  lora_pool_gb: 0.25
  prefix_sharing: true
```

Each size is a user-supplied **aggregate** GiB reservation, split equally across devices in addition to the global overhead. Include the draft model's weights and cache, all resident adapters and collective scratch memory. Use device-specific buffers for asymmetric allocations. Prefix sharing records intent and gives zero memory credit. KVG008 rejects a busiest-device peak above the selected allocation percentage. Hardware capacity and KVG002 continue to apply independently. Check the installed engine version before deploying.

| Profile | Planning interpretation |
| --- | --- |
| [vllm 0.10.0](https://docs.vllm.ai/en/v0.10.0/configuration/engine_args.html) | Paged KV, 90% default executor allocation. Pool sizing is an estimate. |
| [llama.cpp b6000](https://github.com/ggml-org/llama.cpp/blob/b6000/tools/server/README.md) | Reserve a context per parallel slot. Set the total server context accordingly. |
| [sglang 0.4.9](https://github.com/sgl-project/sglang/releases/tag/v0.4.9) | Budget paged KV with cold radix cache. |
| [tensorrt-llm 0.20.0](https://github.com/NVIDIA/TensorRT-LLM/releases/tag/v0.20.0) | Budget paged KV and reserve engine workspace manually. |
| [ollama 0.11.0](https://github.com/ollama/ollama/releases/tag/v0.11.0) | Each parallel request reserves a context. |
| [tgi 3.3.4](https://github.com/huggingface/text-generation-inference/releases/tag/v3.3.4) | Budget the batch as concurrent full sequences. |
| [mlx 0.26.0](https://github.com/ml-explore/mlx-lm/releases/tag/v0.26.0) | MLX-LM on unified memory. Set usable capacity after system use. |

Outside vLLM a 100% planning limit means no additional cap. These are planning conventions. No profile tests actual kernels or promises throughput or model quality.
