# Contributing

Thanks for taking a look at `kvgate`. Early contributions, real Hugging Face `config.json` edge cases, and calibration numbers from production serving stacks are especially welcome.

Read the [community guidelines](CODE_OF_CONDUCT.md) and [active plan](PLAN.md). Pick one open item and describe a small reproducible change. Good first contributions include a focused fixture, clearer error guidance or a keyboard accessibility fix. Report security concerns [privately](SECURITY.md).

## Try a clean checkout

Use a fresh clone and the repository root. Follow the development setup below to cache dependencies first. Run `go run ./cmd/kvgate check --config examples/kvgate.yaml` and look for a passing budget near 33.46 GiB. In `go run ./cmd/kvgate tui`, enter `pin`, `requests 80`, `restore` and `q` on separate lines. Expect a failure followed by a return to the original passing budget.

For an isolated Docker rehearsal, pull `ghcr.io/yashraj-jangra/kvgate:latest` once and run `bash scripts/demo.sh`. You can pass a local image name or digest as the first argument. The script uses only built-in examples, no mounts or published ports, a read-only filesystem, a non-root user and no external network. It runs the terminal exercise and checks web readiness inside the container before stopping. See [Docker resource limits](https://docs.docker.com/engine/containers/resource_constraints/) for host requirements.

Run [accessibility checks](docs/interface.md) after web changes and the [benchmark recipe](benchmarks/README.md) after core changes. Use the [beta feedback form](https://github.com/Yashraj-Jangra/kvgate/issues/new?template=beta.yml) for reproducible issues. Include your CLI version, platform and synthetic steps. Omit private prompts and keys.

## Development setup

- Go `1.25+` with `gopkg.in/yaml.v3`, `golang.org/x/term` and `golang.org/x/sys`. Browser checks are optional and documented in [the interface notes](docs/interface.md).
- Run `go mod download` once if the Go module cache is empty. Tests then run offline without a GPU or Docker.

```bash
go vet ./...
go vet -tags teams ./...
go test -tags teams -count=1 ./...
go test -count=1 ./...
go build -o kvgate ./cmd/kvgate
```

## Core principles

1. **CPU-only and offline-first.** `check` and `diff` must run deterministically without GPU probing or network calls.
2. **No false precision.** Keep formulas explicit in [docs/architecture.md](docs/architecture.md) and always surface assumptions and overhead buffers in output.
3. **Minimal dependencies.** Prefer the Go standard library unless a dependency clearly pays for itself.
4. **Strict exit codes.** `0` pass, `1` gate failure (`KVG001`-`KVG008`), `2` usage/IO/parse/validation error.

## Adding model layouts or GPU presets

- **Model config fixtures:** Add minimal anonymized Hugging Face `config.json` fixtures under `testdata/` and anchor math assertions in `internal/model/config_test.go` and `internal/budget/budget_test.go`.
- **Device presets:** Add the identifier, vendor label, nominal budget and memory type to `gpuPresets` in `internal/budget/budget.go`. Include a vendor reference in `docs/compatibility.md` and update the comparison tests. Use measured capacity only when supplied by the user.

## Pull requests

- Keep PRs narrowly scoped with tests covering the changed behavior.
- Run `go vet ./...` and `go test -count=1 ./...` before opening.
- Describe any new assumption or formula change in `docs/architecture.md`.
- Commit one verified step at a time. Include a short before/after example and the commands you ran. Record user-visible changes in the Unreleased section of [CHANGELOG.md](CHANGELOG.md).
- For web changes, check narrow and wide layouts in both themes. Include the slow, empty and invalid cases when relevant. For terminal changes, include a plain transcript. Redact local paths from attachments.
- Share only examples, artwork and data you have permission to contribute under the project's [Apache 2.0 license](LICENSE). Include attribution, license and revision for third-party material.

## Planner interaction checks

For team UI changes, build with `go build -tags teams -o kvgate ./cmd/kvgate` and run `node scripts/team-check.cjs ./kvgate` with the same Playwright setup. This starts an isolated server and deletes its temporary test data. Add `--capture` for the Projects preview.

Run `go run ./cmd/kvgate web` and open the printed URL. Use browser network throttling to observe Byte on slow starts and the compact status on recalculation. Restore normal speed and confirm there is no artificial pause.

1. Use the bundled example. Confirm 33.46 GiB at 16 requests. Change requests to 55 and then 20 quickly. The final total should be 37.46 GiB even when responses arrive out of order.
2. Set requests to zero. Verify the error, then reset. Block `/api/session` in browser developer tools and reload. Unblock it and use **Try again** to recover.
3. Repeat in light and dark modes with reduced motion and a narrow viewport. The status remains readable without animation. Navigate the controls by keyboard.

## Versioning

The version in [internal/version/version.go](internal/version/version.go) follows [Semantic Versioning](https://semver.org/). Keep the development suffix until preparing a release. Group compatible features into a minor version and fixes into a patch. Document API or config changes with migration examples, including during pre-1.0 development.

Release maintainers check existing tags, run the [verification checklist](PLAN.md#verification-and-releases), replace the development version and date the changelog. The Git tag must match the binary's version including its leading `v`. After publication, confirm the GitHub Actions result and verify anonymous pulls before announcing a public image.
