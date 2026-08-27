#!/usr/bin/env bash
set -euo pipefail

# smoke_test.sh: build, start the service, hit /healthz, register+resolve, then cleanup.

cd "$(dirname "$0")/.."

DB_PATH="$(mktemp -d)/resolver.db"
PORT="${PORT:-8080}"
BASE="http://127.0.0.1:${PORT}"
SERVER_PID=""

cleanup() {
  if [[ -n "${SERVER_PID}" ]] && kill -0 "${SERVER_PID}" 2>/dev/null; then
    kill "${SERVER_PID}" 2>/dev/null || true
    wait "${SERVER_PID}" 2>/dev/null || true
  fi
  rm -rf "$(dirname "${DB_PATH}")"
}
trap cleanup EXIT

echo "==> building"
go build -o /tmp/resolver-server ./cmd/server

echo "==> starting server on :${PORT}"
DB_PATH="${DB_PATH}" ADDR=":${PORT}" /tmp/resolver-server &
SERVER_PID=$!

echo "==> waiting for health"
for i in $(seq 1 50); do
  if curl -sf "${BASE}/healthz" >/dev/null 2>&1; then
    break
  fi
  sleep 0.2
done

echo "==> healthz"
HEALTH=$(curl -sf "${BASE}/healthz")
echo "   healthz -> ${HEALTH}"
[[ "${HEALTH}" == *'"ok"'* ]] || { echo "healthz did not report ok"; exit 1; }

echo "==> registering package lib"
curl -sf -X POST "${BASE}/api/v1/packages" -H 'Content-Type: application/json' \
  -d '{"name":"lib"}' >/dev/null

echo "==> registering lib@1.0.0"
curl -sf -X POST "${BASE}/api/v1/packages/lib/versions" -H 'Content-Type: application/json' \
  -d '{"version":"1.0.0","dependencies":[]}' >/dev/null

echo "==> registering package app"
curl -sf -X POST "${BASE}/api/v1/packages" -H 'Content-Type: application/json' \
  -d '{"name":"app"}' >/dev/null

echo "==> registering app@1.0.0 (dep lib>=1.0.0)"
curl -sf -X POST "${BASE}/api/v1/packages/app/versions" -H 'Content-Type: application/json' \
  -d '{"version":"1.0.0","dependencies":[{"package":"lib","constraint":">=1.0.0"}]}' >/dev/null

echo "==> resolving manifest"
RESOLVE=$(curl -sf -X POST "${BASE}/api/v1/resolve" -H 'Content-Type: application/json' \
  -d '{"manifest":{"dependencies":[{"package":"app","constraint":">=1.0.0"}]}}')
echo "   resolve -> ${RESOLVE}"
[[ "${RESOLVE}" == *'lib'* ]] || { echo "resolve missing lib"; exit 1; }
[[ "${RESOLVE}" == *'1.0.0'* ]] || { echo "resolve missing 1.0.0"; exit 1; }

echo "==> setting override lib=1.0.0"
curl -sf -X POST "${BASE}/api/v1/overrides" -H 'Content-Type: application/json' \
  -d '{"package":"lib","version":"1.0.0"}' >/dev/null
OVERRIDES=$(curl -sf "${BASE}/api/v1/overrides")
[[ "${OVERRIDES}" == *'lib'* ]] || { echo "overrides missing lib"; exit 1; }

echo "==> audit query"
AUDIT=$(curl -sf "${BASE}/api/v1/audit?entity_type=package")
[[ "${AUDIT}" == *'items'* ]] || { echo "audit missing items"; exit 1; }

echo "==> exporting lockfile"
RESOLVE_ID=$(echo "${RESOLVE}" | sed -n 's/.*"resolution_id":\([0-9]*\).*/\1/p')
LOCKFILE=$(curl -sf "${BASE}/api/v1/resolutions/${RESOLVE_ID}/lockfile")
[[ "${LOCKFILE}" == *'lib'* ]] || { echo "lockfile missing lib"; exit 1; }

echo "==> package search"
SEARCH=$(curl -sf "${BASE}/api/v1/packages?q=li")
[[ "${SEARCH}" == *'lib'* ]] || { echo "search missing lib"; exit 1; }

echo "==> smoke test passed"
