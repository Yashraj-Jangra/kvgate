#!/usr/bin/env bash
# Exercise only built-in data. Docker must already have the selected image.
set -euo pipefail
image=${1:-ghcr.io/yashraj-jangra/kvgate:latest}
flags=(--pull never --rm --network none --read-only --user 65532:65532
       --cap-drop ALL --security-opt no-new-privileges --pids-limit 64
       --memory 256m --cpus 1)
printf 'pin\nrequests 80\nrestore\nq\n' |
  docker run -i "${flags[@]}" "$image" tui --fullscreen |
  awk '/33.46/{initial=1} /FAIL/{failed=1} /PASS/ && failed{restored=1}
       {print} END{if (!initial || !failed || !restored) exit 1}'
cid=$(docker run -d "${flags[@]}" "$image" web)
trap 'docker stop -t 2 "$cid" >/dev/null' EXIT
for _ in {1..15}; do
  if docker exec "$cid" /kvgate web --healthcheck; then
    echo "Isolated web demo ready. No published ports or file mounts."
    exit 0
  fi
  sleep 1
done
exit 1
