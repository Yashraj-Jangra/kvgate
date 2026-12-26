# Deployment recipes

Start with [team setup, keys and recovery](teams.md) or the [stateless Docker guide](docker.md). Use a dedicated hostname at the site root and pin a tested image digest before rollout.

## Environment and probes

| Variable | Effect |
| --- | --- |
| `KVGATE_ORIGIN` | Exact browser origin, including scheme and nonstandard port. Native default is `http://127.0.0.1:8787`. Use HTTPS remotely. `web --origin` takes precedence. |
| `KVGATE_DB` | Path to a writable SQLite file in a private directory. The parent must exist. |
| `KVGATE_TEAM_FILE` | Readable JSON access file loaded on startup. Set this and `KVGATE_DB` together. Leave both unset for stateless operation. |
| `KVGATE_IMAGE` | Compose image reference, default `ghcr.io/yashraj-jangra/kvgate:latest`. |
| `KVGATE_PORT` | Compose host port, default 8787. The container listens on 8787. |
| `KVGATE_ACCESS_DIR` | Team Compose directory containing `access.json`. Default `./access` relative to the Compose file. |

`GET /healthz` checks process liveness. `GET /readyz` checks that the server can handle requests and read the projects table when enabled. Both bypass authentication and origin checks, return no data and can be blocked at the public edge. Inspect disk capacity separately. See [Kubernetes probes](https://kubernetes.io/docs/tasks/configure-pod-container/configure-liveness-readiness-startup-probes/).

`GET /metrics` exposes Prometheus text with `kvgate_up` and `kvgate_requests_total`. The counter tracks requests passing origin checks, including unsuccessful authentication, excluding probes and scrapes. There are no identity or project labels. Counters reset on restart. In team mode the endpoint requires admin access. Scrape over a trusted network using the configured host. Prefer a restricted proxy route for monitoring. A full admin key can also change projects.

## Docker Compose

From the repository root on a Linux Docker host, use a fresh directory and protect the printed key. The image runs as UID/GID 65532. If your engine remaps UIDs, use the corresponding host mapping.

```sh
export KVGATE_IMAGE=ghcr.io/yashraj-jangra/kvgate:latest
sudo install -d -o 65532 -g 65532 -m 0700 deploy/access
docker run --rm --network none --read-only -v "$PWD/deploy/access:/data" \
  "$KVGATE_IMAGE" team init /data/access.json
docker compose -f deploy/team.compose.yaml config -q
docker compose -f deploy/team.compose.yaml up -d
curl -fsS http://127.0.0.1:8787/readyz
```

The [stack](../deploy/team.compose.yaml) keeps the access directory read-only and the database in a named volume. Open the loopback URL and sign in as `admin`. For a remote proxy, set `KVGATE_ORIGIN` before starting. Use `docker compose -f deploy/team.compose.yaml run --rm --no-deps kvgate team backup /data/projects.db /data/snapshot.db` before an upgrade. Copy snapshots off-host. Preserve the Compose project name and volume across updates.

## Reverse proxy and SSO

Terminate TLS, use a private upstream and limit request size and rate. Never publish the HTTP backend directly. With ordinary key authentication pass the Authorization header through and strip all incoming `X-Kvgate-Proxy` and `X-Kvgate-Subject` headers. Configure `KVGATE_ORIGIN=https://planner.example.org`. Example Caddy configuration for key authentication on the Docker host follows.

```caddy
planner.example.org {
  reverse_proxy 127.0.0.1:8787 {
    header_up -X-Kvgate-Proxy
    header_up -X-Kvgate-Subject
  }
}
```

For SSO, use an existing [OAuth2 Proxy with NGINX auth_request](https://oauth2-proxy.github.io/oauth2-proxy/7.11.x/configuration/integration/) and your identity provider. The proxy validates the session. Configure `--set-xauthrequest=true` and verify which stable, unique subject your provider supplies. Use a dedicated OAuth2 Proxy instance for this trust domain. Generate a separate `team key` for the proxy. Put its verifier in the top-level `proxy_sha256` field of the access file. Add a member such as `{"id":"ops","role":"guest","projects":["inference"],"subject":"provider-user-id"}`. Use exact, case-sensitive subject values and restart. Keep a recovery admin key secured separately.

The following locations belong inside the TLS virtual host. The protected NGINX include should contain `proxy_set_header X-Kvgate-Proxy "RAW_PROXY_KEY"` with the actual key and a terminating semicolon. Never commit the include. Only the trusted proxy should reach the backend.

```nginx
location /oauth2/ {
    proxy_pass http://127.0.0.1:4180;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-Proto https;
    proxy_set_header X-Auth-Request-Redirect $request_uri;
}
location = /oauth2/auth {
    internal;
    proxy_pass http://127.0.0.1:4180;
    proxy_pass_request_body off;
    proxy_set_header Content-Length "";
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-Proto https;
    proxy_set_header X-Original-URI $request_uri;
}
location / {
    auth_request /oauth2/auth;
    error_page 401 = /oauth2/sign_in;
    auth_request_set $subject $upstream_http_x_auth_request_user;
    proxy_set_header Host $http_host;
    proxy_set_header Authorization "";
    proxy_set_header Cookie "";
    proxy_set_header X-Kvgate-Subject $subject;
    include /etc/nginx/private/kvgate-proxy.conf;
    proxy_pass http://127.0.0.1:8787;
}
```

Keep proxy credentials and subject headers out of logs. Overwrite both headers on every request. Enforce trusted TLS or a private loopback hop to the application. Possession of the proxy key permits impersonation of configured SSO subjects. Verify denied access for missing credentials and unmapped subjects. The app rejects mixed proxy and Authorization credentials. Apply project mutations only with same-origin JSON and a [custom request header](https://cheatsheetseries.owasp.org/cheatsheets/Cross-Site_Request_Forgery_Prevention_Cheat_Sheet.html#employing-custom-request-headers-for-ajaxapi).

## Kubernetes and Helm

The [chart](../deploy/helm/kvgate) creates a ClusterIP service and one replica with a read-only root filesystem. Its default is stateless. Limit network access with your cluster policy and terminate TLS at a trusted ingress. For team mode, provision a dedicated lock-capable ReadWriteOnce PVC named `planner-data` writable by group 65532. Create a Secret named `planner-access` containing the `access.json` key in the same namespace. Keep the raw admin key outside Kubernetes values and rendered manifests.

```sh
helm lint deploy/helm/kvgate
helm upgrade --install planner deploy/helm/kvgate \
  --set team.enabled=true,team.secret=planner-access,team.claim=planner-data \
  --set-string origin=https://planner.example.org
kubectl rollout status deployment/planner
```

Use `--set-string image=ghcr.io/yashraj-jangra/kvgate@sha256:YOUR_DIGEST` with your verified digest. The chart uses Recreate to avoid concurrent SQLite writers. Restart after Secret rotation. Keep the external PVC and Secret on uninstall. Back up before changing the image. Helm rollback alone cannot restore data.

## Portainer and Unraid

**Portainer** — On a standalone Docker endpoint, prepare the access file on the endpoint host. In [Stacks → Add stack → Web editor](https://docs.portainer.io/user/docker/stacks/add), paste the team Compose file. Set `KVGATE_ACCESS_DIR` to an absolute host directory, `KVGATE_ORIGIN` to the browser origin and `KVGATE_IMAGE` to the tested image. Keep the same stack name, deploy, check readiness through the host and verify a saved project after restart. Use a host reverse proxy for the loopback mapping.

**Unraid** — In [Docker → Add Container](https://docs.unraid.net/unraid-os/using-unraid-to/run-docker-containers/managing-and-customizing-containers/), select the official image, Bridge networking and a dedicated local appdata directory on a single pool. Map its data subdirectory read-write to `/data` and its separate access directory read-only to `/run/team`. Grant UID 65532 access. Set `KVGATE_DB=/data/projects.db`, `KVGATE_TEAM_FILE=/run/team/access.json` and the external HTTPS origin. Use `--read-only --cap-drop=ALL --security-opt=no-new-privileges -p 127.0.0.1:8787:8787` in Extra Parameters with a host proxy. Avoid a second published port. Keep SQLite off network shares and moving storage. Verify readiness, sign-in and persistence after recreation.

The automated checks cover local Docker, chart lint and rendering, plus proxy header handling. Verify ingress, file ownership, TLS, SSO logout, backups and restores in your own environment before accepting real data.
