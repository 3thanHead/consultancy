#!/usr/bin/env bash
# Runs every Go service and the web dev server locally, no GCP or Docker.
# Logs are prefixed per process; Ctrl-C stops everything.
set -euo pipefail
cd "$(dirname "$0")/.."

for cmd in go npm; do
  command -v "$cmd" >/dev/null || { echo "dev: '$cmd' not found on PATH" >&2; exit 1; }
done

if [[ -f .env ]]; then
  set -a; source .env; set +a
fi
# Local runs never call GCP: no ID tokens on gateway -> service calls.
export UPSTREAM_AUTH=none
unset PORT

[[ -d web/node_modules ]] || (cd web && npm ci)

# Kill the whole process group (including `go run` children) on exit.
trap 'trap - INT TERM EXIT; kill 0 2>/dev/null' INT TERM EXIT

run() {
  local name=$1; shift
  ("$@" 2>&1 | sed -u "s/^/[$name] /") &
}

run gateway    env PORT=8080 go run ./services/gateway/cmd/gateway
run leads      env PORT=8081 go run ./services/leads/cmd/leads
run scheduling env PORT=8082 go run ./services/scheduling/cmd/scheduling
run contracts  env PORT=8083 go run ./services/contracts/cmd/contracts
run web        npm --prefix web run dev

echo "dev: web http://localhost:5173  gateway http://localhost:8080  (Ctrl-C to stop)"
wait
