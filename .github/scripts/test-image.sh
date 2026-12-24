#!/usr/bin/env bash
set -euo pipefail

image=$1
platform=$2
flags=(--platform "$platform" --read-only --cap-drop ALL --security-opt no-new-privileges)
docker run --rm "${flags[@]}" --network none \
  -v "$PWD/examples:/work/examples:ro" -v "$PWD/testdata:/work/testdata:ro" \
  "$image" check --config examples/kvgate.yaml

# Exercise the default command through an actual published port. Use the
# browser-facing Host header to simulate a proxy terminating HTTPS.
cid=$(docker run -d "${flags[@]}" -e KVGATE_ORIGIN=https://planner.example \
  -p 127.0.0.1::8787 "$image")
trap 'docker rm -f "$cid" >/dev/null' EXIT
base="http://$(docker port "$cid" 8787/tcp)"
curl --fail --silent --show-error --retry 5 --retry-connrefused "$base/healthz"
docker exec "$cid" /kvgate web --healthcheck
headers=(-H 'Host: planner.example' -H 'Origin: https://planner.example')
curl -fsS "${headers[@]}" "$base/" | grep -q 'Memory planner'
curl -fsS "${headers[@]}" "$base/api/session" | jq '{Scenario:.Initial}' |
  curl -fsS "${headers[@]}" -H 'Content-Type: application/json' --data-binary @- "$base/api/analyze" |
  jq -e '.Result.passed and .Result.peak_vram_gib > 0'
test "$(curl -s -o /dev/null -w '%{http_code}' "$base/api/session")" = 403
