# kvgate product and engineering plan

**Goal** — Given a model, a workload and a budget, show what fits, why it fits, which assumptions matter and how to deploy it. Keep a reproducible offline CLI at the center. A laptop without a GPU must remain enough to make a plan.

[First milestones](#first-milestones) · [Visual direction](#visual-direction) · [Release sequence](#release-sequence) · [Verification](#verification-and-releases)

## Starting point

The [current planner](README.md) estimates weights, KV blocks and overhead, compares devices and precisions, checks a pinned baseline and exports plans. The CLI, web UI and TUI share a Go engine. The [compatibility guide](docs/compatibility.md) records supported layouts and limitations. The [original engineering audit](docs/run-plan.md) describes an older revision.

This file is the live backlog. Checked boxes mean implemented and verified locally. A release requires a separate tag and published artifacts. Future commands, screens and endpoints below are proposals. Keep [changes](CHANGELOG.md) separate from plans.

## First milestones

Work in order within a dependency chain. Independent design and documentation work can ship alongside the engine.

- [x] P01 · Establish this plan and link the existing guides.
- [x] P02 · Record contribution, small-commit, release and design rules in the repository.
- [x] P03 · Use one development version for CLI and SARIF. Test for drift and reject release tags that disagree.
- [x] P04 · Give contributors a conduct policy, private reporting guidance and a reproducible PR checklist.
- [x] A01 · Inspect a local sharded safetensors index without opening any shards. Report declared bytes, distinct shards and tensor count. Reject malformed metadata.
- [x] A02 · Measure local tensor payloads from bounded shard headers. Compare totals with A01. Explain missing, shared and quantized tensors.
- [x] A03 · Surface the weight source in every report. Keep on-disk bytes distinct from live memory, including runtime conversions, padding and offload.
- [x] V01 · Make slow web requests visible with Byte artwork, honest pending states, keyboard feedback and reduced motion.
- [x] V02 · Give the terminal a recognizable Byte header and a delayed indicator for real loading. Preserve plain pipes, SSH and quiet terminals.
- [x] V03 · Build a reusable illustration set and a keyboard-accessible component preview covering success, error, loading and empty states.

## Visual direction

**v0.10 · Responsive design in progress** · [Responsive redesign plan](docs/ui-redesign.md) · [Local interactive concept](docs/planner-concept.html)

- [x] Implement the responsive workspaces, both palettes, local Byte illustrations and compact terminal summary. [View the mobile planner](docs/planner-mobile.png) and [the over-budget state](docs/planner-overflow.png).
- [ ] Complete the remaining real-device and assistive technology checks in the [verification record](docs/ui-redesign.md#verification-record) before closing v0.10. The older design checks below describe previous releases.

Keep Byte's white pixel guardian, cobalt blue and lime antenna. Use dark navy surfaces, restrained borders, legible secondary text and tabular numerals. Reserve lime for the primary action or active location. Label pass, fail and unknown with words and distinct icons. A busy dashboard should still make the decision, peak GiB and limiting factor obvious.

| Surface | Artwork and interaction | Acceptance check |
| --- | --- | --- |
| Project home and docs | Original isometric illustration of Byte assembling memory blocks. Add a real, captioned planner screenshot in both color schemes and a short terminal demo. | The first screen explains the purpose and offers a working example. Figures match a committed fixture. |
| Planner | Keep the budget chart dominant. Link legend focus to segments. Add a labeled memory stack, context versus concurrency heatmap and per-device allocation diagram. | The same numbers are available in text. Touch, keyboard and pointer expose the same details. |
| Compare and optimize | Pin a reference column, highlight changed cells and expose the reason for each failed constraint. | Narrow screens retain the item name, delta, unit and decision. |
| Model explorer | Draw attention, sliding-window, MoE and KV block diagrams from real dimensions. Mark simplified geometry. | Diagrams distinguish parameters from active experts and resident memory. |
| Waiting, empty and failed states | Byte scans blocks while work is pending, holds a folder for an empty library and points to the limiting resource on failure. | No fabricated progress, blocking intro, decorative error noise or concealed assumptions. |
| Terminal | Compact pixel mascot, segmented memory bars, consistent keyboard hints and brief activity frames. | Working narrow, ASCII, no-color and redirected modes. Restore the cursor and terminal on exit. |

### Design process and motion

- [x] Sketch desktop and mobile flows using the same seeded example. Review 320, 390, 768, 1024 and 1440 px, 200% zoom, long model names and translated units before implementing a screen.
- [x] Establish tokens for spacing, type, grid, elevation, radii, chart series, focus rings and semantic colors. Document light, dark, system and high-contrast states.
- [x] Create original SVG masters for Byte poses and explanatory diagrams. Keep a small number of optimized local SVGs and compressed raster previews. Record creator, license, source and purpose for every imported asset. No external fonts, trackers or runtime asset fetches.
- [x] Prototype 120–200 ms selection and panel transitions. Animate opacity and transforms. Never interpolate a verdict, a reported value or a graph into a fictitious result. Delay busy indicators until work is perceptibly slow. Stop on success, failure or cancellation.
- [x] Respect [reduced motion](https://developer.mozilla.org/en-US/docs/Web/CSS/@media/prefers-reduced-motion), provide a static equivalent, preserve focus, and target [WCAG 2.2 AA](https://www.w3.org/TR/WCAG22/). Test screen-reader announcements, contrast, touch and keyboard paths.
- [x] Capture stable visual regression fixtures for both themes, failures, pinned changes, narrow screens, high latency and reduced motion. Measure startup, interaction latency and embedded asset size before and after changes.

## Release sequence

### v0.2 · Trustworthy inputs and estimates

- [x] Finish A01–A03. Support GGUF metadata and quantization blocks with bounded reads and version checks. Test truncated files, duplicate keys, malformed offsets, overflow and mixed tensor types. Keep model parsing independent of inference runtimes.
- [x] Add optional local tokenizer and chat-template support. Include multiple prompt files and tool schemas. Retain exact overrides and clearly labeled offline heuristics.
- [x] Track each input as declared, measured, calculated, estimated or assumed, with units, model revision and source. Show nominal versus usable capacity and the effect of uncertain overhead.
- [x] Add quantization scales, group padding, device-specific buffers, replicated KV heads, uneven per-device sharding and CPU offload budgets. Keep assumptions explicit for unsupported layouts. Plan multimodal token and encoder sizing as a separate opt-in path.
- [x] Reconcile remaining arithmetic, invalid-input and report findings from the historical audit. Add independent hand calculations, regression fixtures, fuzz targets and stable output tests.

**Exit check** — Two offline runs on identical inputs yield identical decisions. Each component can be traced to an input and formula. Unsupported cache layouts fail explicitly. A disk measurement alone cannot turn an uncertain runtime estimate into a pass.

### v0.3 · Optimization, catalogs and engine profiles

- [x] Build a versioned catalog with vendor links, device IDs, capacities, revisions, last verification dates, model licenses and layout fixtures. Cover NVIDIA, AMD, Intel, Apple unified memory, cloud instances and custom hardware.
- [x] Extend model coverage for Llama, Qwen, DeepSeek, Gemma, Phi, Mistral, Mixtral, GPT-OSS, Falcon, GLM, MiniMax, Kimi, embedding and reranking models. Publish a per-layout support matrix. Keep optional search, info and authenticated catalog updates separate from offline checks.
- [x] Start with vLLM and llama.cpp. Follow with SGLang, TensorRT-LLM, Ollama, TGI and MLX. Pin documented engine versions and capture cache policy, allocation limits, communication buffers, prefix sharing, speculative draft models and LoRA pools.
- [x] Add `kvgate optimize`. Enumerate bounded candidates across GPUs, counts, context, concurrency, dtypes and layouts. Enforce user constraints first, then rank by headroom, cost, precision or capacity with deterministic tie breaks. Show rejected choices and unknown support.
- [x] Generate reviewable vLLM, Ollama and Compose configurations for tested mappings. Validate output without launching workloads.

**Exit check** — Rechecking an exported candidate produces its displayed decision. No candidate silently relaxes the minimum precision, context or request count. Memory alone cannot establish throughput or model quality.

### v0.4 · Professional planner and terminal

- [x] Complete V01–V03 and the visual checklist. Start with Planner, Compare, Optimize and Model Explorer. Add Overview, Hardware, saved scenarios, History and Settings when their data exists. Add Simulator and Calibration with v0.5 and v0.6.
- [x] Add multi-plan comparisons, named snapshots, undo/redo, drag-and-drop input, a searchable command palette, inline explanations and safe share links. Exclude prompts, local paths and credentials unless explicitly included.
- [x] Add accessible CSV and print/PDF exports with provenance, buffers, version and warnings. Keep existing JSON, Markdown, SARIF and ZIP exports stable.
- [x] Add optional full-screen TUI panels, live recomputation, keyboard navigation, search, responsive resizing, help and export. Keep line input for scripts and simple SSH sessions.

**Exit check** — A keyboard-only user can load a model, compare plans, identify a failed constraint, fix it and export the plan. Web, terminal and CLI agree on the same fixture.

**v0.4 verification** — [Browser regression checks](scripts/visual-check.cjs) cover the keyboard flow through failure, Fit and export, plus import, share, layout, motion and touch. [Interface notes](docs/interface.md) record measurements, scope and artwork. Alert and status checks use Chromium’s accessibility tree. Native speech and browser zoom controls remain manual verification items. The CLI, planner and terminal report 33.46 GiB for the Llama 3 example. The Linux pseudo-terminal test checks keyboard selection, resizing, safe archive creation and terminal restoration.

### v0.5 · Workload simulation and cost

- [x] Replay anonymized traces or seeded synthetic requests with variable prompt/output lengths, multi-turn sessions, spikes, queues, batch limits, shared prefixes, cache eviction, preemption and fragmentation assumptions.
- [x] Show a timeline of estimated peak memory, blocked requests and cache pressure. Distinguish simulated values from observed measurements.
- [x] Add hourly and monthly rental budgets, idle time, electricity, purchase costs, utilization scenarios, break-even and quantization savings. Default to user-supplied prices. Date optional provider rates and FX sources for USD, INR, EUR and GBP.
- [x] Require throughput measurements for cost per million tokens. Report uncertainty and the sensitivity of each recommendation.

**Exit check** — The same trace, seed, profile and prices reproduce the same result. Missing inputs yield an explanation instead of a fabricated cost or throughput.

**v0.5 verification** — [Simulation guide and worked example](docs/simulation.md) · [Trace fixture](examples/trace.json) · [Scenario fixture](examples/simulation.json). The default CLI and web JSON matched, including all 96 scheduling steps. The terminal preview agreed on 60 completions, peak 21.721 GiB and at most 32 waiting. An exported numeric trace with test prices, dated FX and an example measured-rate field reproduced the same JSON through the CLI. Unpriced replay leaves costs unknown. Missing measured throughput suppresses unit cost. Budget enforcement requires a rental quote.

### v0.6 · Calibration and optional monitoring

- [x] Import redacted staging snapshots and recorded time series before adding live collection. Start with [vLLM metrics](https://docs.vllm.ai/en/stable/usage/metrics/), SGLang and device observations.
- [x] Track observed memory, cache occupancy, queue depth, active requests, preemptions, time to first token and tokens per second. Preserve metric units, timestamps and reset boundaries.
- [x] Compare predictions with measurements by model revision, engine, hardware and workload. Store opt-in calibration profiles, sample counts, residuals and stale-profile warnings. Validate against held-out workloads.
- [x] Add optional `calibrate` and `monitor` commands. Keep network access explicit and avoid collecting prompt bodies.

**Exit check** — Reports disclose profile age, coverage and error. A missing monitoring service cannot break an offline check.

**v0.6 verification** — The [synthetic recording and holdout](docs/calibration.md) give 3/4 training coverage and reduce held-out mean absolute error from 2 to 0.5 GiB. A fixed evaluation date verifies the 30-day warning. Tests cover counter resets, a monitoring outage followed by an offline check, and browser profile download and replay. Production accuracy depends on independent measurements.

### v0.7 · Self-hosting and teams

**Delivery order**

1. Keep the default server stateless. Add an optional Go build tag for SQLite and include it in multi-platform images. Exercise upgrades, safe backups, clean restore and schema rollback with real files.
2. Load operator-managed credentials and project grants. Gate the full planner behind authentication in team mode. Verify guest restrictions, scoped keys, proxy SSO, project isolation and invalid configurations.
3. Add explicit saves for built-in plans, calibration profiles and reusable threshold policies, with version history, deletion, audit events and bounded retention. Expose them in the planner.
4. Add readiness, aggregate metrics, persistent deployment examples and operational guides. Exercise read-only filesystems, restart, recovery and rollback on AMD64, ARM64 and ARMv7.
5. Verify native and browser workflows, update documentation, publish main and check the public image revision.

- [x] Keep stateless mode as the default. Add optional SQLite projects, profiles, history, backup/restore, tested migrations and rollback.
- [x] Add authenticated team mode, read-only guests, scoped API keys, admin controls, SSO integration, audit events, retention and shared policy bundles.
- [x] Add readiness, Prometheus metrics, deployment environment reference, proxy examples, Helm, Portainer and Unraid guides. Test read-only containers, persistent volumes and recovery on supported architectures.

**Exit check** — Restore a backup to a clean instance, verify project isolation and demonstrate an upgrade rollback. Document trust boundaries and data deletion.

**v0.7 verification** — Real SQLite files and a read-only AMD64 container passed backup, restart, clean restore and the schema 2 → 1 → 2 round trip. Guest and editor tests cover project isolation. Browser tests exercise both roles of administrator and guest, shared profiles and policy application. CI repeats the container lifecycle under ARM64 and ARMv7 emulation. Helm templates are linted and rendered in both modes. Live identity-provider, cluster, Portainer and Unraid deployment checks remain operator-specific. See [recovery and data deletion](docs/teams.md) and [hosting](docs/hosting.md).

### v0.8 · Integrations and distribution

**Delivery order**

1. Publish a bounded, versioned OpenAPI contract for the built-in planner. Check CLI parity, pagination, error responses and team authentication before packaging Python and TypeScript clients.
2. Add repeatable multi-target gates, centrally supplied policy limits, baseline drift and SARIF. Run the composite Action in a clean consumer checkout. Test comment updates and optional delivery with synthetic events and no external messages.
3. Build reproducible native archives, dependency inventories and SDK packages. Attest checksums with GitHub Actions, verify signatures and test public pull and recovery. Generate package manager manifests using release URLs and artifact digests.
4. Run cross-platform tests, document upgrade and verification steps and verify the published commit from a clean environment.

- [x] Design an OpenAPI contract for `/api/v1` check, diff, optimize, simulate, models, hardware and health. Add bounded requests, typed errors, pagination, version policy and contract tests before publishing Python and TypeScript SDKs.
- [x] Test the composite Action in a consumer repository. Add one updated PR comment, multi-target gates, historical drift, SARIF integration, organization policies, GitLab CI, Jenkins and optional Slack notifications.
- [x] Publish native archives with licenses, checksums, SBOMs and signed provenance. Verify public container pulls in a clean client. Prepare Homebrew, Scoop and Winget packages after stable artifact URLs exist.

**Exit check** — A clean consumer can reproduce a local verdict through CLI, API and CI. Check upgrade paths, signatures and anonymous downloads independently.

**v0.8 verification**

- [Cross-platform CI](https://github.com/Yashraj-Jangra/kvgate/actions/runs/51974245670) ran a separate consumer checkout and installed the [Python and TypeScript clients](docs/api.md). Both the published v0.7.0 and v0.8.0 Windows builds passed the example at 33.46 GiB (1 GiB = 1024^3 bytes). API and CLI checks agreed on the unrounded peak.
- [Release verification](docs/distribution.md) covered the original v0.7.0 tag, signed checksums, the 17-file v0.8 manifest, anonymous GHCR downloads, all three Linux image platforms and team backup and restore. Tagged builds generate package definitions for review. External catalog submissions remain separate.
- [CI integrations](docs/integrations.md) include GitLab and Jenkins examples. GitHub Actions ran the consumer gate. The notification tests used mock PR and Slack endpoints. No live notifications were sent.

### v0.9 · Hardening and public beta

**Delivery order**

1. Bound local reads, test invalid and large inputs and verify terminal fallbacks across operating systems.
2. Establish a synthetic, privacy-safe corpus. Measure startup, resident memory and parsing on Linux and compare candidate results with a recorded reference.
3. Run a sandboxed demo, automated browser accessibility checks and contributor setup from a clean checkout. Review dependency updates and run the team race suite.
4. Publish a commit-pinned candidate on main, invite feedback and record issues, upgrade checks, limitations and rollback steps before promotion. Keep the public release tag separate.

- [x] Maintain an anonymized benchmark corpus and publish reproducible prediction-error, startup, peak RAM and parsing benchmarks. Set regression thresholds from measured baselines.
- [x] Exercise large and hostile input fixtures, race checks, cross-platform terminal behavior, browser accessibility, dependency updates, sandboxed demos and contributor onboarding.
- [x] Run a documented release candidate cycle with user feedback, migration notes, known limitations and triaged blockers.

**v0.9 verification** — [Candidate review and migration](docs/beta.md) · [CPU measurements](benchmarks/README.md) · [Terminal and web checks](docs/interface.md) · [Candidate CI](https://github.com/Yashraj-Jangra/kvgate/actions/runs/51978728607). The corpus contains only synthetic examples. The review incorporates maintainer usability feedback. Real device calibration and independent accessibility testing remain open.

### v1.0 · Stable release

- [ ] Freeze the documented CLI, config, result schema, API and exit-code contracts. Publish compatibility and deprecation windows, upgrade notes and a support policy.
- [ ] Run a clean-install matrix across supported OS, CPU, browser and Docker combinations. Verify artifacts, rollback, example plans, contributor docs and public package access at the exact release commit.

## Verification and releases

| Change | Required evidence |
| --- | --- |
| Formula or parser | Hand-worked expected value, boundary and invalid cases, no-network regression test, assumptions and compatibility notes |
| User interface | Real interaction, responsive screenshots or terminal transcript, error path, accessible fallback and agreement with CLI |
| Hosted service | Local-only defaults, input limits, privacy review, health and export checks, documented deployment and recovery |
| Release | Clean tree, green CI, aligned versions, changelog, reproducible artifacts, verified pull/install and rollback instructions |

Use [AGENTS.md](AGENTS.md) for working rules and [CONTRIBUTING.md](CONTRIBUTING.md) for local setup. Track one reviewable change per commit. Keep incomplete work unchecked. Move milestones only with a recorded reason. Public releases require explicit authorization.
