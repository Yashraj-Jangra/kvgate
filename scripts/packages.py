"""Generate installer definitions only from actual versioned release files."""
import argparse
import hashlib
import json
import re
from pathlib import Path
import yaml


def render(folder, version):
    if not re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+", version):
        raise ValueError("Expected an unprefixed release version")
    home = "https://github.com/Yashraj-Jangra/kvgate"

    def package(os_name, arch):
        ext = "zip" if os_name == "windows" else "tar.gz"
        file = folder / f"kvgate-{version}-{os_name}-{arch}.{ext}"
        return (f"{home}/releases/download/v{version}/{file.name}",
                hashlib.sha256(file.read_bytes()).hexdigest())

    description = "Offline LLM memory budget checks and capacity planning"
    scoop = {"version": version, "description": description, "homepage": home,
             "license": "Apache-2.0", "architecture": {}, "bin": "kvgate.exe"}
    winget = {"PackageIdentifier": "YashrajJangra.kvgate", "PackageVersion": version,
              "PackageLocale": "en-US", "Publisher": "Yashraj Jangra", "PackageName": "kvgate",
              "PackageUrl": home, "License": "Apache-2.0", "ShortDescription": description,
              "InstallerType": "zip", "NestedInstallerType": "portable",
              "NestedInstallerFiles": [{"RelativeFilePath": "kvgate.exe", "PortableCommandAlias": "kvgate"}],
              "Installers": [], "ManifestVersion": "1.10.0"}
    for arch, cpu, platform in [("amd64", "64bit", "x64"), ("arm64", "arm64", "arm64")]:
        url, sha = package("windows", arch)
        scoop["architecture"][cpu] = {"url": url, "hash": sha}
        winget["Installers"].append({"Architecture": platform, "InstallerUrl": url, "InstallerSha256": sha.upper()})
    (folder / "kvgate.json").write_text(json.dumps(scoop, indent=2) + "\n")
    base = {key: winget[key] for key in ("PackageIdentifier", "PackageVersion", "ManifestVersion")}
    installer = {key: winget[key] for key in ("InstallerType", "NestedInstallerType", "NestedInstallerFiles", "Installers")}
    locale = {key: winget[key] for key in ("PackageLocale", "Publisher", "PackageName", "PackageUrl", "License", "ShortDescription")}
    for suffix, kind, data in [("", "version", {"DefaultLocale": "en-US"}),
                               (".installer", "installer", installer),
                               (".locale.en-US", "defaultLocale", locale)]:
        document = dict(base, **data, ManifestType=kind)
        (folder / f"YashrajJangra.kvgate{suffix}.yaml").write_text(yaml.safe_dump(document, sort_keys=False))
    formula = [f'''class Kvgate < Formula
  desc "{description}"
  homepage "{home}"
  version "{version}"
  license "Apache-2.0"''']
    for os_name, platform in [("darwin", "macos"), ("linux", "linux")]:
        formula.append(f"\n  on_{platform} do")
        for arch, cpu in [("amd64", "intel"), ("arm64", "arm")]:
            url, sha = package(os_name, arch)
            formula.extend([f"    on_{cpu} do", f'      url "{url}"', f'      sha256 "{sha}"', "    end"])
        formula.append("  end")
    formula.append('''
  def install
    bin.install "kvgate"
  end

  test do
    assert_match "kvgate v#{version}", shell_output("#{bin}/kvgate version")
  end
end
''')
    (folder / "kvgate.rb").write_text("\n".join(formula))


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("folder", type=Path)
    parser.add_argument("version")
    args = parser.parse_args()
    render(args.folder, args.version)
