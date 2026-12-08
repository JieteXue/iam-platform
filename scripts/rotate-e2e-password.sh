#!/usr/bin/env bash
# Rotate the throwaway `e2e-runner` Keycloak password and write it into the
# git-ignored .env.e2e at the repo root. Run this on the host that owns kcadm
# (the production host), or point KCADM at it. The plaintext is printed once so it can be
# handed to other operators; nothing secret is written outside .env.e2e.
#
#   bash scripts/rotate-e2e-password.sh
#   E2E_USER=e2e-runner KC_ADMIN_PASSWORD=admin bash scripts/rotate-e2e-password.sh
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
KCADM="${KCADM:-/opt/keycloak/bin/kcadm.sh}"
REALM="${KC_REALM:-main}"
E2E_USER="${E2E_USER:-e2e-runner}"
ENV_FILE="${ENV_FILE:-$REPO_ROOT/.env.e2e}"
KC_SERVER="${KC_SERVER:-http://127.0.0.1:18081/auth}"

# Optional non-interactive admin login (kcadm otherwise reuses its own session).
if [[ -n "${KC_ADMIN_PASSWORD:-}" ]]; then
  "$KCADM" config credentials --server "$KC_SERVER" --realm master \
    --user "${KC_ADMIN_USER:-admin}" --password "$KC_ADMIN_PASSWORD"
fi

# Length 36, guaranteed upper (A) + lower (a, hex) + digit + special (!).
PW="Aa1!$(openssl rand -hex 16)"

"$KCADM" set-password -r "$REALM" --username "$E2E_USER" --new-password "$PW"

# Upsert .env.e2e (untracked), preserving any existing BASE lines.
touch "$ENV_FILE"
if grep -q '^E2E_PASSWORD=' "$ENV_FILE"; then
  tmp="$(mktemp)"
  sed "s#^E2E_PASSWORD=.*#E2E_PASSWORD=${PW}#" "$ENV_FILE" > "$tmp"
  mv "$tmp" "$ENV_FILE"
else
  printf 'E2E_PASSWORD=%s\n' "$PW" >> "$ENV_FILE"
fi
grep -q '^E2E_USER=' "$ENV_FILE" || printf 'E2E_USER=%s\n' "$E2E_USER" >> "$ENV_FILE"
grep -q '^E2E_BASE=' "$ENV_FILE" || printf 'E2E_BASE=%s\n' "${E2E_BASE:-https://iam.example.com}" >> "$ENV_FILE"

echo "rotated password for ${E2E_USER} (realm ${REALM})"
echo "E2E_PASSWORD=${PW}"
echo "written to ${ENV_FILE}"
