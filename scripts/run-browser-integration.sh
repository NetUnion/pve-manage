#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

if [[ "${PVE_TEST_ISOLATED:-}" != 1 || -z "${TEST_DATABASE_URL:-}" ]]; then
  printf 'Set PVE_TEST_ISOLATED=1 and TEST_DATABASE_URL for dedicated local PostgreSQL 16 /pve_manage_test_admin\n' >&2
  exit 2
fi

export PVE_BROWSER_INTEGRATION=1

(
  cd frontend
  npm run build
)

go test ./internal/api -run '^TestProductionBrowserIntegration$' -count=1 -timeout=5m -v
