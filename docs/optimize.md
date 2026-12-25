# Constrained search

```sh
kvgate optimize --config examples/kvgate.yaml --gpus t4-16gb,h100-80gb --counts 1,2 --weights bf16,int8 --min-weight int8 --layouts pooled,tp --export chosen.yaml
kvgate check --config chosen.yaml
kvgate optimize --config examples/kvgate.yaml --gpus a100-80gb,h100-80gb --prices a100-80gb=2,h100-80gb=4 --rank cost --format json
```

The example rates are synthetic. Supply CSV choices with `--gpus`, `--counts`, `--contexts`, `--concurrency`, `--weights`, `--kv` and `--layouts`. Floors are `--min-context`, `--min-concurrency`, `--min-weight` and `--min-kv`. Use `--limit 0` to see every table row. JSON always includes all rows and a full report for the winner. Export creates a new file and adjusts relative input paths. Exit 1 means no passing choice. Exit 2 means an invalid request or file error. Even when every candidate fails, the summary shows the active floors, parameter source, prompt method and buffer assumptions.

`kvgate optimize` checks a bounded Cartesian product against the same budget gates as `check`. It evaluates up to 4,096 combinations and 65,536 individual devices. Counts, contexts, request concurrency, weight and KV precision, and placement default to the YAML settings. By default the device axis covers all nominal presets or just your custom capacity when `vram_gb` is present. Explicitly naming a different preset uses its nominal capacity. Review any change in device buffers.

Search floors default to the input's context, concurrency and bit widths. Specifying candidates does not lower these floors. Lower a floor only with its own minimum flag. Precision means storage bits, so BF16 and FP16 tie. Weight format, runtime, accuracy and throughput must be validated separately. Pooled placement assumes ideal partitioning, while tp applies the tensor parallel head rules.

Rank by busiest-device headroom (descending), cost (ascending total per hour), precision (descending weight then KV bits) or capacity (descending physical request limit). Missing prices exclude choices from cost ranking. Use one currency throughout. Ties use headroom, device count, stable identifiers and then workload dimensions. Invalid layouts and gate failures remain visible as rejections.
