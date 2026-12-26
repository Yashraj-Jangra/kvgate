# Offline inputs

## File limits from v0.9

A single YAML budget can be up to 1 MiB, a Hugging Face configuration up to 16 MiB and a prompt override up to 32 MiB. Configured prompt components share their existing 32 MiB allowance. One MiB equals 1024² bytes. At the limit the entire file is decoded. Above it the CLI returns exit 2 without truncation. Keep model weights outside configuration files. For very long prompts, pass an exact token count through the YAML configuration.

## Reproducible reports

Model and checkpoint sources use file names. Prompt inputs retain the supplied paths. Prefer relative paths and a pinned model revision when sharing reports. The offline regression fixture runs both commands in independent directories and compares all four formats byte for byte. SARIF validation uses a pinned JSON schema during development and CI only.

## Reading a comparison

Only head findings and the peak regression affect the verdict. A repaired baseline can pass. The head `max_vram_delta_pct` takes priority over the base setting. JSON reports `threshold_source` and includes zero `output_tokens` and `remaining_user_tokens`. Remaining input equals the context minus both prompt and output reserve, floored at zero. Prompt growth inside the same context can change prompt KV without changing peak allocation. KVG005 uses physical capacity at 100% usage. The utilization policy is checked separately by KVG002.

## Input migration

Omit `gpu_count`, `block_size` and `concurrency` to use defaults. Explicit zero or null is invalid. An explicit zero prompt, overhead or regression limit is valid. Model optional integer fields set to null behave as omitted. Zero context or vocabulary metadata means unavailable. Zero KV rank disables MLA and zero sliding window disables windowing unless explicitly enabled. Supply positive head dimensions and consistent aliases. An active window layer count cannot exceed the layer count. Duplicate decoder keys, split QK dimensions without a positive MLA rank, and unsupported attention types in `layer_types` are errors. Unrelated metadata is ignored.

## Per-device limits and host memory

```yaml
gpu: h100-80gb
vram_gb: 76
gpu_count: 2
tensor_parallel: true
device_weight_fractions: [0.6, 0.4]
device_overhead_gb: [1.25, 0.5]
overhead_uncertainty_gb: 1
cpu_offload_gb: 4
cpu_budget_gb: 8
```

All sizes are GiB (1 GiB = 1024^3 bytes). The preset is nominal. The override supplies usable capacity per GPU. First subtract host-resident weights, then allocate the GPU remainder by fractions summing to one. Only static weight placement is modeled. Budget CPU offload explicitly or leave it at zero. KVG007 flags host overflow. Reserve staging, host runtime and transfer costs separately.

Divide global overhead and KV evenly across identical GPUs. Tensor parallelism requires divisible attention heads and an even split or replication of KV heads. Replicate the compressed latent for MLA on each rank. Other layouts need a separate calculation. Add device buffers in GPU order. The busiest device controls KVG001, KVG002 and physical concurrency. The aggregate headroom can still be positive. Check JSON `devices` for the full breakdown. Uncertainty varies the global overhead up and down, floored at zero. It does not change the central gate. Increase the fixed buffer to gate against a worse case.

### Multimodal follow-up

Keep text-only plans unchanged. A future opt-in input will take measured image or audio token counts per request and an independently measured encoder or projector peak per device. Require the user to specify whether encoding overlaps decoding. Test sequential peaks with a maximum, overlapping peaks with a sum, and reject missing dimensions or duplicate token contributions. Until then include multimodal tokens in the exact prompt and reserve encoder space explicitly.

## Grouped runtime weights

For INT4 or INT8 set `quant_group_size: 128`, `quant_scale_bytes: 2` and optionally `quant_zero_bytes: 1`. The count rounds to the nearest whole parameter. Each group reserves the full packed width rounded up to a byte plus its metadata. For 129 INT4 parameters this uses two groups of 67 bytes. Omit the fields for raw precision. Real formats can vary by row or layer. Reserve extra space if your runtime pads each tensor independently. Remove group fields when switching to dense weights.

## Trace a budget

Add `model_revision: release-2026-01` and `checkpoint: model.safetensors.index.json` to the YAML. Revision is a label supplied by the operator. The optional checkpoint is measured during startup. A different CLI model override or bundled planner model drops this evidence. Check that the files actually belong together. The tool does not compare model identities.

The JSON `inputs` array and SARIF properties record the value, source, unit and whether it was declared, measured, calculated, estimated or assumed. Text reports summarize the formulas and sources. Runtime weights always use `params_b` or the architecture estimate and the selected runtime precision. Disk bytes alone cannot make a failed budget pass.

## Prompt assembly

```yaml
prompt_files: [system.txt, user.txt]
tool_schemas: [tools.json]
chat_template: |-
  user {{prompt}}
  tools {{tools}}
  assistant
tokenizer_file: tokenizer.json
```

All four fields are optional. Resolve paths relative to YAML. The original `prompt_file` goes first, then the listed files, then JSON tool objects or arrays. Each list preserves order, whitespace and file contents, with a newline between files. The optional literal template replaces each marker once. Include `{{tools}}` when supplying tools. There is no Jinja interpreter. Combined files are limited to 32 MiB of UTF-8.

Local counting supports a Hugging Face [WordLevel](https://huggingface.co/docs/tokenizers/api/models) tokenizer with an unknown token and WhitespaceSplit. Each word maps to one ID. Normalization, special-token insertion, BPE, padding, truncation and other unsupported pipelines return exit 2. For these models, supply the final count from the serving tokenizer as `prompt_tokens`. This skips all files. A CLI prompt override replaces the whole input. Omitting the tokenizer uses the labeled heuristic.

## GGUF

Run `kvgate inspect --format json model.gguf` on a single little-endian [GGUF](https://github.com/ggml-org/ggml/blob/master/docs/gguf.md) v2 or v3 file. The reader scans at most 64 MiB of metadata and tensor descriptors. It accounts for the actual [block sizes](https://github.com/ggml-org/llama.cpp/blob/master/ggml/src/ggml-common.h) of F32, F16, BF16, F64, signed integers, Q4_0/1, Q5_0/1, Q8_0 and Q2_K through Q6_K. A Q4_K row of 256 elements uses 144 bytes including scales. Alignment gaps are excluded. Unknown block types, nested metadata arrays and incomplete row blocks return exit 2. Inspect split files individually.

## Checkpoints

```sh
kvgate inspect model.safetensors.index.json
kvgate inspect --verify model.safetensors.index.json
kvgate inspect --format json model.safetensors
```

The first command trusts the publisher's declared byte count. Verification opens each local shard under the index directory and matches every name, range and byte count. A missing shard, extra or missing tensor, malformed shape, duplicate key, overlapping range or total mismatch returns exit 2. A single file needs no index. The [safetensors format](https://github.com/safetensors/safetensors) stores offsets relative to the data buffer. We read up to 16 MiB of header per file and compare the ranges with file lengths. This does not verify payload contents.

Shared parameters count once when serialized once. Packed quantized values, scales and zero points count as their stored types. Unknown dtypes fail explicitly. Header bytes do not contribute to tensor size. A runtime may unpack, convert, duplicate, pad or offload tensors. Measure storage separately from estimating resident memory.
