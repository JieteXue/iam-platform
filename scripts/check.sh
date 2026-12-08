#!/usr/bin/env bash
# One-shot pre-commit gate: formatting, build, vet, dependency rules, the full
# Go test suite (on a throwaway database) and the portal type-check + build.
#
#   scripts/check.sh          # everything
#   KEEP_DB=1 scripts/check.sh  # reuse iam_test_check instead of rebuilding it
set -euo pipefail

cd "$(dirname "$0")/.."

DB_NAME="${CHECK_DB:-iam_test_check}"
DB_URL="postgres://localhost:5432/${DB_NAME}?sslmode=disable"
PORTAL_DIR="web/auth-portal"

STEPS=()
DURATIONS=()
STEP_START=0

start_step() {
  STEP_START=$(date +%s)
}

# run <label> <command...> — records the duration, fails the script on error.
run() {
  local label="$1"
  shift
  printf '\n==> %s\n' "$label"
  start_step
  local rc=0
  "$@" || rc=$?
  local elapsed=$(( $(date +%s) - STEP_START ))
  STEPS+=("$label")
  DURATIONS+=("${elapsed}s")
  if [ "$rc" -ne 0 ]; then
    printf 'FAILED: %s (%ss)\n' "$label" "$elapsed" >&2
    print_summary
    exit "$rc"
  fi
  printf 'ok: %s (%ss)\n' "$label" "$elapsed"
}

# Command wrappers so `run` keeps a single argument per step.
fmt_check() {
  local out
  out="$(gofmt -l ./cmd ./internal ./database)"
  if [ -n "$out" ]; then
    printf 'unformatted files (run: gofmt -w <file>):\n%s\n' "$out" >&2
    return 1
  fi
}

# Keycloak treats `kcadm update users/<id> -f file.json` as a full replace and
# clears every field the file does not carry (that is how user profiles were
# wiped). Deployment scripts may only send targeted `-s key=value` updates.
# `users/profile` is the realm's user-profile schema, not a user - allowed.
deploy_guard() {
  local hits
  hits="$(grep -rn --include='*.sh' -E 'update[[:space:]]+"?users/' deployment/prod \
          | grep -F -- ' -f ' | grep -v -- 'users/profile' || true)"
  if [ -n "$hits" ]; then
    printf 'deployment scripts must not PUT a whole Keycloak user (send -s key=value instead):\n%s\n' "$hits" >&2
    return 1
  fi
}

go_checks() {
  go build ./... && go vet ./... && go test ./internal/arch -count=1
}

db_tests() {
  if [ "${KEEP_DB:-0}" != "1" ]; then
    dropdb --if-exists "$DB_NAME"
    createdb "$DB_NAME"
  fi
  TEST_DATABASE_URL="$DB_URL" go test ./internal/... -count=1 -p 1
}

portal_checks() {
  (
    cd "$PORTAL_DIR"
    npx tsc --noEmit -p tsconfig.json
    VITE_AUTH_MODE=oidc VITE_OIDC_ISSUER=/auth/realms/main VITE_OIDC_CLIENT_ID=iam-admin-web npm run build
  )
}

print_summary() {
  [ "${#STEPS[@]}" -eq 0 ] && return 0
  printf '\n%-34s %s\n' "STEP" "TIME"
  printf '%-34s %s\n' "----------------------------------" "------"
  local i
  for i in "${!STEPS[@]}"; do
    printf '%-34s %s\n' "${STEPS[$i]}" "${DURATIONS[$i]}"
  done
}

run "layout guard (file sizes, undocumented packages, stray top-level entries)" python3 scripts/check-layout.py
run "documentation index and links" python3 scripts/check-docs.py
run "command catalog covers every route" python3 scripts/docs/check-catalog-coverage.py
run "gofmt (no rewrite)" fmt_check
run "deployment scripts must not PUT a whole Keycloak user" deploy_guard
run "go build" go build ./...
run "go vet" go vet ./...
run "arch dependency rules" go test ./internal/arch -count=1
run "go test ./internal/... (${DB_NAME})" db_tests
run "portal tsc + vite build" portal_checks

printf '\nAll checks passed.\n'
print_summary
