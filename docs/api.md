# Budget API and clients

Run `kvgate web` and use the printed origin. The API and planner share a process, the same origin checks and [team authentication](teams.md). The default server listens on loopback and requires no credentials. Use a trusted TLS endpoint for remote access. Never put an API key in a URL or public browser bundle.

Read the [OpenAPI 3.1 document](../internal/planner/openapi.json) or get it from `/api/v1/openapi.json` on the running server. The endpoints below use only the built-in models, even if the interactive planner starts with local inputs. A client cannot specify a server path, model upload, prompt body or monitoring URL.

```sh
curl -fsS http://127.0.0.1:8787/api/v1/models?limit=2
curl -fsS http://127.0.0.1:8787/api/v1/check \
  -H 'Content-Type: application/json' \
  -d '{"plan":{"model":"llama3-8b","gpu":"h100-80gb","max_vram_pct":90,"min_concurrency":16,"max_vram_delta_pct":5}}'
```

This workload matches `kvgate check --config examples/kvgate.yaml` in this checkout. Both give about 33.46 GiB of peak VRAM. One GiB equals 1024^3 bytes. The bundled prompt is estimated heuristically. Set `prompt_tokens` for an exact count. The report discloses estimated parameters and overhead assumptions.

| Method and path under `/api/v1` | Inputs and output |
| --- | --- |
| GET `/health` | Readiness status, including the project database in team mode. Infrastructure probes remain at `/healthz` and `/readyz`. |
| GET `/models` | Built-in IDs, display names, initial planning context and optional parameter overrides. |
| GET `/hardware` | Hardware IDs, labels, nominal GiB and notes. |
| POST `/check` | `{"plan":{"model":"llama3-8b"}}` returns the check result with `passed`, findings and memory breakdown. |
| POST `/diff` | `{"base":{"model":"llama3-8b"},"head":{"model":"llama3-8b","concurrency":24}}` returns both reports, changes and the gate decision. A head growth limit takes precedence over the base limit. |
| POST `/optimize` | Supply `plan`, optional `allow_int8` and `rank` of `headroom`, `capacity` or `precision`. Inspect accepted and rejected options, which can be null, and the optional best result. |
| POST `/simulate` | Supply `plan` with optional `seed`, `requests` and `steps`. Defaults are 42, 60 and 96. The simulation uses generated traffic and scheduling rounds. |

Models and hardware accept `limit` from 1 to 100 (default 20) and a zero-based `offset`. Continue with `next_offset` until it is null. Other operations reject query parameters. Plan fields use snake case. Defaults include one H100 80 GiB, BF16 weights and KV, a context capped initially at 8192, 16 concurrent requests, 1024 output tokens, blocks of 16 and 2.5 GiB fixed overhead with 0% variable overhead. Specify `overhead_gib` in the API. The existing YAML field remains `overhead_gb`.

POST requests take a single UTF-8 JSON object of up to 64 KiB. Use exact field names, no duplicates, whole decimal integers for counts and no nulls. The maximum GPU count is 64. Simulation limits are 512 requests and 2048 steps. Successful responses contain `api_version`, `version` and `data`. HTTP 200 includes a valid failed budget. Branch on `data.passed` to enforce a gate. Optimization reports a ranked search, so check for `data.best` there.

Errors have the shape `{"error":{"code":"invalid_plan","message":"..."}}`. Branch on the code. The message may change. HTTP 400 indicates request or query errors, 401 authentication, 403 origin restrictions, 404 an unknown operation, 405 a wrong method, 413 the body limit, 415 media type, 422 an invalid plan and 503 readiness failure. Reverse proxies can return their own errors.

## Install the clients

Use the verified [distribution downloads](distribution.md) for the same build. The Python 3.10+ wheel and Node 20+ package have no third-party runtime dependencies. The TypeScript package contains ESM and type declarations. These commands install from local files and do not rely on matching public registry names.

```sh
python -m pip install --no-index ./kvgate_client-0.8.0-py3-none-any.whl
npm install --offline --ignore-scripts ./kvgate-client-0.8.0.tgz
```

```python
import os
from kvgate_client import APIError, Client

client = Client("http://127.0.0.1:8787", key=os.getenv("KVGATE_KEY"))
try:
    report = client.check({"model": "llama3-8b", "max_vram_pct": 90})
    print(report["passed"], report["peak_vram_gib"], "GiB")
except APIError as error:
    print(error.status, error.code)
    raise
```

```ts
import { Client } from "@kvgate/client";

const client = new Client("http://127.0.0.1:8787", process.env.KVGATE_KEY);
const base = { model: "llama3-8b", max_vram_delta_pct: 5 };
const change = await client.diff(base, { ...base, concurrency: 24 });
console.log(change.passed, change.delta_peak_pct);
```

Both clients return `data` and expose `health`, `models`, `hardware`, `check`, `diff`, `optimize` and `simulate`. They use a 15-second default timeout and refuse redirects. Python takes timeout seconds and TypeScript takes milliseconds. Handle network and timeout exceptions separately. Browser use requires a same-origin host.

## Version policy

The path version and application version are independent. Within v1, clients should tolerate new response fields and operations. Existing required fields and their semantics stay stable. Breaking contract changes require a new path version and migration notes. Numerical results may evolve with the model catalog and formulas. Pin the application version for comparisons. Existing unversioned web endpoints remain internal.

Run `python scripts/test-contract.py ./kvgate` with [development dependencies](../scripts/sdk-requirements.txt) to validate all seven operations and compare the live server with CLI results. The release pipeline repeats this test with the installed clients.
