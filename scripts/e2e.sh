#!/usr/bin/env bash
# Browser end-to-end suite (Playwright) against a deployed portal.
#
#   bash scripts/e2e.sh                # all specs, headless
#   bash scripts/e2e.sh --headed       # watch it run
#   bash scripts/e2e.sh e2e/login.spec.ts
#
# Credentials come from .env.e2e at the repo root (git-ignored):
#   E2E_BASE=https://iam.example.com
#   E2E_USER=e2e-runner
#   E2E_PASSWORD=...
set -euo pipefail
ROOT=$(cd "$(dirname "$0")/.." && pwd)
ENV_FILE="$ROOT/.env.e2e"
if [ ! -f "$ENV_FILE" ]; then
  cat >&2 <<'MSG'
missing .env.e2e at the repo root.

  E2E_BASE=https://iam.example.com
  E2E_USER=e2e-runner
  E2E_PASSWORD=<password>

See docs/testing.md ("Browser end-to-end") for the test account.
MSG
  exit 1
fi
cd "$ROOT/web/auth-portal"
# Per-run output dir: several workers may run specs at the same time against
# one checkout, and a shared test-results/ makes trace writes fail (ENOENT).
RUN_OUT="test-results/run-$(date +%s)-$$"
exec npx playwright test --output "$RUN_OUT" "$@"
