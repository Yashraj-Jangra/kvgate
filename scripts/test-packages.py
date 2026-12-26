"""Check release URL and digest pairing, also with synthetic archives during development."""
import hashlib
import json
from pathlib import Path
import sys
import tempfile
import yaml
import jsonschema
from packages import render

with tempfile.TemporaryDirectory() as tmp:
    root = Path(tmp)
    for os in ("linux", "darwin", "windows"):
        for arch in ("amd64", "arm64"):
            name = f"kvgate-1.2.3-{os}-{arch}." + ("zip" if os == "windows" else "tar.gz")
            (root / name).write_bytes(name.encode())
    render(root, "1.2.3")
    for file in root.glob("kvgate-1.2.3-*"):
        manifest = (root / ("kvgate.json" if file.suffix == ".zip" else "kvgate.rb")).read_text()
        assert "releases/download/v1.2.3/" + file.name in manifest
        assert hashlib.sha256(file.read_bytes()).hexdigest() in manifest
    if len(sys.argv) == 3:
        for file in root.glob("*.yaml"):
            document = yaml.safe_load(file.read_text())
            schema = Path(sys.argv[1]) / (document["ManifestType"] + ".json")
            jsonschema.validate(document, json.loads(schema.read_bytes()))
        jsonschema.validate(json.loads((root / "kvgate.json").read_bytes()),
                            json.loads(Path(sys.argv[2]).read_bytes()))
    print("Package templates passed")
