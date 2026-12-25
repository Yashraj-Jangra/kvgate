# Calibration and optional monitoring

A static plan estimates a memory budget. A recording captures what a service actually reported. Compare the two only when their model revision, runtime, placement, memory definition and workload match. Calibration is advisory. No profile is ever loaded by `check`, `diff`, `init` or `simulate`.

## Run the offline example

From a checkout with the binary on your path, run the following commands. The [staging recording](../examples/staging.json), [holdout](../examples/holdout.json) and [Prometheus snapshot](../examples/staging.prom) are synthetic fixtures. They contain no customer data.

```sh
kvgate monitor --snapshot examples/staging.prom
kvgate monitor --input examples/staging.json
kvgate calibrate --input examples/staging.json --holdout examples/holdout.json --save profile.json
kvgate calibrate --profile profile.json --input examples/holdout.json --format json
```

Three of four training samples contain both observed and predicted memory. Their residuals are +1, +2 and +3 GiB. The fitted offset is +2 GiB. A reset-only sample with no memory reading stays in the timeline and the coverage denominator. The two separate holdout measurements have raw errors of +2.5 and +1.5 GiB. The fixed correction leaves errors of +0.5 and −0.5 GiB. Mean absolute error falls from 2 to 0.5 GiB on this example. Real workloads may get worse.

Open **Calibration** in `kvgate web` and select **Load demo**, then **Test demo holdout**. Use the sample slider, arrow keys or tables to inspect each residual. **Save profile** downloads the training summary. **Load profile** reuses an existing fit. **Test another workload** uses the current fit once you import another recording. **Fit current recording** starts over using the new data. Clear or reload to discard the tab's comparison. Imported recordings and profiles are sent to the planner server. Use a trusted instance. The server processes these inputs per request without writing them to disk.

## Recording format

Use one ordered time series per target and workload. Give each recording a `scope` object and a `samples` array. The scope fields below are required for calibration. Use short redacted IDs of up to 96 ASCII characters, starting with a letter or digit. Remaining characters may also include dot, underscore, plus, colon or hyphen.

```json
{
  "scope": {
    "model": "llama3-8b",
    "revision": "demo-r1",
    "engine": "vllm-0.10.0",
    "hardware": "h100-80gb",
    "workload": "short-turns"
  },
  "samples": [
    {"at":"2026-12-01T00:00:00Z","memory_gib":33,"predicted_gib":32,"running":8},
    {"at":"2026-12-01T00:00:02Z","memory_gib":36,"predicted_gib":34,"waiting":2}
  ]
}
```

The tool compares declared IDs. It cannot verify the provenance of your measurements. Include device count, placement, precision and runtime version in these identifiers when they matter. Only a different workload ID on the same model, revision, hardware and engine is eligible for a held-out comparison. Keep validation traffic independent from training. Renaming a recording cannot make it independent.

| Field | Unit and meaning |
| --- | --- |
| `at` | RFC3339 observation timestamp, strictly increasing |
| `reset`, `started_unix_seconds` | Explicit restart marker or process start time in Unix seconds |
| `memory_gib`, `predicted_gib` | Observed and expected memory for the same scope, 1 GiB = 1024^3 bytes |
| `cache_pct` | KV occupancy from 0 to 100 percent |
| `waiting`, `running` | Queued and active request counts |
| `preemptions_total`, `output_tokens_total` | Cumulative event and generated token counters |
| `ttft_seconds_sum`, `ttft_seconds_count` | Paired cumulative histogram sum in seconds and observation count |
| `ttft_seconds`, `output_tokens_per_second` | Direct time-to-first-token reading in seconds and output rate in tokens/s |

Omit missing numeric readings or use null. Zero is a measurement. Supply 1–1024 samples with at least one numeric observation each. Each CLI document and the entire web request are bounded at 1 MiB. The browser limits each file to 1,000,000 bytes. Do not include request bodies, prompts, tokens as text, credentials, user IDs, raw labels or personal data. The importer rejects unknown fields. Numeric traces and timestamps may still be sensitive.

A measured device footprint may include idle reservations, other processes or an engine's preallocated pool. Isolate the workload. Match measurement windows to predictions and compare aggregate predictions only with aggregate device memory. The planner's **Use this plan’s peak** option supplies a single fallback for missing predictions. For CLI input, use `--config plan.yaml` and a separate `--holdout-config other.yaml` if needed. The fallback includes weights, KV and configured buffers. Explicit per-sample predictions take precedence. Confirm the plan represents the same deployment and workload. A full-context peak compared to idle memory will produce a misleading correction.

## Metrics and resets

`monitor --snapshot` reads a single, pre-filtered [Prometheus text exposition](https://prometheus.io/docs/instrumenting/exposition_formats/). Use one logical target per file or endpoint. The collector discards labels and unrecognized series. Duplicate measurements and mixed engines fail rather than silently combining ranks, requests or devices. Pre-filter multi-series exporters upstream. Embedded epoch millisecond timestamps take priority and must agree. For a file without timestamps, provide its actual observation time with `--at`.

| Source | Recognized values |
| --- | --- |
| [vLLM metrics](https://docs.vllm.ai/en/stable/usage/metrics/) | `vllm:kv_cache_usage_perc` or older `gpu_cache_usage_perc`, `num_requests_running`, `num_requests_waiting`, `generation_tokens_total`, `num_preemptions_total` |
| [SGLang metrics](https://docs.sglang.ai/references/production_metrics.html) | `sglang:token_usage`, `num_running_reqs`, `num_queue_reqs`, `generation_tokens_total`, `gen_throughput` |
| Both engines | Engine-prefixed `time_to_first_token_seconds_sum` and `time_to_first_token_seconds_count`. Cache ratios are multiplied by 100. |
| [Device memory](https://github.com/NVIDIA/dcgm-exporter/blob/main/etc/default-counters.csv) | `DCGM_FI_DEV_FB_USED_BYTES` or `kvgate_device_memory_used_bytes` in bytes. Legacy `DCGM_FI_DEV_FB_USED` is interpreted as MiB. Confirm exporter units before use. |
| Process | `process_start_time_seconds` marks a new process when its value changes. |

Adjacent samples produce a token counter delta divided by elapsed seconds and a preemption delta. [Mean TTFT](https://prometheus.io/docs/practices/histograms/) is the change in histogram sum divided by the change in count. No increase in count means no new latency estimate. Direct gauges take precedence. The first reading, missing neighbors, a changed process start time, any counter decrease or an explicit reset prevent deltas across that boundary. A reset hidden by rapid counter growth requires a process start metric or explicit marker. JSON retains cumulative counts and normalized readings. The table shows preemption deltas.

## Explicit live collection

Only `monitor --url` fetches monitoring data. Start with a trusted, pre-filtered metrics endpoint you operate. The following example expects a local service and performs three bounded reads.

```sh
kvgate monitor --url http://127.0.0.1:8000/metrics --samples 3 --interval 2s --timeout 5s \
  --model llama3-8b --revision demo-r1 --engine vllm-0.10.0 \
  --hardware h100-80gb --workload short-turns --output capture.json
```

Each response is limited to 1 MiB. The default is one scrape, a 1-second pause between scrapes and a 5-second timeout per request. Redirects, URL credentials, queries and fragments are rejected. No browser-supplied monitoring URL is supported. Use HTTPS for remote connections. The collector sends no authentication headers. Supply pre-redacted files when access needs credentials. The CLI records UTC collection time when the exporter omits a timestamp.

An engine-only scrape may have no measured device memory. You can inspect service metrics with `monitor` but calibration needs memory measurements. Align the matching device observations by timestamp and scope before importing them. Cache percentages alone cannot establish measured GiB.

## Reading a profile

The residual is observed GiB minus predicted GiB. A positive value indicates underestimation. The correction is the unweighted mean training residual, added to a prediction with a zero floor. Reports show per-pair errors, paired coverage, signed mean residual, mean absolute error (MAE), root mean square error (RMSE) and maximum absolute error in JSON. The holdout never updates the offset.

Profiles contain scope, schema version, the last paired timestamp and training statistics. They omit the raw time series. Age is measured from that last observation. Use `--as-of 2026-12-10T00:00:00Z` for repeatable age checks. The report flags age above 30 days, future timestamps, fewer than three training pairs, increased MAE and incomplete coverage. These are review cues. Validate on fresh traffic and check worst-case errors before changing any buffer.

Saving with `--save` or `--output` is explicit and never overwrites an existing path. Delete those files and browser downloads to remove them. Reports exit 0 on successful analysis and 2 on invalid inputs, missing pairs, unavailable sources or file errors. Warnings are advisory. Static checks retain their existing exit codes.
