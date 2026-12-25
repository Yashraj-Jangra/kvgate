# Compatibility and data sources

Run `kvgate list` for the device IDs and model filenames in your installed build. Use `kvgate list --format json` for automation. The example files contain selected architecture fields and no weights. Their starting context is a planning choice, capped at 8,192 tokens. Your own model file defaults to its declared maximum unless you set `max_model_len` in YAML.

## Try a local model

```powershell
kvgate web --model-config ./testdata/qwen3-30b-a3b.json
kvgate tui --model-config ./testdata/gpt-oss-20b.json --params-b 20.91
kvgate check --config examples/tensor-parallel.yaml --format json
```

The direct model option starts with one request, no prompt, no reserved output and the default memory buffer. Use `--config` for your workload. The web server reads model files only at startup. Exported YAML may contain the absolute path to a model supplied on the command line. Replace that path when moving the plan.

## Model coverage

Data comes from local JSON. The links below document fixture values and implementation choices. No runtime command visits them.

| Fixture and reference | Behavior and limitations |
| --- | --- |
| [Llama 2 7B](https://huggingface.co/NousResearch/Llama-2-7b-hf/raw/main/config.json) and [Llama 3 8B](https://huggingface.co/NousResearch/Meta-Llama-3-8B/blob/main/config.json) | The Llama 2 fixture intentionally omits the KV count to exercise the MHA fallback. Llama 3 uses 8 KV heads. These links are community mirrors. |
| [Falcon 7B](https://huggingface.co/tiiuae/falcon-7b/blob/main/config.json) | Legacy multi-query mode uses one KV head. The [new decoder](https://huggingface.co/docs/transformers/en/model_doc/falcon) ignores that flag and can use `num_kv_heads`. Weight sizing approximates two MLP projections and a single affine norm per block. |
| [GPT-2](https://huggingface.co/openai-community/gpt2/raw/main/config.json) | Handles `n_layer`, `n_head`, `n_embd`, `n_positions`, optional `n_inner`, learned positions and tied output embeddings. The [default inner width](https://github.com/huggingface/transformers/blob/main/src/transformers/models/gpt2/modeling_gpt2.py) is four times the embedding dimension. The 1,024-token context needs a smaller output reserve when using the planner demo prompt. |
| [Qwen 2.5 7B Instruct](https://huggingface.co/Qwen/Qwen2.5-7B-Instruct/raw/main/config.json) and [Qwen3 8B](https://huggingface.co/Qwen/Qwen3-8B/raw/main/config.json) | Respect explicit head dimensions and disabled sliding attention. Qwen3 estimates include [query and key normalization](https://github.com/huggingface/transformers/blob/main/src/transformers/models/qwen3/modeling_qwen3.py). |
| [Qwen3 30B A3B](https://huggingface.co/Qwen/Qwen3-30B-A3B/raw/main/config.json) | The example estimates 30.53B resident parameters, consistent with the [30.5B model card](https://huggingface.co/Qwen/Qwen3-30B-A3B). Uses `num_experts`, `moe_intermediate_size`, and the [sparse step and dense-layer exceptions](https://github.com/huggingface/transformers/blob/main/src/transformers/models/qwen3_moe/modeling_qwen3_moe.py). |
| [Mixtral 8x7B](https://huggingface.co/mistralai/Mixtral-8x7B-v0.1/blob/main/config.json) | The estimate includes all eight experts per layer and the router. Two selected experts per token affect computation, while all eight occupy memory. |
| [Mistral 7B v0.1](https://huggingface.co/mistralai/Mistral-7B-v0.1/raw/main/config.json) and [Phi-3 Mini 4K](https://huggingface.co/microsoft/Phi-3-mini-4k-instruct/blob/main/config.json) | Window sizes are 4,096 and 2,047 tokens respectively. With blocks of 16, a 2,047-token window reserves 2,048 positions. |
| [Gemma 3 4B config mirror](https://huggingface.co/unsloth/gemma-3-4b-it/raw/main/config.json) | The decoder uses nested `text_config`. The [six-layer pattern](https://github.com/huggingface/transformers/blob/main/src/transformers/models/gemma3/configuration_gemma3.py) gives 5 full and 29 sliding layers. The example supplies [4.3B total parameters](https://dell.huggingface.co/models/google/gemma-3-4b-it). Supply multimodal token counts explicitly and budget separately for encoder activations. [Gemma 2](https://github.com/huggingface/transformers/blob/main/src/transformers/models/gemma2/configuration_gemma2.py) uses an alternating pattern. |
| [GPT-OSS 20B](https://huggingface.co/openai/gpt-oss-20b/raw/main/config.json) | Explicit `layer_types` give 12 full and 12 sliding layers. The example uses [20.91B total parameters](https://deploymentsafety.openai.com/gpt-oss/architecture). A uniform weight dtype is a scenario estimate. It cannot reproduce the mixed MXFP4 checkpoint layout. |
| [GLM-4 9B](https://huggingface.co/zai-org/glm-4-9b-chat-hf/blob/main/config.json) | GQA with 40 layers and two KV heads. Dense parameter estimate. |
| [MiniMax M2](https://huggingface.co/MiniMaxAI/MiniMax-M2/blob/main/config.json) | GQA with 62 layers and eight KV heads. Use 230B total parameters for the bundled MoE example. |
| [Kimi K2 Instruct](https://huggingface.co/moonshotai/Kimi-K2-Instruct/blob/main/config.json) | Compressed MLA with 61 layers and 576 cached scalars per token per layer. Use 1,000B total parameters. |
| [Qwen3 Embedding 0.6B](https://huggingface.co/Qwen/Qwen3-Embedding-0.6B/blob/main/config.json) | Decoder GQA upper bound for embedding inputs. Set output_tokens to zero. |
| [Qwen3 Reranker 0.6B](https://huggingface.co/Qwen/Qwen3-Reranker-0.6B/blob/main/config.json) | Decoder GQA upper bound for scoring pairs. Include the complete formatted pair in the prompt. |

Embedding and reranking examples conservatively reserve decoder KV. Pooling workspace, encoder-only layouts and actual cache reuse require separate measurements. These fixtures contain selected dimensions only.
| [DeepSeek V3](https://huggingface.co/deepseek-ai/DeepSeek-V3/raw/main/config.json) | Compressed MLA cache. The example uses [671B main-model parameters](https://huggingface.co/deepseek-ai/DeepSeek-V3), excluding the 14B multi-token prediction module. Adjust `params_b` for the components actually loaded. |

Other decoders with matching dimensions can work. Unknown dense architectures use a gated MLP estimate. Use an explicit `params_b` when projection shapes differ. Nested configs and unsupported expert layouts require the full resident count. Encoder-decoder models and unknown explicit layer types such as linear attention return exit 2. An override for weights cannot fix an unsupported cache layout.

## Device budgets

![Device comparison in the web planner](compare.png)

Preset numbers are **nominal planning budgets**. The project treats a product label of N GB as a budget of N GiB for consistency with existing configs. Vendor capacity labels alone do not establish allocatable bytes. For deployment, set `vram_gb` to the measured usable bytes per device divided by 1,073,741,824. Verify your runtime, drivers, precision and kernels separately.

| Family | Presets and sources |
| --- | --- |
| NVIDIA GeForce | [RTX 3060 12 GB, 3090, 4060, 4090, 5070, 5080 and 5090 desktop cards](https://www.nvidia.com/en-us/geforce/graphics-cards/compare/). Laptop and alternate-capacity SKUs can differ. |
| NVIDIA data center | Existing A100 40/80, H100 80, L4 24 and L40S 48, plus [T4 16](https://www.nvidia.com/en-us/data-center/tesla-t4/), [H200 141](https://www.nvidia.com/en-us/data-center/h200/) and [RTX PRO 6000 Blackwell Server Edition 96](https://www.nvidia.com/en-us/data-center/rtx-pro-6000-blackwell-server-edition/). |
| AMD Instinct | [MI300X 192, MI325X 256, MI350X and MI355X 288](https://rocm.docs.amd.com/projects/ai-ecosystem/en/latest/optimization/workload-optimization.html). These assume full, unpartitioned devices. |
| Intel | [Gaudi 3 PCIe 128](https://cdrdv2-public.intel.com/817488/Gaudi%203%20PCIe%20Product%20Brief_RB_1_V6.pdf#page=3). This is an accelerator memory budget. |

## Matching a serving engine

- **Tensor parallelism.** Enable `tensor_parallel` for a single group spanning `gpu_count` devices. The KV replication rule follows [vLLM's head allocation](https://github.com/vllm-project/vllm/blob/main/vllm/config/model.py). Eight ranks sharing four KV heads store two aggregate copies. Compressed MLA uses one logical head. Physical memory, weights and overhead are reported for the whole group.
- **Window allocation.** Enable `full_kv_cache` if the engine retains full-length buffers. With GPT-OSS, 8,192 tokens, BF16 KV and 16-token blocks, one sequence uses 195 MiB with windows or 384 MiB with full allocation. Both numbers exclude weights and overhead.
- **Thresholds.** `max_vram_pct` rejects plans above a utilization threshold. It does not configure the engine. Check actual [vLLM cache and memory settings](https://docs.vllm.ai/en/stable/configuration/engine_args/) before selecting a budget.
- **Calibration.** The default overhead is 2.5 GiB fixed plus 0% across the entire group. Adjust for device contexts, activations, fragmentation, communication and replicated weights. The [placement options](inputs.md) model uneven weight sharding and static CPU offload. Live allocations, expert parallelism and throughput require runtime measurements.

## Checking a model revision

Use the same YAML file with two model overrides to compare a local upstream snapshot and a bundled fixture. For example, if you have the Qwen3 30B A3B config in the current directory, run the following from the checkout.

```powershell
kvgate diff --base-config examples/tensor-parallel.yaml --base-model ./config.json --head-model testdata/qwen3-30b-a3b.json --format json
```

Check the layer counts, KV dimensions, parameter source and memory deltas, even when both inputs pass. Model repositories can change. Record the model revision with deployment results. The unit tests use fixed local examples and never download a configuration.
