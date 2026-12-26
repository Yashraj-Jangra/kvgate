# Host kvgate with Docker

For full-screen ZIP exports, mount a dedicated writable directory with `-v "$PWD/exports:/exports" -w /exports` before the image name. Give UID 65532 write access to that directory. The `e` key creates `kvgate.zip` there and leaves any existing archive intact. Without a mount, files created inside a disposable container are lost on exit.

One Linux image starts the web planner by default. The same image runs `check`, `diff`, `list`, `init`, `simulate`, `calibrate`, `monitor` and `tui`. It contains the Go binary, embedded web assets, bundled planner examples and license. It runs as UID and GID 65532 with no shell, GPU, CUDA, mounted data or outbound connection required for the bundled planner.

| Docker platform | Typical hosts |
| --- | --- |
| `linux/amd64` | Intel or AMD x86-64 servers and PCs |
| `linux/arm64` | Apple silicon with Linux containers, Graviton, 64-bit Raspberry Pi OS |
| `linux/arm/v7` | 32-bit ARMv7 Linux |

Use Docker Engine on Linux or Docker Desktop in Linux container mode. The architecture refers to the host CPU. You can estimate budgets for any supported GPU on any of these hosts. These images do not target Windows containers or ARMv6.

## Pull and start

After the [first publication](#publish-with-github-actions), Docker [selects the platform](https://docs.docker.com/build/building/multi-platform/) for your host. No source checkout is required.

```sh
docker pull ghcr.io/yashraj-jangra/kvgate:latest
docker run -d --name kvgate --restart unless-stopped --read-only --cap-drop ALL --security-opt no-new-privileges -p 127.0.0.1:8787:8787 ghcr.io/yashraj-jangra/kvgate:latest
docker logs kvgate
curl -fsS http://127.0.0.1:8787/healthz
```

Open [the planner](http://127.0.0.1:8787/). The health endpoint returns `ok`. Use `docker stop kvgate` and `docker start kvgate` to stop and restart it. Choose either this container or Compose to avoid a port conflict.

The image listens on all IPv4 interfaces **inside the container**. The [published port](https://docs.docker.com/engine/network/port-publishing/) is restricted to the Docker host. Keep Docker current and use a trusted container network. The default stateless planner has no authentication. Anyone who can access it can view the session, submit estimates and export reports, including configured paths. Use a trusted proxy for remote access.

For persistent projects and authentication, see [team setup and recovery](teams.md) and [deployment recipes](hosting.md). The image includes team support. The default Compose file keeps storage off.

## Compose and updates

Save [compose.yaml](../compose.yaml) in an empty folder or use the repository root. Run these commands there for the first launch and again for upgrades.

```sh
docker compose pull
docker compose up -d --wait
docker compose ps
```

Use `docker compose logs -f` to inspect startup and `docker compose down` to remove the deployment. No database or persistent volume is required. Export work before reloading the page. Settings and pinned comparisons live in the browser session. Theme preference uses browser storage.

Optional settings go in a `.env` file beside `compose.yaml`.

| Variable | Default | Purpose |
| --- | --- | --- |
| `KVGATE_IMAGE` | `ghcr.io/yashraj-jangra/kvgate:latest` | Choose a published tag, digest or local image. |
| `KVGATE_PORT` | `8787` | Port on the Docker host. The container keeps port 8787 for the health check. |
| `KVGATE_ORIGIN` | `http://127.0.0.1:<host-port>` | Browser-facing scheme, hostname and port. Set this to your HTTPS URL behind a proxy. |

For example, set `KVGATE_PORT=9090` and run `docker compose up -d --wait` to use `http://127.0.0.1:9090`. With plain `docker run`, pair `-p 127.0.0.1:9090:8787` with `-e KVGATE_ORIGIN=http://127.0.0.1:9090`.

## Serve a domain over HTTPS

Use a dedicated hostname at the site root. The app uses absolute paths such as `/api/session`. A reverse proxy terminates TLS and enforces authentication. The origin check alone cannot authenticate clients.

1. Point your hostname at the proxy. Allow the proxy to receive HTTP and HTTPS traffic. Keep the application port on loopback.
2. Set `KVGATE_ORIGIN=https://planner.example.com` in `.env`, replacing the example hostname. Run `docker compose up -d --wait`.
3. Configure a proxy on the Docker host to preserve the original `Host` header, including any nonstandard port. Forward requests to `127.0.0.1:8787` over HTTP. The server ignores forwarded host headers.
4. For example, with [Caddy](https://caddyserver.com/docs/caddyfile/directives/reverse_proxy) on the host, run `caddy hash-password` interactively. Replace the placeholder with the [password hash](https://caddyserver.com/docs/caddyfile/directives/basic_auth) and reload Caddy.

```caddyfile
planner.example.com {
    basic_auth {
        planner REPLACE_WITH_PASSWORD_HASH
    }
    reverse_proxy 127.0.0.1:8787
}
```

Sign in at your HTTPS URL and change the request count to confirm the API works. If the proxy is a container, join both services to the same private Docker network and use `kvgate:8787` as the upstream. Remove the application's host port mapping when only the proxy needs access.

## Use your own inputs

The following shell examples run from a repository checkout. Mount only the required folders, with read access for UID 65532. Keep YAML paths relative to the mounted config. Recreate the container after changing the model or prompt.

```sh
IMAGE=ghcr.io/yashraj-jangra/kvgate:latest
docker run --rm --network none "$IMAGE" list
docker run --rm -it --network none "$IMAGE" tui
docker run --rm -it --network none "$IMAGE" tui --fullscreen

# Redacted offline observations and independent validation
docker run --rm --network none -v "$PWD/examples:/work/examples:ro" "$IMAGE" \
  monitor --snapshot examples/staging.prom
docker run --rm --network none -v "$PWD/examples:/work/examples:ro" "$IMAGE" \
  calibrate --input examples/staging.json --holdout examples/holdout.json

# Seeded demo, then the checked-in numeric trace and illustrative rates
docker run --rm --network none "$IMAGE" simulate
docker run --rm --network none -v "$PWD/examples:/work/examples:ro" "$IMAGE" \
  simulate --scenario examples/simulation.json --trace examples/trace.json --format json
docker run --rm --network none -v "$PWD/examples:/work/examples:ro" -v "$PWD/testdata:/work/testdata:ro" "$IMAGE" check --config examples/kvgate.yaml
docker run --rm --network none -v "$PWD/examples:/work/examples:ro" -v "$PWD/testdata:/work/testdata:ro" "$IMAGE" diff --base-config examples/kvgate.yaml --head-model testdata/llama2-7b-mha.json
```

Keep the web planner separate from monitoring credentials. The [calibration workflow](calibration.md) accepts redacted JSON. For live collection, run a separate CLI container with access to the chosen metrics endpoint and pass `monitor --url`. Loopback inside a container refers to that container. For a shared Docker network use the service name. Write profiles and recordings only to a dedicated writable mount.

The example diff intentionally fails the gate. Exit codes are 0 for pass, 1 for a failed budget or regression, and 2 for input or execution errors in kvgate. Use a writable mount for `init` and read-only mounts for analysis.

To use a local Hugging Face `config.json` from the current folder, stop any other instance on the same port first. Supplying a command replaces the image default, so include `web --bind 0.0.0.0`.

```sh
docker run --rm --read-only -p 127.0.0.1:8787:8787 -v "$PWD/config.json:/work/config.json:ro" "$IMAGE" web --bind 0.0.0.0 --model-config /work/config.json
```

The native binary still binds to `127.0.0.1` by default. The `web --origin` flag overrides `KVGATE_ORIGIN`. If you see HTTP 403, check the exact browser URL, proxy Host and Origin. A successful health probe only confirms the server is alive.

## Build from source

Use this path before the first registry publication or to test changes locally. The build downloads the Go builder and Go modules. The final image can run offline.

```sh
docker build -t kvgate:local .
docker run --rm -p 127.0.0.1:8787:8787 kvgate:local
```

To run that image in Compose, set `KVGATE_IMAGE=kvgate:local` in `.env` and use `docker compose up -d --pull never --wait`. To build all platforms into an OCI archive with a multi-platform [Buildx builder](https://docs.docker.com/build/building/multi-platform/), run

```sh
docker buildx build --platform linux/amd64,linux/arm64,linux/arm/v7 --output type=oci,dest=kvgate.tar .
```

## Transfer an image to an offline server

For a server without registry access, use a [Docker save archive](https://docs.docker.com/reference/cli/docker/image/save/). The following example requires a multi-platform image store and a builder that supports multi-platform loading. For a single target, build on a matching host with `docker build -t kvgate:local .` instead of the first command.

```sh
docker buildx build --platform linux/amd64,linux/arm64,linux/arm/v7 --load -t kvgate:local .
docker image save kvgate:local | gzip -1 > kvgate-linux.tar.gz
sha256sum kvgate-linux.tar.gz > kvgate-linux.tar.gz.sha256
```

Copy both files to the server. Verify the transfer and [load the image](https://docs.docker.com/reference/cli/docker/image/load/) there.

```sh
sha256sum -c kvgate-linux.tar.gz.sha256
docker image load -i kvgate-linux.tar.gz
docker run -d --name kvgate --pull never --restart unless-stopped --read-only -p 127.0.0.1:8787:8787 kvgate:local
```

## Publish with GitHub Actions

The [CI workflow](../.github/workflows/ci.yml) runs Go checks, validates Compose and builds and smoke-tests each platform. The [container checks](../.github/scripts/test-image.sh) run an offline example, start the web server and exercise health, session and analysis requests. Docker's [QEMU setup](https://docs.docker.com/build/ci/github-actions/multi-platform/) runs the ARM images on the x86 runner. Pull requests never publish.

After successful checks, every push to `main` publishes `sha-<full-commit>`. Only builds with a stable application version such as `0.9.0` also update `latest`. To test a candidate without changing your deployment, run `docker pull ghcr.io/yashraj-jangra/kvgate:sha-<full-commit>` and pass that image to `bash scripts/demo.sh`. A `v*` tag push publishes the exact tag and SHA tag, leaving `latest` alone. The publish job uses the repository's `GITHUB_TOKEN` with `packages: write`. Ensure Actions and package creation are allowed. If a package with that name already exists, grant the repository write access to it.

GitHub [creates new packages as private](https://docs.github.com/en/packages/working-with-a-github-packages-registry/working-with-the-container-registry). For anonymous pulls, the owner must open **Packages → kvgate → Package settings → Change visibility** and [make the package public](https://docs.github.com/en/packages/learn-github-packages/configuring-a-packages-access-control-and-visibility). This cannot be reversed. To keep it private, use `docker login ghcr.io -u YOUR_GITHUB_USERNAME` and enter a classic personal access token with `read:packages` when prompted.

The publish job pulls all three platforms by digest using its registry credentials and records the verified image in the job summary. This checks authenticated access. Test anonymous access from a signed-out client after making the package public.

Inspect the published index with `docker buildx imagetools inspect ghcr.io/yashraj-jangra/kvgate:latest`. For repeatable deployments, pin `KVGATE_IMAGE` to `ghcr.io/yashraj-jangra/kvgate@sha256:<index-digest>` and retain the previous digest for rollback.
