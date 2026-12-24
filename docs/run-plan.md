# kvgate engineering and release plan

> Historical audit of `e04f717`. Findings and checkboxes below describe that revision. See the [active plan](../PLAN.md) for current work.

**First priority — stop false passes.** The example workloads produce the expected verdicts, but invalid numeric inputs can report success. Fix validation and arithmetic before adding more model types. Keep the CLI offline, CPU-only and deterministic, with the Go standard library and `yaml.v3` as the default dependency set.

[Findings](#reproduced-findings) · [Delivery order](#delivery-order) · [Future features](#after-the-reliability-work) · [Local run](#repeatable-local-run)

## Baseline at e04f717

Reviewed the 37 tracked files, including six Go packages, 19 top-level tests, five model fixtures, two prompts, the composite Action, CI and release documentation. The following results describe the audited revision.

| Check | Observed result |
| --- | --- |
| Local, Windows amd64, Go 1.27.0 | `go vet ./...`, `go test -count=1 ./...`, and `go build -o kvgate.exe ./cmd/kvgate` passed using cached dependencies with `GOPROXY=off`. |
| [GitHub CI run](https://github.com/Yashraj-Jangra/kvgate/actions/runs/51426077601) | Ubuntu vet, race tests, build, passing check and expected failing diff succeeded. The workflow invokes the binary directly. |
| Example check | Exit 0. Estimated 8.03B parameters, 14.96 GiB weights, 16 GiB KV and 2.50 GiB overhead give 33.46 GiB of 80 GiB. |
| Llama 3 to Llama 2 model override | Exit 1. Peak rises to 79.05 GiB, triggering KVG002 and KVG006. The target's 4,096-token context also warrants the printed warning about the 8,192-token reservation. |
| Prompt-only comparison | Exit 0. Heuristic counts rise from 58 to 362, but both fit the reserved context. A 100-token cap produces exit 1 with KVG004. |
| Other isolated checks | A 10 GiB budget, 8,193 requested tokens, and a minimum of 63 sequences separately triggered KVG001, KVG003, and KVG005. An unsupported format returned 2. |
| Statement coverage | CLI 64.4%, budget 76.5%, model 84.2%, config 85.7%, report 93.9%, tokens 98.1%. All six packages passed with coverage enabled. `go mod verify` also passed. |
| Formatting | After normalizing CRLF, `gofmt` still differs in `internal/budget/budget.go`, `internal/model/config_test.go`, and `internal/report/report.go`. |
| Release state | CLI and changelog say 0.1.0, README anticipates a tag, and the local checkout has no tags. Remote release state needs confirmation. |

All memory figures above use 1 GiB = 1024^3 bytes. The example reserves 2.50 GiB fixed overhead plus 0% of capacity. These are formula checks using local fixtures. Runtime GPU accuracy and the advertised CI latency were not measured.

## Reproduced findings

For the first five rows, start with a temporary YAML file containing only `model_config` set to the absolute path of `testdata/llama3-8b.json`. Add each row independently and run `kvgate check --config <file>`. Use the bundled example for the final row.

| Priority | Input | Current result | Acceptance criterion |
| --- | --- | --- | --- |
| P0 | `vram_gb: .nan` | Table and Markdown return 0 with NaN values. JSON and SARIF return 2 during encoding. | Reject before evaluation with exit 2 in every format. |
| P0 | `max_model_len: 9223372036854775807` on amd64 | Block rounding wraps and a negative peak passes. | Return 2 for an unrepresentable rounded length. |
| P0 | `prompt_tokens: 9223372036854775807` and `output_tokens: 1` | Addition wraps, bypassing the context gate. | Return 2 before calculating KV. |
| P0 | A second YAML document containing `vram_gb: 1` after `---` | The second document is ignored and the 80 GiB default passes. | Reject extra documents with exit 2. |
| P1 | Explicit zero for `concurrency`, `gpu_count`, or `block_size` | Each silently becomes its default. | Default omitted fields only. Reject explicit invalid zero. |
| P1 | `examples/kvgate.yaml` | The table reports 8,134 remaining tokens. That includes the 1,024 reserved for output. | Report 8,192 − 58 − 1,024 = 7,110 estimated user tokens remaining. |

## Delivery order

Start with a failing test for each reproduced bug. Keep the fixes small enough to review independently. Steps 1–3 protect the verdict, steps 4–6 make it trustworthy in PRs, and step 7 prepares distribution. The proposed changes below are pending.

### 1. Reject invalid inputs before sizing

**Where** — [config parser and defaults](../internal/config/config.go), [model validation](../internal/model/config.go), [CLI input selection](../cmd/kvgate/main.go).

- [ ] Decode exactly one YAML document. Retain unknown-field checks and reject trailing documents or malformed trailing content. Distinguish missing fields from explicit zero for `gpu_count`, `block_size`, and `concurrency`. Keep valid zeros such as `overhead_gb: 0`, `prompt_tokens: 0`, and `max_vram_delta_pct: 0`.
- [ ] Check every floating-point option for NaN and either infinity before comparing bounds. Cover custom capacity, parameter count, both overhead terms and percentage thresholds. Report the field and expected range on stderr.
- [ ] Decide and document which optional model fields can be zero or null. Reject contradictory dimensions, negative ranks, and out-of-range layer counts instead of silently selecting a different layout. Preserve unknown Hugging Face metadata.
- [ ] Exercise missing files, malformed JSON, unknown presets, unsupported dtypes, and invalid flags on both sides of a diff. Identify the failing side and give the correct override flag in the error.

**Done when** every malformed case exits `2` in all four formats, emits no pass report, and a minimal valid YAML file still gets the documented defaults. Add a migration note for previously accepted inputs.

### 2. Make arithmetic safe and independently checkable

**Where** — [budget evaluation and diff](../internal/budget/budget.go), [model dimensions and parameter counts](../internal/model/config.go).

- [ ] Guard prompt plus output, block rounding, dimension sums/products, dense parameter totals, and concurrency conversion against overflow. Check derived byte counts and ratios for non-finite values. Use checked integer operations or documented input bounds. Return a descriptive error before rendering.
- [ ] Use one pure function for full and sliding KV bytes for a given token count. Call it for the reserved sequence and prompt footprint. Round the capped length only after taking the minimum of the window and sequence length.
- [ ] Keep physical capacity distinct from policy. Label the current maximum as the limit at 100% VRAM. If showing a policy limit, compute it separately using the configured utilization cap. Document which limit drives `KVG005` before changing any rule.
- [ ] Add boundary and property tests. Rounding must be monotonic, idempotent, at least the input, and less than one block above it. Raising concurrency cannot lower total KV. Identical inputs yield zero deltas. Invalid arithmetic must never produce a negative size, a panic, or a pass.

**Independent oracles** — Use literal expected values in tests so production helpers cannot repeat the same mistake.

| Case | Hand calculation | Expected |
| --- | --- | --- |
| Llama 3 GQA, bf16 KV | 32 layers × 8 KV heads × (128 + 128) × 2 bytes | 128 KiB/token, 1 GiB per 8,192 tokens, 16 GiB at concurrency 16 |
| Llama 2 MHA, same reservation | 32 × 32 × 256 × 2 bytes | 512 KiB/token, 64 GiB at concurrency 16 |
| Falcon fixture, MQA | 32 × 1 × (64 + 64) × 2 bytes | 8 KiB/token |
| DeepSeek fixture, compressed MLA | 61 × (512 + 64) × 2 bytes | 70,272 bytes/token, 4,097 rounds to 4,112 at block 16 |
| Mixed attention test | (2 × 4,096 + 8 × 1,024) × 4,096 bytes | 64 MiB/sequence |
| Exact fit, Llama 3 KV | 0.536870912B parameters × 2 bytes + 1 GiB KV + 0 GiB buffer | 2 GiB fits a 2 GiB budget, one more sequence fails |

**Done when** hand calculations match, invalid sizes return `2`, and the six rules below have isolated equality and crossing tests.

### 3. Make prompt and diff decisions explicit

**Where** — [CLI overrides](../cmd/kvgate/main.go), [token estimation](../internal/tokens/estimate.go), [budget rules](../internal/budget/budget.go), [architecture](architecture.md).

- [ ] Define remaining user input as `max(0, max_model_len - prompt_tokens - output_tokens)`. Keep the overage in `KVG003`. Handle absent and exact-zero prompts. Always serialize a known zero. Document the change to `remaining_user_tokens` for JSON consumers.
- [ ] Retain the worst-case reservation. Show prompt KV per sequence, output reserve and remaining input side by side in diffs. Explain why prompt growth inside the reservation can have a zero peak delta. Add the capped prompt example below to the quick start.
- [ ] Pin input precedence in tests. Currently a CLI prompt file overrides YAML `prompt_tokens`, which overrides YAML `prompt_file`. Make the chosen source visible. Test missing files, empty input, UTF-8 text, tool JSON, CRLF/LF and exact zero. Choose an explicit error for invalid UTF-8.
- [ ] Test base-only and head-only config reuse, separate config directories, and each model/prompt override. Warn when an explicit `params_b` carries over to a replacement model. Show the applied delta threshold and its source. Current behavior uses head first, then base. Show threshold changes in reviews and document how to keep CI policy fixed.
- [ ] Preserve the current verdict rule that head findings and the delta gate determine the result. A failing base followed by a repaired head can pass. Still show base findings as context.

| Rule | Equality case that passes | Case that fails with exit 1 |
| --- | --- | --- |
| KVG001 | Peak equals capacity | Peak exceeds capacity |
| KVG002 | Utilization equals cap | Utilization above cap while still fitting |
| KVG003 | 7,168 input + 1,024 output = 8,192 | 7,169 input with same output |
| KVG004 | Prompt equals 100-token cap | 101 tokens with ample context |
| KVG005 | Physical maximum equals required concurrency | Requirement exceeds maximum by one |
| KVG006 | 20 GiB base to 21 GiB head at 5% | 20 GiB to 21.01 GiB with ample capacity |

**Done when** each crossing reports exactly its intended rule in isolation. Also test simultaneous failures, negative deltas, a missing threshold, a zero threshold, and a repaired baseline.

### 4. Make every report explain the verdict

**Where** — [formatters](../internal/report/report.go), [report tests](../internal/report/report_test.go), [CLI](../cmd/kvgate/main.go).

- [ ] Replace the nonempty-output assertion in `TestWriteDiffFormats` with small golden table/Markdown cases and parsed JSON/SARIF assertions. Cover passing, failing and mixed exact/estimated inputs. Test writer errors.
- [ ] Keep units (`1 GiB = 1024^3 bytes`), fixed and percentage buffers, parameter source, and heuristic labels visible. Identify which side each assumption applies to. Use “provided parameter count” for `params_b` since dtype and quantization metadata still affect weight size.
- [ ] Show the effective threshold, actual value, and one useful remedy per finding. For example, with the bundled model swap, reducing concurrency can lower utilization while the separate regression threshold still applies. Avoid suggesting a change that silently relaxes policy.
- [ ] Preserve valid Unicode during truncation. Render pipes, backticks, newlines and control characters safely in model and GPU labels. Keep machine-readable reports stable across checkout paths by recording relative display paths where possible.
- [ ] Validate passing and failing SARIF against a pinned 2.1.0 schema in development or CI. Keep schema tooling out of the CLI. Add file locations only when traceable to a real input. Verify upload separately before advertising code-scanning integration.

**Done when** all eight command/format combinations agree on status and rule IDs. No raw prompt text appears in the reports. JSON field changes have compatibility notes.

### 5. Exercise the GitHub Action as a consumer would

**Where** — [composite Action](../action.yml), [workflow](../.github/workflows/ci.yml), [README](../README.md).

- [ ] Resolve the default mismatch. The Action defaults to `diff` with both config inputs empty, while `runDiff` requires at least one. Prefer `check` with `kvgate.yaml` for a fresh installation, and keep explicit diff mode strict. Document the default change.
- [ ] Add a local `uses: ./` workflow test on Ubuntu. Check a passing config, a failing model swap, invalid input and the default invocation from a prepared workspace. For expected failures, capture the outcome and assert it in a follow-up step. Verify `exit-code`, `status`, report path, nonempty successful reports and summaries.
- [ ] Validate mode and format before opening report files. Use distinct temporary report paths for repeated invocations. Keep diagnostics on stderr. Avoid empty reports or comments on input error. Preserve the original gate result if an optional comment cannot be posted.
- [ ] Show a complete consumer workflow with checkout, explicit base/head snapshots, the input paths for each revision, and the minimum permissions needed by the selected features. Test with comments off by default. Use a stub for comment tests.
- [ ] Explain that the Action builds from source and may fetch Go or modules during setup. Verify the built CLI with local fixtures offline. Measure Action setup separately.

**Done when** the workflow checks `0/pass`, `1/fail`, and `2/error`, a failed gate still fails the consumer job, and two runs in one job retain separate reports.

### 6. Expand verification without expanding runtime dependencies

- [ ] Normalize Go files to LF and run `gofmt` once in a formatting-only change. Enforce formatting on Linux. Keep Linux race tests. Add Windows tests for config-relative paths, spaces, Unicode, overrides, and exit codes.
- [ ] Test `init` in a temporary directory. Verify generated YAML with a colocated model, duplicate creation without overwrite, and explicit `--force`. Use exclusive creation for the normal case. Make subcommand help consistent with top-level help and reject stray arguments to `version`.
- [ ] Add short Go fuzz tests for YAML, model JSON, prompt handling, and rounding. Check in minimized regression cases. Track coverage by package and prioritize uncovered error paths and decisions over a single percentage target.
- [ ] Add Go benchmarks for parse, estimate, evaluate, diff and render. Separately time the compiled CLI with the example check, model diff and a fixed larger prompt. Record fixture sizes, runner, Go version, warm-up, median and p95 across at least 30 invocations. Run timing on a consistent runner.
- [ ] Treat the README's under-two-second statement as a target until supported by data. Publish the measured scope and exclude setup and build time from CLI latency.

**Done when** a clean checkout passes the supported OS matrix, offline fixture runs need no runtime downloads, and benchmark results can be repeated from documented commands.

### 7. Prepare a verifiable release

- [ ] Reconcile the version in `main.go`, the SARIF driver, changelog, starter YAML and Action examples. Verify remote tags and release assets first. If 0.1.0 is already published, leave it intact and document changes in the next version.
- [ ] Refresh example output from the built CLI. Distinguish nominal GPU capacity from measured capacity, physical concurrency from policy, and estimates from actual runtime observations. Point new users from `init` to a local model file.
- [ ] Add a release workflow that builds for tested OS/architecture pairs, packages the license and example, and produces checksums. Smoke-test extracted artifacts and compare CLI and SARIF versions. Provide a versioned Action example only after confirming the reference exists.
- [ ] Record behavior changes, known limitations and rollback instructions. Consumers should be able to restore the previous binary or Action reference and rerun the same inputs. Keep generated executables and local test output out of Git.

**Release decision** — Hold promotion until invalid inputs cannot pass, all six rule boundaries are covered, machine-readable reports agree with terminal verdicts, and the Action passes consumer tests. Publish only measured performance claims. Ship each later feature independently.

## After the reliability work

The [project brief](../PROJECT_BRIEF.md) and [roadmap](roadmap.md) put calibration in different releases. Use one roadmap as the schedule and keep the brief focused on scope. Suggested order follows the quality of the available evidence.

| Priority | Deliverable | Evidence needed before enabling it |
| --- | --- | --- |
| First | Local weight metadata and model-specific sizing | Compare a local index byte total with a known fixture. Separate stored bytes from runtime VRAM. Require explicit parameter counts for unsupported MoE or nonstandard MLP layouts. |
| Next | Multiple prompt and tool files | Deterministic ordering, duplicate policy, separators, per-file counts, and explicit missing-file behavior. Keep the exact override and offline heuristic. |
| Next | Optional local tokenizer and MoE support | Known token IDs or counts for each supported tokenizer, parameter breakdowns for dense, shared and routed experts. Keep unsupported cases explicit and dependencies optional. |
| Later | Calibration, engine profiles and parallelism | Versioned local snapshots, documented units and residual error on independent examples. Compare ideal pooling with replication and communication costs. No GPU requirement for core commands. |
| Defer | Trace replay, dashboards, hosted policy, notifications | Demonstrated demand and a stable report contract. Keep integrations outside the deterministic evaluator. |

## Repeatable local run

Use PowerShell from the repository root with Go 1.27 and the module dependencies already cached. The commands build in a fresh temporary directory and verify the real process exit codes. The expected nonzero results guard against a gate that accidentally always passes.

```powershell
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $false
$work = New-Item -ItemType Directory -Path (Join-Path ([IO.Path]::GetTempPath()) ([guid]::NewGuid().ToString()))
$bin = Join-Path $work.FullName 'kvgate.exe'
$cfg = Join-Path $work.FullName 'kvgate.yaml'
$model = Join-Path $work.FullName 'config.json'
$example = 'examples/kvgate.yaml'
$oldProxy = $env:GOPROXY

function Invoke-KvgateCase([int]$expected, [string[]]$arguments) {
    & $bin @arguments
    if ($LASTEXITCODE -ne $expected) {
        throw "Expected $expected, got $LASTEXITCODE for $arguments"
    }
}

try {
    $env:GOPROXY = 'off'
    go vet ./...
    if ($LASTEXITCODE) { throw 'vet failed' }
    go test -count=1 ./...
    if ($LASTEXITCODE) { throw 'tests failed' }
    go build -o $bin ./cmd/kvgate
    if ($LASTEXITCODE) { throw 'build failed' }

    Copy-Item -LiteralPath 'testdata/llama3-8b.json' -Destination $model
    Invoke-KvgateCase 0 @('version')
    Invoke-KvgateCase 0 @('init', '--output', $cfg)
    Invoke-KvgateCase 2 @('init', '--output', $cfg)
    Invoke-KvgateCase 0 @('check', '--config', $cfg)
    Invoke-KvgateCase 0 @('check', '--config', $example, '--format', 'json')
    Invoke-KvgateCase 1 @('diff', '--base-config', $example, '--head-model', 'testdata/llama2-7b-mha.json', '--format', 'sarif')

    $prompts = @('--base-prompt', 'testdata/system-prompt-base.txt', '--head-prompt', 'testdata/system-prompt-head.txt')
    Invoke-KvgateCase 0 (@('diff', '--base-config', $example, '--format', 'markdown') + $prompts)
    Add-Content -LiteralPath $cfg -Value "`nmax_prompt_tokens: 100" -Encoding ascii
    Invoke-KvgateCase 1 (@('diff', '--base-config', $cfg, '--format', 'table') + $prompts)
} finally {
    $env:GOPROXY = $oldProxy
    foreach ($file in @($bin, $cfg, $model)) {
        if (Test-Path -LiteralPath $file) { Remove-Item -LiteralPath $file }
    }
    Remove-Item -LiteralPath $work.FullName
}
```

The duplicate `init` diagnostic is expected. Check that the model swap names `KVG002` and `KVG006`, while the capped prompt diff names only `KVG004`. The two prompt runs illustrate why a prompt cap matters even when peak VRAM is unchanged.
