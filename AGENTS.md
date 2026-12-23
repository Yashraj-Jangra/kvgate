# AGENTS.md

Guardrails for developing and maintaining `kvgate`.

## Core invariants
- **CPU-only and offline-first:** Never require a GPU, CUDA, PyTorch, network access, or downloaded tokenizers for core `init`, `check`, or `diff` execution.
- **Deterministic math:** Keep weight, KV-cache, block-rounding, and concurrency formulas pure, reproducible, and easy to verify by hand.
- **No false precision:** Always print units (`GiB`, `1 GiB = 1024^3 bytes`), overhead buffer assumptions, parameter estimation notices, and heuristic token-estimate labels in reports.
- **Stable exit codes:**
  - `0`: pass (within budget and configured thresholds)
  - `1`: fail (VRAM overflow or regression above threshold)
  - `2`: error (invalid flags, IO/config/JSON/YAML error)
- **Minimal dependencies:** Prefer Go stdlib plus `gopkg.in/yaml.v3`. Do not pull heavy frameworks or runtime dependencies into the CLI.
- **No debug artifacts:** Never commit built binaries (`kvgate`, `*.exe`), temp files, or debug logging.

## Layout
- `cmd/kvgate/` — CLI entrypoint, flag parsing, exit code mapping
- `internal/config/` — YAML config loading, defaults, validation, starter template
- `internal/model/` — Hugging Face `config.json` parser (MHA, GQA, MQA, MLA, sliding window)
- `internal/tokens/` — offline prompt / tool-schema heuristic estimator + exact override
- `internal/budget/` — GPU presets, VRAM math, block rounding, diff evaluation
- `internal/report/` — `table`, `json`, `markdown`, and `sarif` (2.1.0) formatters
- `testdata/` — realistic small architecture fixtures and sample prompts

## Verification commands
```powershell
go vet ./...
go test -count=1 ./...
go build -o kvgate.exe ./cmd/kvgate
```
Remove `kvgate.exe` before committing.
