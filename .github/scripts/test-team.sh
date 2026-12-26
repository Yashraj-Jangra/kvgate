#!/usr/bin/env bash
set -euo pipefail
image=$1
platform=$2
volume=$(docker volume create)
cid=""
cleanup() {
  if [[ -n "$cid" ]]; then docker rm -f "$cid" >/dev/null; fi
  docker volume rm "$volume" >/dev/null
}
trap cleanup EXIT
args=(--platform "$platform" --read-only --cap-drop ALL --security-opt no-new-privileges -v "$volume:/data")
manage() { docker run --rm "${args[@]}" --network none "$image" team "$@"; }
key=$(manage init /data/access.json | jq -er .key)
headers=(-H "Host: planner.example" -H "Authorization: Bearer $key")
start() {
  cid=$(docker run -d "${args[@]}" -p 127.0.0.1::8787 -e KVGATE_ORIGIN=https://planner.example \
    -e KVGATE_DB="/data/$1" -e KVGATE_TEAM_FILE=/data/access.json "$image")
  base="http://$(docker port "$cid" 8787/tcp)"
  for ((i=0; i<60; i++)); do
    if curl -fs "$base/readyz" >/dev/null; then return; fi
    sleep 1
  done
  docker logs "$cid"
  exit 1
}
stop() { docker rm -f "$cid" >/dev/null; cid=""; }
start team.db
test "$(curl -s -o /dev/null -w '%{http_code}' -H 'Host: planner.example' "$base/api/session")" = 401
curl -fsS "${headers[@]}" "$base/metrics" | grep -q kvgate_up
write() {
  curl -fsS "${headers[@]}" -H 'Content-Type: application/json' -H 'X-Kvgate-Write: 1' -d "$1" "$base/api/team"
}
write '{"Action":"create","Project":"staging"}'
write '{"Action":"save","Project":"staging","Kind":"policy","Name":"thresholds","Data":{"MaxVRAMPct":87}}'
manage backup /data/team.db /data/archive.db
stop
verify() {
  curl -fsS "${headers[@]}" "$base/api/team?project=staging" | jq -e 'length==1 and .[0].Data.MaxVRAMPct==87'
}
start team.db
verify
stop
manage restore /data/archive.db /data/restored.db
manage rollback /data/restored.db
manage migrate /data/restored.db
start restored.db
verify
