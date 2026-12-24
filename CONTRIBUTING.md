# Contributing

Thanks for taking a look at `kvgate`. Early contributions, real Hugging Face `config.json` edge cases, and calibration numbers from production serving stacks are especially welcome.

## Development setup

- Go `1.25+` (only external dependency: `gopkg.in/yaml.v3`)
- No GPU, Docker, or network access required to run tests.

```bash
go vet ./...
go test -count=1 ./...
go build -o kvgate ./cmd/kvgate
```

## Core principles

1. **CPU-only and offline-first.** `check` and `diff` must run deterministically without GPU probing or network calls.
2. **No false precision.** Keep formulas explicit in [docs/architecture.md](docs/architecture.md) and always surface assumptions and overhead buffers in output.
3. **Minimal dependencies.** Prefer the Go standard library unless a dependency clearly pays for itself.
4. **Strict exit codes.** `0` pass, `1` gate failure (`KVG001`-`KVG006`), `2` usage/IO/parse/validation error.

## Adding model layouts or GPU presets

- **Model config fixtures:** Add minimal anonymized Hugging Face `config.json` fixtures under `testdata/` and anchor math assertions in `internal/model/config_test.go` and `internal/budget/budget_test.go`.
- **Device presets:** Add the identifier, vendor label, nominal budget and memory type to `gpuPresets` in `internal/budget/budget.go`. Include a vendor reference in `docs/compatibility.md` and update the comparison tests. Use measured capacity only when supplied by the user.

## Pull requests

- Keep PRs narrowly scoped with tests covering the changed behavior.
- Run `go vet ./...` and `go test -count=1 ./...` before opening.
- Describe any new assumption or formula change in `docs/architecture.md`.
