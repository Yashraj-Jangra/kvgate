import sys
from kvgate_client import Client, APIError

api = Client(sys.argv[1])
plan = {"model": "llama3-8b"}
assert api.health()["status"] == "ok"
assert api.models(limit=1)["next_offset"] == 1
assert api.hardware(offset=1)["offset"] == 1
assert api.check(plan)["peak_vram_gib"] == float(sys.argv[2])
assert not api.diff(plan, dict(plan, gpu="t4-16gb"))["passed"]
assert api.optimize(plan)["best"]["passed"]
assert api.simulate(plan)["replay"]["finished"] == 60
try:
    api.check({"model": "unknown"})
except APIError as err:
    assert (err.status, err.code) == (422, "invalid_plan")
else:
    raise AssertionError("missing APIError")
print("Python SDK passed")
