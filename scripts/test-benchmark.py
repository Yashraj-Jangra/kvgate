import copy
import json
from pathlib import Path

from benchmark import regressions

reference = json.loads(Path("benchmarks/baseline.json").read_text())
assert not regressions(reference, reference)
for metric, factor in reference["limit_factors"].items():
    changed = copy.deepcopy(reference)
    changed["metrics"][metric] *= factor
    assert not regressions(changed, reference)
    changed["metrics"][metric] += 1
    assert regressions(changed, reference)
changed = copy.deepcopy(reference)
changed["synthetic_predictions_gib"]["serve"] += 0.1
assert regressions(changed, reference)
print("Benchmark boundaries passed")
