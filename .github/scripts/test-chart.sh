#!/usr/bin/env bash
set -euo pipefail
chart=deploy/helm/kvgate
helm lint "$chart"
base=$(helm template planner "$chart")
if grep -q KVGATE_DB <<<"$base"; then exit 1; fi
if helm template planner "$chart" --set team.enabled=true >/dev/null 2>&1; then exit 1; fi
team=$(helm template planner "$chart" --set team.enabled=true,team.secret=access,team.claim=projects)
grep -q 'path: /readyz' <<<"$team"
grep -q 'secretName: "access"' <<<"$team"
grep -q 'claimName: "projects"' <<<"$team"
grep -q 'KVGATE_TEAM_FILE' <<<"$team"
