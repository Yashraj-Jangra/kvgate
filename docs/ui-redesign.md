# Responsive redesign for kvgate

**Proposed scope** · Web planner first, with a matching terminal usability pass. This plan builds on v0.9.0 at `b531d4a`. It leaves the current app, version, formulas, APIs and release tags unchanged.

[Open the planner concept locally](planner-concept.html) from a checkout. Switch themes and try 16 and 80 requests. This offline study uses two fixed results from the bundled v0.9.0 terminal demo and existing Byte vectors. It explores hierarchy and spacing. The production forms, navigation and validation still need implementation.

## What to fix first

A user should be able to answer three questions without hunting through panels. Does it fit? What is limiting it? What can I change next?

Measurements below use the bundled Llama 3 8B example, Chromium, light mode and reduced motion. Positions are CSS pixels from the top of the viewport. The current planner had no page-wide overflow at the ten sampled sizes. It still put key controls out of reach.

| Viewport | Current behavior | Redesign acceptance |
| --- | --- | --- |
| 320 × 568 | Model selector begins at 605 px, GPU at 710 px. Byte disappears. | Show the brand, verdict, model and GPU before the first scroll in the passing demo. Keep room for longer errors and larger text. |
| 390 × 844 | The model starts at 585 px. All 17 initially visible buttons, selects and inputs have at least one dimension below 40 px. | Move secondary actions into a menu. Aim for 44 × 44 px touch targets and put request count within the first screen. |
| 568 × 320 | Peak starts at 241 px and the first model field at 585 px. | Use a short landscape summary. Disable sticky elements when the keyboard or short viewport leaves little height. |
| 760 → 761 px | The model selector jumps from 696 to 250 px wide in a one-pixel resize. | Keep a stacked layout until both panels have enough room. Protect the input column from shrinking below 320 px when side by side. |
| 1440 × 900 | The full rail, configuration and forecast fit. The result card competes with a prominent illustration and saturated navigation. | Keep editing and results together. Give the actual decision the strongest contrast and reserve space for the first failing constraint. |

## Layout and interactions

- **Phone** — One header with Byte, menu and the primary action. Keep system theme as the default and put appearance, import, undo and export in a labeled menu when space runs out. Lead with the verdict, peak / budget, free or excess GiB and a proportional bar. Follow with model, GPU and concurrency. Open detailed configuration inline. Retain a compact summary during editing only when it leaves room for focus and validation.
- **Tablet** — Use container queries for the editor, legend and comparison rows. Try a stacked editor with paired fields before switching to two columns. Use the available panel width after padding and navigation. Keep selection, keyboard focus, scroll position and edits on rotation.
- **Desktop** — Use a collapsible rail, a 320–380 px editor and a flexible results area. Start with a 1,440 px content cap. Group workload, hardware, precision and policy. Keep the active parameter visible beside its effect on the forecast. Never duplicate interactive controls to change their visual order.
- **Every size** — On failure, show the breached rule, amount over the limit and a reversible next action. Distinguish physical capacity from policy. Never suggest a passing configuration until the evaluator checks it. If analysis fails, label any retained result as stale and disable stale exports.

## Visual system

Keep the selected pixel wordmark, Byte's white silhouette and lime antenna. Try softer slate surfaces and a quieter navigation rail. Use cobalt for selection, cool cyan for KV, periwinkle for weights and amber for overhead. Hatch unused capacity and mark overflow with a labeled boundary. Pair each status with a word and an icon.

| Role | Light | Dark |
| --- | --- | --- |
| Canvas / panel | `#F5F7FC` / `#FFFFFF` | `#0B1425` / `#121E32` |
| Text / secondary text | `#16243B` / `#53647D` | `#EAF0FF` / `#ABBBD3` |
| Links and focus | `#2349D8` | `#92ACFF` |
| Pass / warning / fail text | `#047553` / `#925200` / `#B52642` | `#62E5B6` / `#FFD180` / `#FF90A0` |

Start with system fonts, tabular figures, 16 px inputs and body, 14 px labels, a 36–64 px peak, a 4 px spacing scale and 12–18 px corners. Reserve lime `#B5F568` with ink `#0B1425` for one strong highlight. Check contrast after compositing. Design for 4.5:1 body text, 3:1 large text and essential graphics, visible focus and forced colors. Do not rely on color or hover alone.

### Illustration brief

Keep the asset set small. Use original local SVGs, accessible text outside the artwork, intrinsic sizing, transparent backgrounds and no external dependencies.

| Asset | Art direction and placement |
| --- | --- |
| Existing brand marks and favicon | Retain both wordmarks. Use the compact Byte mark at small widths instead of hiding the brand. Verify the silhouette at 16, 24 and 32 px. |
| `stack.svg` | Recompose the desktop illustration around Byte inspecting three floating memory layers. Provide a compact crop for narrow results. Protect the numeric area first. |
| `poses.svg` | Refine the existing scan, folder, success and error poses. Show the folder on an empty library, the scan only during real work and the error beside a recovery action. |
| One new `memory-guide.svg` | Draw a labeled cutaway for the help panel showing weights, KV blocks and reserved space. Mark it illustrative. Generate all quantitative charts from live results. |
| README and release previews | Capture the implemented light and dark planner, a narrow overflow example and a short terminal transcript. Record authorship and licensing in [interface notes](interface.md). |

Use 120–180 ms focus, drawer and panel transitions. Stop activity indicators on completion or cancellation. Disable motion under reduced motion or Quiet mode. Update numerical values and verdicts atomically. Avoid splash screens, simulated progress and interpolated estimates.

## Implementation order

Keep the existing planner usable after every step. Make a focused commit per checked change and update the changelog with shipped behavior. Development version is `0.10.0-dev`. Keep the milestone open until the production checks below pass.

- [ ] **Baseline and shell** — Extend `scripts/visual-check.cjs` with element bounds and focus checks before changing `style.css` and `workbench.css`. Consolidate repeated breakpoint rules, spacing and typography. Add touch, zoom, drawer, theme, command palette and long-name tests. Preserve actions and shortcuts.
- [ ] **Planner** — Build the responsive result and editor in `index.html`, `app.js` and `workspace.js`. Connect the evaluator, chart and accessible legend. Include pass, physical overflow, threshold-only failure, invalid input, waiting and stale results. Check pin, edit, restore and export before moving on.
- [ ] **Compare, Optimize and Hardware** — Keep names, decision, units and deltas together. On phones replace wide rows with stacked summaries and expandable assumptions. Keep sortable headers on desktop. Allow local horizontal scroll for genuinely two-dimensional tables, with keyboard access and a visible cue.
- [ ] **Overview and Model explorer** — Keep heatmaps and attention diagrams legible. Provide a tap and keyboard alternative to hover, textual coordinates and a plain table of the underlying values. Separate measured, supplied, estimated and unavailable values.
- [ ] **Simulator and Calibration** — Reflow replay controls, charts, costs, residuals and input errors in `simulator.css` and `calibration.css`. Keep units near values and the time cursor reachable. Distinguish missing measurements from zero.
- [ ] **Library and team mode** — Cover Saved plans, History, Settings, project roles, revisions, import and export, authentication errors and confirmations. Keep destructive actions distinct from normal edits. Wrap long project names. Check read-only and offline states.
- [ ] **Artwork and polish** — Integrate the small SVG set, every state and reduced-motion alternatives. Audit the asset allowlist in `.dockerignore`, the embedded server, print output and both themes. Refresh public screenshots only after live results agree with the CLI.
- [ ] **Terminal companion** — Match the hierarchy with text and terminal-safe colors. Keep the compact Byte glyph, pass/fail words, memory legend, scrolling command line and keyboard hints. Preserve the plain output protocol. Test 19 × 5, 32 × 10, 80 × 24, resize, SSH, pipes, `NO_COLOR`, `TERM=dumb` and terminal restoration. Never require SVG support in a terminal.

## Acceptance and evidence

The concept was checked in Chromium at 320 × 568, 390 × 844, 568 × 320, 760 × 900, 761 × 900, 820 × 1024, 1024 × 768, 1151 × 768, 1440 × 900 and 1920 × 1080. Repeat this matrix against the live app. A static model label in the study is only a layout reference. Test the real editable field separately.

- [ ] At those sizes, breakpoint edges and 200% browser zoom, verify no page-wide spill, overlaps, clipped units or obscured keyboard focus. Test landscape, large text, a virtual keyboard, safe-area insets, long model and project names and a 320 CSS pixel reflow view. Check Chromium, Firefox, WebKit and at least one real touch device. Record any skipped device checks.
- [ ] Run `scripts/visual-check.cjs`, `scripts/accessibility.cjs` and `scripts/team-check.cjs` using the bundled demo. Review the [interface notes](interface.md). Include keyboard-only, screen-reader and forced-colors reviews. Confirm dialogs, saved state, Escape, command search, touch chart selection and restoration after invalid edits.
- [ ] Use the bundled example. At 16 requests expect 33.46 / 80 GiB, with 46.54 GiB free. At 80 requests expect 97.46 GiB, over by 17.46 GiB. Restore the initial settings and check all exports. These examples use estimated parameters, a heuristic prompt and 2.50 GiB fixed overhead. One GiB equals 1024³ bytes.
- [ ] Compare the same machine and browser before and after. Record median startup and edit latency over five runs, decoded asset size and layout shifts. Investigate a regression over 10% before shipping. No network-dependent runtime assets, analytics or added framework.
- [ ] Run the Go, race, pseudo-terminal, Docker and offline checks from [the project rules](../AGENTS.md) and CI. Attach reviewed before/after images to the change and identify any unresolved limitations. Keep the milestone open until the production UI passes.
