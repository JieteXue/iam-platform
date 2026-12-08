#!/usr/bin/env bash
# Expects a freshly seeded dev database:
#   dropdb iam_dev && createdb iam_dev && DATABASE_URL=... go run ./cmd/iam-seed
# (migration 0005 backfills every old platform with an owner, which would make
#  the "cross-platform escalation denied" scenario fail on a stale database.)
set -euo pipefail

BASE="${BASE:-http://localhost:8080}"
ALICE="a1111111-1111-4111-8111-111111111111"
CAROL="a3333333-3333-4333-8333-333333333333"
PROJECT_X="e1111111-1111-4111-8111-111111111111"

echo "→ healthz"
curl -fsS "$BASE/healthz" >/dev/null

echo "→ users"
curl -fsS "$BASE/api/v1/users?limit=5" | python3 -c 'import json,sys; d=json.load(sys.stdin); assert d["total"] >= 3, d; print("  users:", d["total"])'

check () {
  local name="$1" body="$2" expect="$3"
  local out
  out="$(curl -fsS -X POST "$BASE/api/v1/authorization/check" -H 'Content-Type: application/json' -d "$body")"
  python3 - "$name" "$expect" "$out" <<'PY'
import json, sys
name, expect, out = sys.argv[1], sys.argv[2], json.loads(sys.argv[3])
allowed = out["allowed"]
assert str(allowed).lower() == expect.lower(), (name, out)
print(f"  {name}: {'ALLOW' if allowed else 'DENY'} ({out['reason']})")
PY
}

echo "→ authorization scenarios"
check "global group → teaching admin" \
  "{\"user_id\":\"$ALICE\",\"platform\":\"teaching\",\"resource\":{\"type\":\"\",\"id\":\"\"},\"action\":\"user.manage\"}" true
check "org group → project X approval" \
  "{\"user_id\":\"$ALICE\",\"platform\":\"project\",\"resource\":{\"type\":\"project\",\"id\":\"$PROJECT_X\"},\"action\":\"task.approve\"}" true
check "direct user binding → teaching teacher" \
  "{\"user_id\":\"$CAROL\",\"platform\":\"teaching\",\"resource\":{\"type\":\"\",\"id\":\"\"},\"action\":\"course.create\"}" true
check "cross-platform escalation denied" \
  "{\"user_id\":\"$ALICE\",\"platform\":\"project\",\"resource\":{\"type\":\"\",\"id\":\"\"},\"action\":\"member.manage\"}" false

echo "✓ smoke passed"
