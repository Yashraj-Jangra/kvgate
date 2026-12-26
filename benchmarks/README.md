# CPU benchmarks

Run from the repository root on Linux x86-64 with Go, Python 3 and GNU time installed. After `go mod download`, the checks run offline. The sample below writes into a new temporary directory.

```sh
export CGO_ENABLED=0 GOMAXPROCS=2 GOPROXY=off
work=$(mktemp -d)
go build -trimpath -o "$work/kvgate" ./cmd/kvgate
go test -trimpath -c -o "$work/model.test" ./internal/model
python3 scripts/benchmark.py "$work/kvgate" "$work/model.test" --baseline benchmarks/baseline.json
```

## Recorded baseline

Measured during v0.9 development on Linux x86-64 under WSL with Go 1.27.0 on a Core i5-12450HX. Binaries were on Linux storage. The checkout was on a Windows volume. These are regression sentinels for ordinary CPU runners. Shared runners vary, so review repeated runs before changing thresholds.

| Metric | Measured | Gate | Method |
| --- | ---: | ---: | --- |
| Startup | 5.056 ms | 4× | Median of 11 fresh CLI version calls after one warm-up, including process launch and output collection |
| Peak resident memory | 8,748 KiB | 2× | Maximum GNU time `%M` across three fresh checks per case |
| Parse | 1.284 ms | 3× | Median of five 300 ms Go benchmark samples with 128 KiB of unknown metadata on the bundled Llama 3 model |
| Synthetic mean absolute error | 0.6933 GiB | 1.01× | Mean absolute difference across four synthetic reference peaks. Each individual prediction also has to match within relative tolerance 1e-9. |

Startup includes scheduling overhead and gets the widest allowance. Parsing uses repeated CPU samples. Memory should be less sensitive to timing. These multipliers are initial engineering limits, not statistical confidence intervals. The [baseline](baseline.json) retains unrounded values. CI publishes the measured report with each run. Review fixture, compiler or formula changes before replacing references in a separate reviewed commit.

## Corpus and privacy

[corpus.json](corpus.json) maps the four bundled example YAML file stems to invented round-number reference peaks in GiB. These are deliberately synthetic regression controls, with no customer traces, identifiers or GPU telemetry. One GiB is 1024^3 bytes. The example YAML controls overhead, model parameters, and prompt estimates. Use the CLI report to inspect assumptions. The error measures fixture drift only. Production accuracy requires independent device measurements and a held-out workload as described in the [calibration guide](../docs/calibration.md).

For a new case, supply a redistributable synthetic fixture and numeric reference, document the assumptions and extend the allowlist and baseline together. Keep prompts, hostnames, tokens and user identifiers out of measurements. Do not upload private recordings.
