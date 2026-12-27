#!/usr/bin/env bash
set -euo pipefail

image=$1
platform=$2
flags=(--platform "$platform" --read-only --cap-drop ALL --security-opt no-new-privileges)
docker run --rm "${flags[@]}" --network none \
  -v "$PWD/examples:/work/examples:ro" -v "$PWD/testdata:/work/testdata:ro" \
  "$image" check --config examples/kvgate.yaml

docker run --rm "${flags[@]}" --network none \
  -v "$PWD/examples:/work/examples:ro" \
  "$image" simulate --scenario examples/simulation.json --trace examples/trace.json --format json |
  jq -e '.passed and .replay.finished == 4 and .costs[0].rental_per_million_output_tokens == null'

docker run --rm "${flags[@]}" --network none \
  -v "$PWD/examples:/work/examples:ro" \
  "$image" calibrate --input examples/staging.json --holdout examples/holdout.json --format json |
  jq -e '.comparison.raw.coverage_pct == 75 and .validation.adjusted.mae_gib == 0.5'
docker run --rm "${flags[@]}" --network none \
  -v "$PWD/examples:/work/examples:ro" "$image" monitor --snapshot examples/staging.prom --format json |
  jq -e '.samples[0].memory_gib == 32 and .samples[0].cache_pct == 62.5'

# Exercise the default command through an actual published port. Use the
# browser-facing Host header to simulate a proxy terminating HTTPS.
cid=$(docker run -d "${flags[@]}" -e KVGATE_ORIGIN=https://planner.example \
  --health-interval=2s --health-start-period=20s -p 127.0.0.1::8787 "$image")
trap 'docker rm -f "$cid" >/dev/null' EXIT
# Docker can forward the port before the emulated server is ready.
for ((i=0; i<60; i++)); do
  status=$(docker inspect --format '{{.State.Health.Status}}' "$cid")
  if [[ "$status" != starting ]]; then break; fi
  sleep 1
done
if [[ "$status" != healthy ]]; then
  docker logs "$cid"
  docker inspect --format '{{json .State.Health}}' "$cid"
  exit 1
fi
base="http://$(docker port "$cid" 8787/tcp)"
curl -fsS "$base/healthz"
docker exec "$cid" /kvgate web --healthcheck
headers=(-H 'Host: planner.example' -H 'Origin: https://planner.example')
curl -fsS "${headers[@]}" "$base/" | grep 'Memory planner' >/dev/null
for asset in favicon stack poses memory-guide kvgate kvgate-dark; do
  curl -fsS "${headers[@]}" "$base/$asset.svg" | grep '<svg' >/dev/null
done
curl -fsS "${headers[@]}" "$base/api/session" | jq '{Scenario:.Initial}' |
  curl -fsS "${headers[@]}" -H 'Content-Type: application/json' --data-binary @- "$base/api/analyze" |
  jq -e '.Result.passed and .Result.peak_vram_gib > 0'
curl -fsS "${headers[@]}" "$base/api/session" | jq '{Scenario:.Initial}' |
  curl -fsS "${headers[@]}" -H 'Content-Type: application/json' --data-binary @- "$base/api/simulate" |
  jq -e '.passed and .replay.finished == 60 and .replay.max_blocked == 32'
jq '{recording:.}' examples/staging.json |
  curl -fsS "${headers[@]}" -H 'Content-Type: application/json' --data-binary @- "$base/api/calibrate" |
  jq -e '.report.profile.training.mean_residual_gib == 2 and .intervals[2].reset'
test "$(curl -s -o /dev/null -w '%{http_code}' "$base/api/session")" = 403
