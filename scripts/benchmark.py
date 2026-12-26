"""Linux CPU-only release benchmarks. Run from the repository root."""
import argparse
import json
import math
from pathlib import Path
import platform
import re
import statistics
import subprocess
import tempfile
import time


def measure(cli, parser):
    def run(*args):
        return subprocess.check_output(args, text=True, timeout=45).strip()

    version = run(cli, "version")
    samples = []
    for _ in range(11):
        start = time.perf_counter_ns()
        if run(cli, "version") != version:
            raise RuntimeError("CLI version changed")
        samples.append((time.perf_counter_ns() - start) / 1e6)

    rows = json.loads(Path("benchmarks/corpus.json").read_text())
    predictions, errors, peaks = {}, [], []
    with tempfile.TemporaryDirectory() as tmp:
        rss = Path(tmp) / "peak"
        for name, reference in rows.items():
            # Fixed allowlist keeps a corpus entry from selecting arbitrary files.
            if name not in {"kvgate", "serve", "tensor-parallel", "placement"}:
                raise ValueError("unexpected fixture")
            cmd = [cli, "check", "--config", f"examples/{name}.yaml", "--format", "json"]
            result = json.loads(run(*cmd))
            peak = result["peak_vram_gib"]
            predictions[name] = peak
            errors.append(abs(peak - reference))
            for _ in range(3):
                run("/usr/bin/time", "-f", "%M", "-o", rss, *cmd)
                peaks.append(int(rss.read_text()))
    raw = subprocess.check_output(
        [parser, "-test.run=^$", "-test.bench=^BenchmarkModelParse$",
         "-test.benchmem", "-test.benchtime=300ms", "-test.count=5"],
        text=True, cwd="internal/model", timeout=90)
    times = re.findall(r"([0-9.]+) ns/op", raw)
    if len(times) != 5 or min(peaks) <= 0:
        raise RuntimeError("incomplete measurements")
    return {"version": version, "architecture": platform.machine(),
            "synthetic_predictions_gib": predictions,
            "metrics": {"synthetic_mae_gib": statistics.mean(errors),
                        "startup_ms": statistics.median(samples),
                        "peak_rss_kib": max(peaks),
                        "parse_ns": statistics.median(map(float, times))}}


def regressions(report, baseline):
    failures = []
    for key, factor in baseline["limit_factors"].items():
        actual = report["metrics"][key]
        limit = baseline["metrics"][key] * factor
        if not math.isfinite(actual) or actual < 0 or actual > limit:
            failures.append(f"{key} {actual} exceeds {limit}")
    for name, expected in baseline["synthetic_predictions_gib"].items():
        if not math.isclose(report["synthetic_predictions_gib"][name], expected, rel_tol=1e-9):
            failures.append(f"{name} prediction changed, review before updating the reference")
    return failures


if __name__ == "__main__":
    args = argparse.ArgumentParser()
    args.add_argument("cli", type=Path)
    args.add_argument("parser", type=Path)
    args.add_argument("--baseline", type=Path)
    args.add_argument("--output", type=Path)
    options = args.parse_args()
    data = measure(options.cli.resolve(), options.parser.resolve())
    rendered = json.dumps(data, indent=2, allow_nan=False)
    print(rendered)
    if options.output:
        options.output.write_text(rendered + "\n")
    if options.baseline:
        problems = regressions(data, json.loads(options.baseline.read_text()))
        if problems:
            raise SystemExit("\n".join(problems))
