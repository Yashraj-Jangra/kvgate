"""Package versioned, dependency-free clients outside the source tree."""
import argparse
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path


def run(*cmd, cwd=None):
    subprocess.run(cmd, cwd=cwd, check=True)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("out", type=Path)
    parser.add_argument("--test", type=Path, metavar="BINARY")
    args = parser.parse_args()
    out = args.out.resolve()
    out.mkdir(exist_ok=True, parents=True)
    version = re.search(r'const Current = "([^"]+)"', Path("internal/version/version.go").read_text())[1]
    npm = shutil.which("npm.cmd" if os.name == "nt" else "npm")
    tsc = os.environ.get("TSC") or shutil.which("tsc")
    if not npm or not tsc:
        raise SystemExit("Install npm and TypeScript first")
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        py, ts = root / "python", root / "typescript"
        for folder, manifest, package_version in [
            (py, "pyproject.toml", version.replace("-dev", ".dev0")),
            (ts, "package.json", version),
        ]:
            shutil.copytree(Path("sdk") / folder.name, folder)
            shutil.copyfile("LICENSE", folder / "LICENSE")
            p = folder / manifest
            p.write_text(p.read_text().replace('"0.0.0"', json.dumps(package_version)))
        run(sys.executable, "-m", "build", "--wheel", "--no-isolation", "--outdir", root, cwd=py)
        run(tsc, "--strict", "--target", "ES2022", "--module", "NodeNext", "--declaration", "index.ts", cwd=ts)
        run(npm, "pack", "--ignore-scripts", "--pack-destination", root, cwd=ts)
        wheel, package = next(root.glob("*.whl")), next(root.glob("*.tgz"))
        if args.test:
            consumer = root / "consumer"
            consumer.mkdir()
            run(sys.executable, "-m", "pip", "install", "--no-index", "--no-deps", "--target", consumer, wheel)
            run(npm, "install", "--ignore-scripts", "--no-audit", "--no-fund", "--offline", "--prefix", consumer, package)
            for script in ("test-python.py", "test-typescript.mjs"):
                shutil.copyfile(Path("scripts") / script, consumer / script)
            run(sys.executable, "scripts/test-contract.py", args.test, "--sdks", consumer)
        for package in (wheel, package):
            shutil.copyfile(package, out / package.name)


if __name__ == "__main__":
    main()
