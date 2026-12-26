"""Build reproducible, CPU-only CLI archives and SPDX 2.3 inventories."""
import argparse
import datetime as dt
import gzip
import hashlib
import io
import json
import os
from pathlib import Path
import re
import subprocess
import tarfile
import tempfile
import zipfile

TARGETS = ("linux-amd64", "linux-arm64", "linux-armv7", "darwin-amd64",
           "darwin-arm64", "windows-amd64", "windows-arm64")


def command(*args, env=None):
    return subprocess.check_output(args, env=env, text=True).strip()


def digest(data):
    return hashlib.sha256(data).hexdigest()


def pack(path, files):
    if path.suffix == ".zip":
        with zipfile.ZipFile(path, "w") as archive:
            for name, data in sorted(files.items()):
                archive.writestr(zipfile.ZipInfo(name), data, compress_type=zipfile.ZIP_DEFLATED)
    else:
        with path.open("wb") as stream, gzip.GzipFile(filename="", fileobj=stream, mode="wb", mtime=0) as gz:
            with tarfile.open(fileobj=gz, mode="w") as archive:
                for name, data in sorted(files.items()):
                    info = tarfile.TarInfo(name)
                    info.size = len(data)
                    info.mode = 0o755 if name == "kvgate" else 0o644
                    archive.addfile(info, io.BytesIO(data))


def inventory(name, version, revision, created, binary, modules):
    def package(identifier, title, release):
        return {"SPDXID": identifier, "name": title, "versionInfo": release,
                "downloadLocation": "NOASSERTION", "filesAnalyzed": False,
                "licenseDeclared": "NOASSERTION", "licenseConcluded": "NOASSERTION",
                "copyrightText": "NOASSERTION"}

    root = package("SPDXRef-kvgate", name, version)
    root.update(licenseDeclared="Apache-2.0", sourceInfo="Git revision " + revision,
                checksums=[{"algorithm": "SHA256", "checksumValue": digest(binary)}])
    packages, links = [root], []
    for i, (module, release, _) in enumerate(modules):
        dep = package(f"SPDXRef-dep-{i}", module, release)
        packages.append(dep)
        links.append({"spdxElementId": root["SPDXID"], "relationshipType": "DEPENDS_ON",
                      "relatedSpdxElement": dep["SPDXID"]})
    return {"spdxVersion": "SPDX-2.3", "dataLicense": "CC0-1.0", "SPDXID": "SPDXRef-DOCUMENT",
            "name": name, "documentNamespace": "https://github.com/Yashraj-Jangra/kvgate/sbom/" + digest(binary),
            "creationInfo": {"creators": ["Tool: kvgate-archive"], "created": created},
            "documentDescribes": [root["SPDXID"]], "packages": packages, "relationships": links}


def build(out, target, version, revision, created):
    system, arch = target.split("-")
    env = dict(os.environ, GOOS=system, GOARCH="arm" if arch == "armv7" else arch,
               CGO_ENABLED="0", GOWORK="off", GOARM="7", GOAMD64="v1")
    exe = "kvgate.exe" if system == "windows" else "kvgate"
    with tempfile.TemporaryDirectory() as tmp:
        path = Path(tmp) / exe
        command("go", "build", "-trimpath", "-mod=readonly", "-buildvcs=false",
                "-ldflags=-s -w -buildid=", "-o", path, "./cmd/kvgate", env=env)
        binary = path.read_bytes()
    files = {exe: binary, "LICENSE": Path("LICENSE").read_bytes(), "README.md": Path("README.md").read_bytes()}
    fmt = "{{with .Module}}{{if not .Main}}{{.Path}}|{{.Version}}|{{.Dir}}{{end}}{{end}}"
    deps = command("go", "list", "-mod=readonly", "-deps", "-f", fmt, "./cmd/kvgate", env=env)
    modules = [("Go", command("go", "env", "GOVERSION"), command("go", "env", "GOROOT"))]
    modules.extend(line.split("|") for line in sorted(set(deps.splitlines())) if line)
    for module, _, directory in modules:
        folder = Path(directory)
        if not (folder / "LICENSE").is_file():
            raise RuntimeError("Missing license for " + module)
        for item in ("LICENSE", "NOTICE", "PATENTS"):
            if (folder / item).is_file():
                files[f"licenses/{module}/{item}"] = (folder / item).read_bytes()
    name = f"kvgate-{version}-{target}"
    archive = out / (name + (".zip" if system == "windows" else ".tar.gz"))
    pack(archive, files)
    doc = inventory(name, version, revision, created, binary, modules)
    (out / (name + ".spdx.json")).write_bytes((json.dumps(doc, indent=2) + "\n").encode())
    print(archive.name, digest(archive.read_bytes()), flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("out", type=Path)
    parser.add_argument("--target", choices=TARGETS)
    args = parser.parse_args()
    args.out.mkdir(parents=True, exist_ok=True)
    revision = command("git", "rev-parse", "HEAD")
    epoch = int(command("git", "show", "-s", "--format=%ct", "HEAD"))
    created = dt.datetime.fromtimestamp(epoch, dt.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
    version = re.search(r'const Current = "([^"]+)"', Path("internal/version/version.go").read_text())[1]
    for target in ([args.target] if args.target else TARGETS):
        build(args.out, target, version, revision, created)
