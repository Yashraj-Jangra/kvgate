"""Development-only contract check for the four SARIF outcomes."""
import json
from pathlib import Path
import subprocess
import sys

import jsonschema


def validate(schema, binary):
    validator = jsonschema.Draft7Validator(schema)
    batch = subprocess.check_output([binary, "gate", "--targets", "examples/targets.json", "--format", "sarif"])
    validator.validate(json.loads(batch))
    for command, config_flag, model_flag in (
        ("check", "--config", "--model-config"),
        ("diff", "--base-config", "--head-model"),
    ):
        for fail in (False, True):
            args = [binary, command, config_flag, "examples/kvgate.yaml", "--format", "sarif"]
            if fail:
                args.extend([model_flag, "testdata/llama2-7b-mha.json"])
            result = subprocess.run(args, stdout=subprocess.PIPE, check=False)
            if result.returncode != int(fail):
                raise RuntimeError(f"unexpected exit {result.returncode} for {args}")
            report = json.loads(result.stdout)
            validator.validate(report)
            run = report["runs"][0]
            if bool(run["results"]) != fail or run["properties"]["passed"] == fail:
                raise RuntimeError(f"inconsistent SARIF verdict for {args}")
            print(command, "fail" if fail else "pass", "validated")


if __name__ == "__main__":
    validate(json.loads(Path(sys.argv[1]).read_bytes()), sys.argv[2] if len(sys.argv) > 2 else "./kvgate")
