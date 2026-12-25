# Workload simulation and cost planning

Use `check` to reserve the full configured context for each concurrent request. Use `simulate` to see how a particular stream of requests fills memory, waits and finishes. Both are offline models. Neither measures hardware speed.

## Try a replay

```sh
kvgate simulate
kvgate simulate --seed 42 --requests 60 --format json
kvgate simulate --scenario examples/simulation.json --trace examples/trace.json
kvgate simulate --config examples/kvgate.yaml --scenario examples/simulation.json
```

The default Llama 3 example finishes all 60 synthetic turns in the 96-step horizon. At most 32 wait at once. Peak memory is about **21.721 GiB**. The static plan reserves 33.46 GiB because it assumes full contexts. A lower simulated peak alone is insufficient to relax a production gate.

Open **Simulator** in `kvgate web`, change the burst size or upload the [four-turn example](../examples/trace.json) with **Load trace**. Drag across the charts or focus the step slider and use the arrow keys. **All steps** exposes every value in a table. **Report JSON** includes numeric trace rows, rate sources and prices. The main **Export plan** button still exports the static plan. The Simulator does not put prices or traces in shared links or snapshots.

In `kvgate tui`, type `simulate`. In `tui --fullscreen`, press **6**. This previews the default seeded workload on the current configuration. Its display is separate from the static exit status. Use the CLI for custom prices and traces.

## Inputs and privacy

Use an ordered JSON array with **numeric counts and IDs only**. Remove identifiers, message bodies, customer names and filenames before using a hosted planner. Counts and timing may still be sensitive. A hosted replay sends the data to the selected server. The CLI reads only local files.

```json
[
  {"arrival": 0, "prompt": 512, "output": 64, "session": 1, "prefix_id": 7, "prefix": 256},
  {"arrival": 1, "prompt": 640, "output": 32, "session": 1, "prefix_id": 7, "prefix": 256}
]
```

- `arrival` is a zero-based scheduling step. Ties use input order. `prompt` is the full input for this turn, including prior messages. `output` counts newly generated tokens. Both must be positive.
- Positive `session` IDs serialize turns. Zero or omitted means independent requests. Prior messages in a trace are already counted in the prompt. A later row remains a standalone replayable input if a previous turn fails.
- Reuse a positive `prefix_id` only for **identical leading tokens**. Its `prefix` length must match across rows and fit each prompt. The tool cannot check token identity. Zero or omitted means no sharing.
- Use at most 512 requests. CLI JSON files are limited to 128 KiB each. The web picker accepts 64 KiB and the whole HTTP request is limited to 128 KiB, including any imported model. Unknown fields are rejected.
- Supply a trace through `--trace` or the scenario's `trace` array, never both. `--seed` and `--requests` override synthetic settings only.

## Scheduler

The [scenario fixture](../examples/simulation.json) demonstrates the JSON structure. Missing fields inherit defaults. Time is discrete. One step advances each admitted turn by up to `decode` output tokens. Steps have **no seconds conversion**. Prefill is allocated at admission. No latency, transfer time, prefix speedup or real serving throughput is inferred.

| Setting | Default | Meaning |
| --- | --- | --- |
| `generator.seed`, `count` | 42, 60 | PCG seed from 0 to 4,294,967,295 and number of turns |
| `generator.spike`, `turns` | 6, 2 | Turns arriving together per step and turns per session |
| `prompt_min`, `prompt_max` | 256, 2048 | Inclusive uniform new input tokens per turn, added to synthetic history |
| `output_min`, `output_max` | 32, 384 | Inclusive uniform output count per turn |
| `generator.prefix` | 128 | Identical leading tokens across synthetic requests |
| `profile.steps`, `decode` | 96, 32 | Horizon of 1–2048 steps and tokens per active turn per step |
| `profile.batch`, `queue` | 16, 64 | Active limit of 1–512 and waiting limit of 0–512 |
| `profile.share`, `retain` | true, 4 | Share whole prefix blocks and retain idle prefixes for this many subsequent steps |
| `profile.preempt` | true | Grow cache as output advances. When disabled, reserve final tokens on admission |
| `profile.fragment_pct` | 0 | Additional unavailable cache space after all buffers, from 0 to 95% |

At each step, continuing turns get priority. The scheduler then tries queued turns and arrivals in order, allowing a smaller turn from another session to fit. Growing turns that lose their space restart from the prompt. The queue keeps the earliest rows up to its limit. Blocked counts exclude rejected turns. Timeline memory is sampled before releasing completed turns. Horizon leftovers count as unfinished.

The static evaluator supplies weights, precision, replicated KV heads, sliding-window behavior and overhead. For each device, subtract its weights and buffers from capacity at the stricter of its engine and VRAM caps. Multiply the smallest remainder by device count for evenly split KV, then apply the fragmentation discount. Avoid counting the same slack in both overhead and fragmentation. Peak GiB includes allocated buffers and cache, excluding unusable free space. Cache pressure divides resident KV by usable KV. A zero capacity shows zero occupied KV and rejected turns.

Only complete prefix blocks on full-context layers are shared. Sliding layers use the rounded window length. Under pressure, unreferenced prefixes are evicted in least-recently-used order, then by numeric ID. The design draws on [vLLM block caching](https://docs.vllm.ai/en/stable/design/prefix_caching/) and [recomputation guidance](https://docs.vllm.ai/en/stable/configuration/optimization/). This simplified scheduler cannot reproduce a specific runtime.

## Costs

The example rates are **illustrative**, with no live market data or measured speed. All monetary inputs use `prices.currency`, default USD. Rates are per device, budgets cover the fleet. Enter only known values. Omitting a number preserves unknown values. Zero is an explicit price.

| Scenario field under `prices` | Calculation |
| --- | --- |
| `hours`, `utilization_pct` | Default 730 powered hours, 25%, 50% and 90% active. Up to 12 scenarios. Active hours = hours × utilization / 100. |
| `rental_per_hour`, `only_bill_active` | Hourly fleet cost = rate × device count. Multiply by powered hours unless active-only billing is enabled. Idle rental is part of the monthly total. |
| `hourly_budget`, `monthly_budget` | Compare central hourly fleet rate and monthly rental with each cap. Equality passes. Supplying a cap requires a rate. |
| `active_watts`, `idle_watts`, `per_kwh` | Fleet monthly electricity = devices × (active watts × active hours + idle watts × idle hours) × kWh price / 1000. |
| `purchase` | Break-even months = fleet purchase / (monthly rent − electricity). No finite recovery if electricity meets or exceeds rent. Financing, taxes, maintenance, cooling, discounts and resale are outside this model. |
| `measured_output_tps` | **Measured fleet output tokens per active second** for this workload. Rental per million = monthly rental × 1,000,000 / (measured rate × active hours × 3600). Without a measurement or active time the result is unknown. |
| `quantized_per_hour` | A separately supplied alternate rate for the same device count and billing schedule. Savings = current rental − alternate rental. Lower memory alone implies no price reduction. |
| `uncertainty_pct` | Default ±10%, range 0–95%. Vary prices and measured throughput independently. The pessimistic unit cost uses high rent and low throughput. Break-even uses high purchase and low net savings. These are scenario bounds, outside any statistical confidence model. |

Compare half and double the chosen batch limit and an alternate weight precision on exactly the same requests. Set top-level `quantize` to `int8` (default), `int4` or an empty string to disable. Negative savings mean the alternate uses more memory or costs more. Verify quality, compatibility and measured performance separately.

For example, two devices at 2 USD/hour for 100 powered hours cost 400 USD. At 50% utilization with 100 measured fleet output tokens/s, the fleet produces 18 million tokens and rental costs about 22.22 USD per million. Each device drawing 300 W active and 100 W idle consumes 20 kWh. At 0.20 USD/kWh, the pair costs 8 USD in electricity. Two devices purchased for 1,000 USD each break even at 2,000 / (400 − 8), about 5.10 months.

Optional provider quotes require `provider` and `rate_date` (YYYY-MM-DD). Include region and instance type. For a different `display` currency, supply `fx` as display units per input unit, `fx_source` and `fx_date`. USD, INR, EUR and GBP are accepted. Check [provider billing terms](https://aws.amazon.com/ec2/pricing/on-demand/) and [ECB reference rate direction](https://www.ecb.europa.eu/stats/policy_and_exchange_rates/euro_reference_exchange_rates/html/index.en.html) when entering figures. No currency service is contacted.

## Automation and interpretation

`--format json` includes the effective input, every step, decision, alternatives and cost ranges. Keep the original model and configuration with the same kvgate version for reproducibility. To repeat the simulation, save the report's `input` object as the scenario. Use the same model and YAML. A trace takes priority over generator settings.

- **0** means all turns completed and supplied rental caps passed.
- **1** means the fixed footprint exceeded its device cap, a turn was rejected or unfinished, or at least one utilization scenario exceeded a rental cap.
- **2** means invalid options, inputs or file errors.

The simulation replaces static concurrency and prompt/output counts. It does not evaluate static prompt limits, minimum concurrency or pinned growth. Run `check` and `diff` separately. A simulated pass does not establish runtime compatibility.
