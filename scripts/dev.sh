#!/usr/bin/env bash
# Runs every Go service and every web app's dev server locally, no GCP or
# Docker.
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

[[ -d node_modules ]] || npm ci

# Kill the whole process group (including `go run` children) on exit.
trap 'trap - INT TERM EXIT; kill 0 2>/dev/null' INT TERM EXIT

run() {
  local name=$1; shift
  ("$@" 2>&1 | sed -u "s/^/[$name] /") &
}

# Every Go service (services/<name>/cmd/<name>), each on the default port in
# its main.go (PORT is unset above).
for dir in services/*/; do
  svc=$(basename "$dir")
  [[ -f "services/$svc/cmd/$svc/main.go" ]] || continue
  run "$svc" go run "./services/$svc/cmd/$svc"
done
# Every web app (apps/<name>) runs its dev script; each sets its own port in
# its vite.config.ts.
for pkg in apps/*/package.json; do
  app=$(basename "$(dirname "$pkg")")
  run "$app" npm --prefix "apps/$app" run dev
done

echo "dev: gateway http://localhost:8080; each app prints its URL in its Vite line above (Ctrl-C to stop)"
wait
