# Offline inputs in v0.2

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
