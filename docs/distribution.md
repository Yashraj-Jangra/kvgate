# Install a verified build

Pick a [tagged release](https://github.com/Yashraj-Jangra/kvgate/releases) for a stable download. The [v0.8.0 release](https://github.com/Yashraj-Jangra/kvgate/releases/tag/v0.8.0) includes the API, SDKs and multi-target gates. For v0.9 changes see the [migration notes](beta.md). The v0.7.0 tag predates them.

| System | Archive suffix |
| --- | --- |
| Linux | `linux-amd64.tar.gz`, `linux-arm64.tar.gz`, `linux-armv7.tar.gz` |
| macOS | `darwin-amd64.tar.gz`, `darwin-arm64.tar.gz` |
| Windows | `windows-amd64.zip`, `windows-arm64.zip` |

Each native archive contains the standalone CLI, README and licenses. Each build includes a separate SPDX inventory per platform. For optional team storage use the [official container](../README.md#run-with-docker) or a Go build with `-tags teams`.

## Download and verify

For a tagged release, get the release assets in a new directory using [GitHub CLI](https://cli.github.com/manual/gh_release_download). The example checks the v0.7.0 backfill. Its original tag remains at `bd1eede220609bc8d274af067bfb2d85a1fc8121`. The [distribution run](https://github.com/Yashraj-Jangra/kvgate/actions/runs/51974294845) used the later packaging workflow at the revision below. That revision identifies the signer workflow run. The SPDX `sourceInfo` identifies the original application source.

```sh
set -e
repo=Yashraj-Jangra/kvgate
commit=f37d67c41da91615868000489a77314cab027a5d
gh release download v0.7.0 --repo "$repo" --dir release-070
cd release-070
```

For the v0.8.0 release, use the same procedure with the application commit that triggered the [tag build](https://github.com/Yashraj-Jangra/kvgate/actions/runs/51976846471).

```sh
set -e
repo=Yashraj-Jangra/kvgate
commit=5852943ba8744ca91dce717649469fc8292136fa
gh release download v0.8.0 --repo "$repo" --dir release-080
cd release-080
```

For a main build, use a reviewed checkout at the exact commit with a successful distribution job. From the repository root, use [ORAS](https://oras.land/docs/commands/oras_pull/) to pull the public bundle without a registry login.

```sh
set -e
repo=Yashraj-Jangra/kvgate
commit=$(git rev-parse HEAD)
oras pull "ghcr.io/yashraj-jangra/kvgate:downloads-$commit" -o "downloads-$commit"
cd "downloads-$commit"
```

Run the following from either download directory. Use a recent authenticated GitHub CLI to [verify the attestation](https://cli.github.com/manual/gh_attestation_verify) against the expected repository and workflow source digest. Then verify every listed asset before extracting or installing. Stop if either check fails.

```sh
gh attestation verify SHA256SUMS --repo "$repo" --source-digest "$commit" --bundle provenance.json
sha256sum -c SHA256SUMS
```

On macOS use `shasum -a 256 -c SHA256SUMS`. On Windows use Git Bash for the commands above. Extract the matching archive into an empty directory, run `kvgate version` and add that directory to PATH. For v0.8, install the verified wheel or npm tarball using the [SDK guide](api.md). These packages are distributed as files through GHCR and release assets. The OCI download bundle is separate from the runnable Docker image.

## Package maintainers

Tagged builds include a Homebrew formula (`kvgate.rb`), Scoop manifest (`kvgate.json`) and WinGet version, installer and locale manifests (`YashrajJangra.kvgate*.yaml`). [The generator](../scripts/packages.py) embeds versioned GitHub Release URLs and exact per-architecture hashes. Review the files and test in your tap or bucket before publishing. These are prepared definitions. The workflow does not submit them to external catalogs.

## Upgrade from 0.7

1. Record the current binary version or Docker digest. Save your YAML, local inputs and a [team backup](teams.md) if applicable.
2. Run the old and new CLI against the same config with `check --config kvgate.yaml --format json`. Compare peak GiB, assumptions, thresholds and exit codes. Existing check and diff workflows can stay in place.
3. For team mode, restore the backup into a separate volume and verify access and project revisions before switching over. Never run two writers against the same database.
4. Switch the executable or image reference after validation. Keep the old binary and backup available for rollback. Create a reviewed initial [gate snapshot](integrations.md) before enforcing historical growth.
