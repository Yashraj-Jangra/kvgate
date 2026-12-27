# Byte interface notes

## Automated accessibility checks

Run the following from the repository root with the CLI already built. [Playwright](https://playwright.dev/docs/accessibility-testing) starts a fresh Chromium session against an isolated loopback server. The test strips team configuration, rejects external requests and runs axe-core on every offline workspace at 1440 × 980 plus the planner at 390 × 844, in light and dark themes with reduced motion. It fails on detected WCAG 2.0 or 2.1 A and AA violations. Manual keyboard and assistive technology checks are still needed.

```sh
npm install --prefix dist/a11y --ignore-scripts playwright-core@1.61.0 axe-core@4.11.1
node dist/a11y/node_modules/playwright-core/cli.js install chromium --only-shell
NODE_PATH="$PWD/dist/a11y/node_modules" node scripts/accessibility.cjs ./kvgate
```

## Compact navigation

On Linux run `python3 scripts/test-terminal.py ./kvgate` against a built executable. The test uses a private pseudo-terminal and checks live resizing, long edits, cancellation, plain modes and restored settings on exit.

Open the mobile menu with Enter. Up and Down move between visible destinations, Home and End jump to the edges, and Tab stays in the open drawer. Escape returns focus to the menu button. Selecting a workspace moves focus to its heading.

In a narrow full-screen terminal, press `?` for help, `:` to edit and Escape to cancel. Long commands scroll to keep the cursor in view. Set `NO_COLOR=1` or `TERM=dumb` for plain text and line commands.

## Layout study

Start with the bundled Llama 3 8B plan at 8,192 tokens and 16 requests on an H100. On wide screens the workbench keeps editing and results visible together. On narrow screens a compact result stays above the adjustable workload. Long names wrap in headings and remain selectable in the form. Avoid fixed widths for localized labels or numeric units.

```text
1440       Navigation | Title, history controls, save and export
                      | Configuration | Estimated use and Byte
                      |               | Memory segments and legend
                      |               | Physical limits
                      |               | Forecast, grid and devices

320–768    Menu / brand / commands / export
           Title and tools
           Verdict, peak, breakdown
           Configuration
           Details, forecast and assumptions
```

Keyboard flow starts with the command launcher. Pick a model, open Compare, apply a device, adjust the request count and export. The same sequence must be possible with no mouse. A reduced motion preference should leave every verdict and data point available.

## Original artwork

The kvgate project’s Byte mark is the source for `internal/planner/web/stack.svg` (Byte on three floating memory layers), `poses.svg` (success, scan, empty folder and error) and the terminal glyph. The Help panel uses `memory-guide.svg`, a schematic of model weights, KV blocks and a runtime reserve. Text labels remain in HTML and only the live planner bar represents quantities. These original vectors were drawn in this repository for this interface and carry its Apache-2.0 license. Charts and attention diagrams are generated from evaluated dimensions. No downloaded artwork, external fonts or third-party analytics are used.

## Data boundaries

Dropped model JSON is sent to the chosen planner server with the request. It is parsed in a temporary copy of the session. No uploaded filename is opened. The ZIP includes the submitted JSON as `imported.json`. Review this file and any local configuration paths before sharing the archive. Interactive search uses the same evaluator as the CLI and only includes INT8 alternatives when selected.

## Baseline

In a local headless Chromium sample, v0.3 rendered the sample in 476 ms and responded to a request-count edit in 60 ms. Initial decoded subresources excluding API data were 35,993 bytes. These are single-run observations, including automation overhead.

## Visual system

The two-column desktop layout uses an 18 px gap, 16 px cards, soft elevation, a system font and tabular numerals. At 760 CSS pixels and below, peak memory moves above configuration. System follows the OS until you choose a palette. Cobalt and navy anchor the interface. Lime, cyan, orange and hatching separate the four memory components. Text labels remain available in forced colors. The focus ring is 3 px with a 3 px offset. Light and dark text use separate foreground, secondary, border, focus and semantic colors in `style.css`.

Panels enter over 160 ms with opacity and 3 px of movement. The loading indicator waits 180 ms. Reduced motion removes animation and transitions. The terminal respects `KVGATE_REDUCED_MOTION=1` during startup. Full-screen draws static results on changes and resize.

## Repeatable checks

Start `kvgate web` with the bundled demo and no private data. With Node, Playwright Core (1.49 or newer with ARIA snapshots) and its matching Chromium installed, run this from the repository root.

```sh
node scripts/visual-check.cjs http://127.0.0.1:8787/
```

Append `--capture` to refresh the planner, comparison, simulator and calibration images and collect failure, narrow and waiting states in the ignored `dist` directory. Only do this with public fixtures. The test exercises keyboard navigation, the accessibility tree for alerts and live status, touch input, both palettes, reduced motion, long labels and widths from 320 to 1440 CSS pixels. A 720 px viewport at scale factor two models 200% zoom on a 1440 px display. Native screen-reader speech and browser zoom controls require separate manual checks.

A repeat local v0.4 sample measured 340 ms to the first result and 40 ms for the same edit. Subresources were 65,600 decoded bytes. A slower run took 1,256 ms and 93 ms. These observations are for regression triage, not a performance guarantee.
