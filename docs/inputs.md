# Offline inputs in v0.2

## Checkpoints

```sh
kvgate inspect model.safetensors.index.json
kvgate inspect --verify model.safetensors.index.json
kvgate inspect --format json model.safetensors
```

The first command trusts the publisher's declared byte count. Verification opens each local shard under the index directory and matches every name, range and byte count. A missing shard, extra or missing tensor, malformed shape, duplicate key, overlapping range or total mismatch returns exit 2. A single file needs no index. The [safetensors format](https://github.com/safetensors/safetensors) stores offsets relative to the data buffer. We read up to 16 MiB of header per file and compare the ranges with file lengths. This does not verify payload contents.

Shared parameters count once when serialized once. Packed quantized values, scales and zero points count as their stored types. Unknown dtypes fail explicitly. Header bytes do not contribute to tensor size. A runtime may unpack, convert, duplicate, pad or offload tensors. Measure storage separately from estimating resident memory.
