# Byte interface notes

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

The kvgate project’s Byte mark is the source for `internal/planner/web/stack.svg` (isometric server, memory chips and Byte), `poses.svg` (success, scan, empty folder and error) and the terminal glyph. These original vectors were drawn in this repository for this interface and carry its Apache-2.0 license. Charts and attention diagrams are generated from evaluated dimensions. No downloaded artwork, external fonts or third-party analytics are used.

## Data boundaries

Dropped model JSON is sent to the chosen planner server with the request. It is parsed in a temporary copy of the session. No uploaded filename is opened. The ZIP includes the submitted JSON as `imported.json`. Review this file and any local configuration paths before sharing the archive. Interactive search uses the same evaluator as the CLI and only includes INT8 alternatives when selected.

## Baseline

In a local headless Chromium sample, v0.3 rendered the sample in 476 ms and responded to a request-count edit in 60 ms. Initial decoded subresources excluding API data were 35,993 bytes. These are single-run observations, including automation overhead.
