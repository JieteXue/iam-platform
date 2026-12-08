#!/usr/bin/env python3
"""End-to-end walkthrough of docs/operations/runbook.md against a running IAM (dev auth).

    IAM_BASE=http://localhost:8080 python3 scripts/test/runbook-walkthrough.py

Creates uniquely-named objects (platform/role/group/invitation) and exercises
the documented commands: platform, permissions, roles, groups, bindings,
invitations, identity resolution, org delegation, disable, audit.
Requires AUTH_MODE=dev (admin requests carry no token).
"""
import json
import os
import time
import urllib.error
import urllib.request

BASE = os.environ.get("IAM_BASE", "http://localhost:8080")
SUFFIX = str(int(time.time()))
SUBJECT = "sub-" + SUFFIX
ACTION = "doc.read." + SUFFIX
ALICE = "a1111111-1111-4111-8111-111111111111"
BOB = "a2222222-2222-4222-8222-222222222222"

def call(method, path, body=None, actor=None, expect=None):
    data = json.dumps(body).encode() if body is not None else None
    req = urllib.request.Request(BASE + path, data=data, method=method)
    req.add_header("Content-Type", "application/json")
    if actor:
        req.add_header("X-IAM-Dev-User", actor)
    try:
        with urllib.request.urlopen(req) as res:
            raw = res.read()
            out = json.loads(raw) if raw else {}
            code = res.status
    except urllib.error.HTTPError as e:
        code = e.code
        out = json.loads(e.read() or b"{}")
    if expect and code != expect:
        raise SystemExit(f"{method} {path} -> {code} (want {expect}): {out}")
    return code, out

# A1 create platform
_, p = call("POST", "/api/v1/platforms", {"code": "rb-platform-" + SUFFIX, "name": "Runbook 平台", "owner_user_ids": [ALICE]}, expect=201)
pid = p["id"]
PLATFORM_CODE = "rb-platform-" + SUFFIX
# A2 owner list
_, owners = call("GET", f"/api/v1/platforms/{pid}/owners", expect=200)
assert owners["total"] == 1, owners
# B1 permission + role + grant
_, perm = call("POST", f"/api/v1/platforms/{pid}/permissions", {"code": ACTION, "name": "读文档"}, expect=201)
_, role = call("POST", f"/api/v1/platforms/{pid}/roles", {"code": "reader-" + SUFFIX, "name": "读者"}, expect=201)
call("PUT", f"/api/v1/roles/{role['id']}/permissions", {"permission_ids": [perm["id"]]}, expect=200)
# D1 platform group + member
_, grp = call("POST", f"/api/v1/platform-admin/{pid}/groups", {"code": "rb-group-" + SUFFIX, "name": "Runbook 组"}, actor="alice", expect=201)
call("POST", f"/api/v1/platform-admin/{pid}/groups/{grp['id']}/members", {"user_id": BOB}, actor="alice", expect=200)
# E binding
call("POST", "/api/v1/group-role-bindings", {"group_id": grp["id"], "platform_id": pid, "role_id": role["id"], "scope": {"type": "GLOBAL"}}, expect=201)
# G check
_, d = call("POST", "/api/v1/authorization/check", {"user_id": BOB, "platform": PLATFORM_CODE, "resource": {"type": "", "id": ""}, "action": ACTION}, expect=200)
assert d["allowed"] is True, d
# F3 invite carol
_, inv = call("POST", f"/api/v1/platform-admin/{pid}/invitations", {"email": "rb-carol-" + SUFFIX + "@dev.local", "role_ids": [role["id"]]}, actor="alice", expect=201)
assert inv["link"].endswith(inv["token"])
# public preview
_, prev = call("GET", f"/api/v1/public/invitations/{inv['token']}", expect=200)
assert prev["status"] == "pending", prev
# accept on first login
_, mine = call("GET", "/api/v1/me/platforms", actor="rb-carol-" + SUFFIX, expect=200)
assert mine["status"] == "active" and mine["invites_applied"] == 1, mine
# F6 resolve identity (bind then resolve)
call("POST", f"/api/v1/users/{ALICE}/identities", {"issuer": "https://kc.test/realms/main", "subject": SUBJECT}, expect=201)
_, r = call("POST", "/api/v1/identity/resolve", {"issuer": "https://kc.test/realms/main", "subject": SUBJECT}, expect=200)
assert r["user_id"] == ALICE, r
# check by subject
_, d2 = call("POST", "/api/v1/authorization/check", {"issuer": "https://kc.test/realms/main", "subject": SUBJECT, "platform": "teaching", "resource": {"type": "", "id": ""}, "action": "user.manage"}, expect=200)
assert d2["allowed"] is True and d2["user_id"] == ALICE, d2
# C1 org + C2 delegate + org admin members
_, members = call("GET", f"/api/v1/org-admin/{pid}/{org['id']}/members", actor="bob", expect=200)
assert "items" in members and "total" in members
# platform-admin parity: roles/permissions/resources/bindings/invitations/owners
_, pa_role = call("POST", f"/api/v1/platform-admin/{pid}/roles", {"code": "pa-reader-" + SUFFIX, "name": "PA 读者"}, actor="alice", expect=201)
_, pa_perm = call("POST", f"/api/v1/platform-admin/{pid}/permissions", {"code": "pa.read." + SUFFIX, "name": "PA 读"}, actor="alice", expect=201)
call("PUT", f"/api/v1/platform-admin/{pid}/roles/{pa_role['id']}/permissions", {"permission_ids": [pa_perm["id"]]}, actor="alice", expect=200)
_, pa_res = call("POST", f"/api/v1/platform-admin/{pid}/resources", {"resource_type": "project", "code": "pa-proj-" + SUFFIX, "name": "PA 项目"}, actor="alice", expect=201)
_, pa_group = call("POST", f"/api/v1/platform-admin/{pid}/groups", {"code": "pa-group-" + SUFFIX, "name": "PA 组"}, actor="alice", expect=201)
_, pa_binding = call("POST", f"/api/v1/platform-admin/{pid}/bindings", {"group_id": pa_group["id"], "role_id": pa_role["id"], "scope_type": "GLOBAL"}, actor="alice", expect=201)
call("GET", f"/api/v1/platform-admin/{pid}/bindings", actor="alice", expect=200)
call("DELETE", f"/api/v1/platform-admin/{pid}/bindings/{pa_binding['id']}", actor="alice", expect=200)
_, pa_inv = call("POST", f"/api/v1/platform-admin/{pid}/invitations", {"email": "pa-" + SUFFIX + "@dev.local", "role_ids": [pa_role["id"]]}, actor="alice", expect=201)
call("POST", f"/api/v1/platform-admin/{pid}/invitations/{pa_inv['invitation']['id']}/resend", actor="alice", expect=200)
call("GET", f"/api/v1/platform-admin/{pid}/owners", actor="alice", expect=200)
call("POST", f"/api/v1/platform-admin/{pid}/owners", {"user_id": BOB}, actor="alice", expect=200)
call("DELETE", f"/api/v1/platform-admin/{pid}/owners/{BOB}", actor="alice", expect=204)
call("PATCH", f"/api/v1/org-admin/{pid}/{org['id']}/settings", {"name": "Runbook 部（改）"}, actor="bob", expect=200)

# disable group then check denies
call("POST", f"/api/v1/platform-admin/{pid}/groups/{grp['id']}/disable", actor="alice", expect=200)
_, d3 = call("POST", "/api/v1/authorization/check", {"user_id": BOB, "platform": PLATFORM_CODE, "resource": {"type": "", "id": ""}, "action": ACTION}, expect=200)
assert d3["allowed"] is False, d3
# H audit
_, logs = call("GET", "/api/v1/audit-logs?limit=5", expect=200)
assert logs["total"] > 0
print(f"runbook walkthrough OK (platform {PLATFORM_CODE})")
