#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

if [[ -z "${TEST_DATABASE_URL:-}" ]]; then
  printf 'TEST_DATABASE_URL must select a local PostgreSQL 16 server\n' >&2
  exit 2
fi

export PVE_BROWSER_INTEGRATION=1

(
  cd frontend
  npm run build
)

go test ./internal/api -run '^TestProductionBrowserIntegration$' -count=1 -timeout=5m -v
