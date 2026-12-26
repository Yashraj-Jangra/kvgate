# v0.9 public beta

## Candidate 1 · 2026-12-26

The beta focuses on web and terminal usability, following maintainer feedback. Use the built-in workload. Keep private prompts, credentials and local project data out of issue reports. The [beta form](https://github.com/Yashraj-Jangra/kvgate/issues/new?template=beta.yml) asks for the version, reproduction steps and user impact.

### Review outcome

[Candidate 1](https://github.com/Yashraj-Jangra/kvgate/actions/runs/51978728607) passed cross-platform tests, the team race suite, a separate consumer checkout, sandboxed containers, accessibility checks and signed distribution. The Linux CI runner measured 2.38 ms median startup, 7,212 KiB peak resident memory, 1.24 ms per parse and 0.6933 GiB synthetic mean absolute error. Compare these with the [local baseline](../benchmarks/README.md).

The maintainer prioritized web and terminal usability. A clean Windows clone passed the offline build and checks with a populated Go cache. Browser checks exercised both themes, mobile navigation, keyboard focus, reduced motion, error states and team workflows. The Linux pseudo-terminal rehearsal passed resizing from 80 × 24 to 32 × 10 and 19 × 5, editing, cancellation, exit and terminal restoration. Plain output also passed in `NO_COLOR` and dumb terminals. The issue tracker had no open reports at review time. No unresolved promotion blockers were identified. Broader independent user testing remains open.

### Rehearsal

1. Use the candidate commit to select `ghcr.io/yashraj-jangra/kvgate:sha-5f298d15eaebde3d0a6dfb50349432c498d48b57`. Follow the [download checks](distribution.md) for the matching signed CLI bundle. Check `kvgate version` before comparing reports.
2. From a clean checkout run the [contributor quick start](../CONTRIBUTING.md). Both the v0.8.0 and candidate CLI should pass `examples/kvgate.yaml` at about 33.46 GiB. One GiB equals 1024^3 bytes. The example uses estimated model parameters, a heuristic prompt and 2.5 GiB of fixed overhead.
3. In the [web planner](interface.md), use Enter, arrow keys and Escape in the mobile drawer. Check focus when moving to Compare, and try both themes and reduced motion. Run the browser tests with the built-in session only.
4. In the terminal try `pin`, `requests 80`, `restore` and `q`. Check that the failure and recovery remain visible without color. Test a narrow edit with `:` in fullscreen. Run the isolated Docker exercise and review the [CPU report](../benchmarks/README.md).
5. Stop promotion for a wrong verdict, missing or unverifiable artifact, data loss, unusable primary keyboard flow, failing test or exceeded benchmark limit. Record a fix and repeat affected checks before promotion.

### Feedback and triage

| Finding | Priority | Resolution |
| --- | --- | --- |
| Keyboard users could leave the open mobile drawer | Blocking for keyboard review | Tab wraps within the drawer. Escape returns to the trigger and selection focuses the page heading. |
| Clipped command cursor and hidden quit hint on small terminals | High | Commands scroll horizontally and compact prompts keep the relevant shortcuts. |
| Fullscreen could still emit controls with `NO_COLOR` | High | Falls back to plain line commands. Pipe tests cover LF and CRLF. |
| Local file reads could allocate the entire input | High | Added bounded reads and over-limit exit-code checks. |

### Migration and rollback

Existing budgets within the [input limits](inputs.md) need no conversion. The v1 API, exit codes, team schema and report formats are unchanged. Remove `NO_COLOR` to opt back into the interactive fullscreen display on supported terminals. Before upgrading, record the current image digest and [back up team storage](teams.md). To roll back, stop the new process, select the verified [v0.8.0 binary](https://github.com/Yashraj-Jangra/kvgate/releases/tag/v0.8.0) or `ghcr.io/yashraj-jangra/kvgate:v0.8.0` and restore the matching backup into a separate volume if needed.

### Known limits

Browser automation covers Chromium and synthetic data. It cannot establish screen reader compatibility or all browser and terminal combinations. Tiny displays still need resizing to show all details. The CPU baselines depend on the runner. Synthetic prediction error does not measure real GPU accuracy. Later dependency releases requiring Go 1.26 are deferred to preserve Go 1.25 compatibility.
