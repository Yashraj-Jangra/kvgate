# AGENTS.md

Guardrails for developing and maintaining `kvgate`.

## Working agreement

- Start with `git status`, [PLAN.md](PLAN.md) and the relevant code. Preserve unrelated edits and keep the plan current. Mark a milestone complete only after verifying its acceptance checks.
- **Commit after each small, working step.** Stage only the intended paths, run focused checks and `git diff --cached --check`, review the staged diff, then make one descriptive commit. Pair features with tests, user-facing documentation and the matching plan or changelog update. Never mix unrelated fixes or commit failing work. Record any blocked checks.
- **Maintain semantic versions.** Use one version source for CLI, help, SARIF and release checks. Keep a development prerelease while a milestone is open. Record user-visible changes under Unreleased. Use a patch for fixes, a minor release for compatible features and explicit migration notes for breaking changes. Small commits do not each need a release bump.
- Before a release, verify the remote tags, update the version and dated changelog, run the full suite below and check the packaged artifacts. A tag must equal `v` plus the release version. Never move a published tag. Push, tag and publish only when authorized.
- **Open-source readiness.** Keep onboarding reproducible from a clean checkout. Document assumptions, platform limits and migration paths. Use synthetic or licensed fixtures, cite authoritative sources and record artwork rights. Exclude secrets, private prompts, machine paths and debug artifacts.
- **Design quality.** Preserve Byte and the offline-first UI. Plan deliberate illustrations, compact SVGs, responsive layouts and restrained transitions. Verify light/dark themes, keyboard focus, reduced motion, loading, empty and error states. Animate real work only. Preserve plain terminal output for pipes, `NO_COLOR` and dumb terminals. Keep output accessible without motion or color.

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
- `internal/planner/` — shared planner, terminal and embedded web UI
- `testdata/` — realistic small architecture fixtures and sample prompts

## Verification commands
```powershell
go vet ./...
go test -count=1 ./...
go build -o kvgate.exe ./cmd/kvgate
```
Remove `kvgate.exe` before committing.
