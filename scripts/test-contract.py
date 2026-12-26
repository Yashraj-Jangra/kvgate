"""Exercise a built binary as an external consumer. No GPU or network service needed."""
import argparse
import json
import os
import subprocess
import sys
from pathlib import Path
from urllib.error import HTTPError
from urllib.request import Request, build_opener, ProxyHandler

from jsonschema import Draft202012Validator
from openapi_spec_validator import validate

plan = {"model": "llama3-8b", "max_vram_pct": 90, "min_concurrency": 16, "max_vram_delta_pct": 5}
small = dict(plan, gpu="t4-16gb")
local = build_opener(ProxyHandler({}))


def check_server(url, binary):
    doc = json.loads(Path("internal/planner/openapi.json").read_bytes())
    validate(doc)
    with local.open(url + "api/v1/openapi.json", timeout=10) as response:
        assert json.load(response) == doc

    def call(name, body=None, status=200):
        path = "/api/v1/" + name
        method = "get" if body is None else "post"
        operation = doc["paths"][path.split("?")[0]][method]
        data = json.dumps(body).encode() if body is not None else None
        req = Request(url.rstrip("/") + path, data, {"Content-Type": "application/json"})
        try:
            response = local.open(req, timeout=10)
        except HTTPError as error:
            response = error
        with response:
            assert response.status == status, (name, response.status, response.read())
            result = json.load(response)
        expected = operation["responses"]["200" if status == 200 else "default"]
        schema = expected["content"]["application/json"]["schema"]
        Draft202012Validator(dict(schema, components=doc["components"])).validate(result)
        return result.get("data", result.get("error"))

    assert call("health")["status"] == "ok"
    for name in ("models", "hardware"):
        ids, offset = set(), 0
        while offset is not None:
            page = call(f"{name}?limit=4&offset={offset}")
            assert page["offset"] == len(ids) and len(page["items"]) <= 4
            ids.update(entry["id"] for entry in page["items"])
            offset = page["next_offset"]
        assert len(ids) == page["total"]
    cli = json.loads(subprocess.check_output([binary, "check", "--config", "examples/kvgate.yaml", "--format", "json"]))
    verdict = call("check", {"plan": plan})
    for field in ("passed", "peak_vram_gib", "weight_gib", "kv_total_gib", "overhead_gib", "max_safe_concurrency"):
        assert cli[field] == verdict[field], field
    assert not call("check", {"plan": small})["passed"]
    assert not call("diff", {"base": plan, "head": small})["passed"]
    assert call("optimize", {"plan": plan})["accepted"]
    assert call("simulate", {"plan": plan})["replay"]["finished"] == 60
    assert call("models?limit=0", status=400)["code"] == "query"
    assert call("check", {"plan": {"model": "unknown"}}, 422)["code"] == "invalid_plan"
    assert call("check", {"plan": {"prompt": "x" * 65536}}, 413)["code"] == "body_limit"
    return verdict["peak_vram_gib"]


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("binary", type=Path)
    parser.add_argument("--sdks", type=Path)
    args = parser.parse_args()
    binary = str(args.binary.resolve())
    env = {k: v for k, v in os.environ.items() if not k.startswith("KVGATE_")}
    with subprocess.Popen([binary, "web", "--port", "0"], env=env, stdout=subprocess.PIPE, text=True) as server:
        try:
            url = server.stdout.readline().split()[2]
            peak = check_server(url, binary)
            print(f"Contract and CLI parity passed at {peak} GiB")
            if args.sdks:
                subprocess.run([sys.executable, args.sdks / "test-python.py", url, str(peak)], check=True)
                subprocess.run(["node", args.sdks / "test-typescript.mjs", url, str(peak)], check=True)
        finally:
            server.terminate()
