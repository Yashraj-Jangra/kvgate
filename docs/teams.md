# Self-hosting with projects

The default planner is stateless and unauthenticated. Use it on a trusted machine. Team mode adds a single SQLite database and an operator-owned access file. It requires both settings on every start. Team mode uses the built-in catalog and rejects local startup models or YAML. Existing CLI gates, TUI sessions and calibration commands remain independent of the database.

[Preview Projects](projects.png) · [Deployment recipes](hosting.md) · [Docker basics](docker.md)

## Try it on loopback

These POSIX commands use the official image and an empty Docker volume. Use a distinct volume name for each installation. The volume contains the access file for this local example. For a long-lived instance, mount access separately and read-only as in the [Compose stack](../deploy/team.compose.yaml).

```sh
image=ghcr.io/yashraj-jangra/kvgate:latest
docker pull "$image"
docker volume create kvgate-projects
docker run --rm --network none --read-only -v kvgate-projects:/data "$image" team init /data/access.json
```

Save the printed `key` immediately in a password manager. It is shown once. Keep that output out of logs and source control. The file contains a verifier for the generated 256-bit random key, the `admin` account and a 30-day retention setting. Initialization refuses to overwrite an existing file.

```sh
docker run -d --name kvgate-team --read-only --cap-drop ALL \
  --security-opt no-new-privileges -p 127.0.0.1:8787:8787 \
  -v kvgate-projects:/data -e KVGATE_DB=/data/projects.db \
  -e KVGATE_TEAM_FILE=/data/access.json "$image"
```

Open [the planner](http://127.0.0.1:8787/) in a private browser window. Enter `admin` and the raw key at the Basic authentication prompt. End the private session after use. Basic credentials may be cached by the browser. Use TLS and a trusted reverse proxy for remote access. Restrict direct access to the container port.

For a native build, run `go build -tags teams -o kvgate ./cmd/kvgate` and `./kvgate team init team-access.json`. Start with `KVGATE_TEAM_FILE=team-access.json KVGATE_DB=projects.db ./kvgate web`. The plain Go build excludes the [SQLite driver](https://pkg.go.dev/modernc.org/sqlite) and rejects team settings. Removing **both** environment settings selects the unauthenticated server. Keep deployments explicit.

## Work with a project

1. Open **Projects → New project** and enter `inference`. Names use 1–64 ASCII letters, digits, periods, underscores or hyphens and begin with a letter or digit.
2. Choose the model and hardware. Select **Plan**, name the item `baseline` and use **Save to project**. Change concurrency and save with the same name. Open **History** to load an older revision into your tab. Save it again to make it current. Concurrent saves append in database order. Refresh to see teammates' changes.
3. Set budget limits in **Advanced settings**. As an administrator, save a **Budget policy**. Applying it replaces the VRAM cap, minimum concurrency, prompt cap and growth threshold, including empty limits. The normal planner recomputes the verdict. These are reusable settings. They do not enforce organization-wide restrictions.
4. Load or fit a [Calibration](calibration.md) profile. Choose **Calibration profile** to share its summary. **Apply** freezes the selected profile for comparison in Calibration.

The regular **Save** action is still tab-local. Only **Save to project** persists shared content. Plans store the built-in model filename, hardware, numeric settings, token counts and gate thresholds. They omit prompts, baselines, uploaded models and file paths. Profiles include scope IDs, timestamps and training statistics. Raw recordings stay out of SQLite. Imported data is still submitted to the trusted planner server for analysis. Avoid sensitive names and identifiers.

## Manage access and keys

Generate each new key with `kvgate team key` or `docker run --rm --network none "$image" team key`. Give the raw `key` to its owner over a private channel. Put only the lowercase `sha256` value in the operator file. Use generated keys exclusively. Replace the placeholders below with **different** verifiers. Preserve an administrator account. Restart the service after every edit or revocation.

```json
{
  "retention_days": 30,
  "members": [
    {"id":"admin","role":"admin","sha256":"ADMIN_VERIFIER"},
    {"id":"builder","role":"editor","projects":["inference"],"sha256":"EDITOR_VERIFIER"},
    {"id":"review","role":"guest","projects":["inference"],"sha256":"GUEST_VERIFIER"}
  ]
}
```

| Role | Scope | Capabilities |
| --- | --- | --- |
| Guest | Named projects | Read shared items and history. Calculate, apply settings and export locally. |
| Editor | Named projects | Guest access plus save and delete plans and profiles. |
| Admin | All projects | Editor access plus create and delete projects, manage policies, read audit events and scrape metrics. |

Only the deployment operator can edit credentials. Project grants match exact names, including future projects. Remove stale grants before reusing a deleted name. One identity uses either a key or a proxy subject. The file is limited to 64 KiB. To rotate a key replace its verifier and restart. To revoke, remove the entry and restart. Losing the last key requires restoring or regenerating the operator file outside the web service.

The same key works as a Bearer credential. Give automation a dedicated restricted identity. Use a secret manager and avoid logging headers. The internal web endpoints below may evolve before the versioned API.

| Request | Result |
| --- | --- |
| `GET /api/team` | Current ID, role, allowed existing projects and retention |
| `GET /api/team?project=inference` | Latest revision of each shared item |
| `GET /api/team?project=inference&kind=plan&name=baseline` | Item history, newest first |
| `GET /api/team?audit=1` | Latest 100 successful changes across projects for admins |
| `POST /api/team` | A JSON change, up to 16 KiB, with `Content-Type: application/json` and `X-Kvgate-Write: 1` |

For example, an admin can send `{"Action":"save","Project":"inference","Kind":"policy","Name":"headroom","Data":{"MaxVRAMPct":88}}`. Use `create` or `drop` with just a project, or `delete` with project, kind and name. Successful writes return 204. Authentication, permissions and conflicts return 401, 403 and 409 respectively. Do not send credentials in URLs.

## Backup, recovery and schema changes

Use a single service replica with a local, lock-capable filesystem. Keep space for the database, journal and snapshots. Run maintenance using the same release and UID. The following commands continue the volume example. Use new filenames for every backup and restore.

```sh
manage() {
  docker run --rm --network none --read-only -v kvgate-projects:/data "$image" team "$@"
}
manage backup /data/projects.db /data/before-upgrade.db
docker stop kvgate-team
manage restore /data/before-upgrade.db /data/recovered.db
manage rollback /data/recovered.db
manage migrate /data/recovered.db
```

Backups use [SQLite VACUUM INTO](https://www.sqlite.org/lang_vacuum.html#vacuuminto) with integrity and reference checks. A live backup is supported. Move a copy to protected off-host storage. Preserve the access configuration separately. Restore only trusted files. To serve the recovered instance, use the start command with a new container name and `KVGATE_DB=/data/recovered.db`. Verify membership, project counts, history and policies before retiring the old files. Never run two services against one database.

Schema 1 contains projects, revisions and audit data. Schema 2 adds history and retention indexes. Startup upgrades schema 1 in a transaction. `team rollback DB` removes those indexes and returns to schema 1. Run it only with the server stopped. `team migrate DB` reapplies schema 2. These are schema operations within v0.7. Earlier v0.6 binaries have no team authentication or database support. For application rollback, stop the instance and use a compatible, previously tested image and its matching snapshot. Keep access restrictions in place.

## Retention and deletion

The service supports 256 projects, 128 current items per project and up to 20 revisions per item including its current value. Admins set `retention_days` from 1 to 3650. Startup and hourly cleanup remove expired prior versions and audit rows. The latest version remains until deletion. The audit table records actor, action, project, kind, name and time in the same transaction as each write. It is an operational log, mutable by database administrators. Access attempts and reads are outside this log.

**Delete** removes the item and its history. **Delete project** requires typing the exact name and cascades to revisions. Identifiers in audit rows remain until expiry. Also remove obsolete grants, downloads, exported reports, snapshots and backups according to your retention rules. Removing a container leaves named volumes intact. Protect database files, journals, backups and credentials with filesystem permissions and encryption at rest. The application does not provide disk encryption or guaranteed physical erasure.
