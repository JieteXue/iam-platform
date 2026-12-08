#!/usr/bin/env python3
"""Measure how long a revoked group membership takes to stop authorizing.

The script sets up a reusable probe (permission `revocation.probe.read`, role
`revocation-probe`, group `revocation-probe`) inside one platform, then:

1. adds a member and confirms the check allows the probe permission,
2. removes the member and polls the check endpoint until it denies,
3. reports the elapsed milliseconds (cache TTL + invalidation latency).

    python3 scripts/test/revocation_latency.py                                  # local dev
    python3 scripts/test/revocation_latency.py --base https://iam.example.com --token "$SERVICE_TOKEN"

Admin calls use dev mode by default; on 生产 pass an admin token via --admin-token.
"""
from __future__ import annotations

import argparse
import json
import time
import urllib.error
import urllib.request

BOB = "a2222222-2222-4222-8222-222222222222"
PROBE_PERMISSION = "revocation.probe.read"
PROBE_ROLE = "revocation-probe"
PROBE_GROUP = "revocation-probe"


class Client:
    def __init__(self, base: str, admin_token: str = "", service_token: str = "") -> None:
        self.base = base.rstrip("/")
        self.admin_token = admin_token
        self.service_token = service_token

    def call(self, method: str, path: str, body: dict | None = None, service: bool = False) -> dict:
        data = json.dumps(body).encode() if body is not None else None
        headers = {"Content-Type": "application/json"}
        token = self.service_token if service else self.admin_token
        if token:
            headers["Authorization"] = f"Bearer {token}"
        req = urllib.request.Request(self.base + path, data=data, headers=headers, method=method)
        try:
            with urllib.request.urlopen(req, timeout=10) as res:
                raw = res.read()
                return json.loads(raw) if raw else {}
        except urllib.error.HTTPError as err:
            raise SystemExit(f"{method} {path} -> {err.code}: {err.read().decode()}") from err

    def try_call(self, method: str, path: str, body: dict | None = None) -> None:
        try:
            self.call(method, path, body)
        except SystemExit:
            pass


def ensure_probe(api: Client, platform_id: str) -> tuple[dict, dict, dict]:
    perms = api.call("GET", f"/api/v1/platforms/{platform_id}/permissions")["items"]
    perm = next((p for p in perms if p["code"] == PROBE_PERMISSION), None)
    if not perm:
        perm = api.call("POST", f"/api/v1/platforms/{platform_id}/permissions", {
            "code": PROBE_PERMISSION, "name": "撤销延迟探针",
            "resource_type": "probe", "action": "read",
        })

    roles = api.call("GET", f"/api/v1/platforms/{platform_id}/roles")["items"]
    role = next((r for r in roles if r["code"] == PROBE_ROLE), None)
    if not role:
        role = api.call("POST", f"/api/v1/platforms/{platform_id}/roles", {
            "code": PROBE_ROLE, "name": "撤销延迟探针角色", "description": "created by scripts/test/revocation_latency.py",
        })
    granted = api.call("GET", f"/api/v1/roles/{role['id']}/permissions")["items"]
    ids = {p["id"] for p in granted} | {perm["id"]}
    api.call("PUT", f"/api/v1/roles/{role['id']}/permissions", {"permission_ids": sorted(ids)})

    groups = api.call("GET", f"/api/v1/groups?group_type=PLATFORM&platform_id={platform_id}&q={PROBE_GROUP}&limit=10")["items"]
    group = next((g for g in groups if g["code"] == PROBE_GROUP), None)
    if not group:
        group = api.call("POST", "/api/v1/groups", {
            "code": PROBE_GROUP, "name": "撤销延迟探针组",
            "group_type": "PLATFORM", "platform_id": platform_id,
        })

    bindings = api.call("GET", f"/api/v1/group-role-bindings?platform_id={platform_id}")["items"]
    if not any(b["group_id"] == group["id"] and b["role_id"] == role["id"] and b["status"] == "active" for b in bindings):
        api.call("POST", "/api/v1/group-role-bindings", {
            "group_id": group["id"], "platform_id": platform_id, "role_id": role["id"],
            "scope": {"type": "GLOBAL"},
        })
    return group, role, perm


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--base", default="http://localhost:8080")
    ap.add_argument("--admin-token", default="", help="iam-admin bearer token (OIDC mode)")
    ap.add_argument("--token", default="", help="service bearer token for the check endpoint")
    ap.add_argument("--platform", default="teaching")
    ap.add_argument("--timeout", type=float, default=35.0, help="seconds to wait for the deny")
    args = ap.parse_args()

    api = Client(args.base, args.admin_token, args.token)
    platforms = api.call("GET", "/api/v1/platforms")["items"]
    platform = next((p for p in platforms if p["code"] == args.platform), None)
    if not platform:
        raise SystemExit(f"platform {args.platform} not found")

    group, _, _ = ensure_probe(api, platform["id"])

    def check() -> bool:
        out = api.call("POST", "/api/v1/authorization/check", {
            "user_id": BOB, "platform": args.platform,
            "resource": {"type": "probe", "id": ""}, "action": PROBE_PERMISSION,
        }, service=True)
        return bool(out["allowed"])

    # Start from a clean state so the first allow comes from this membership.
    api.try_call("DELETE", f"/api/v1/groups/{group['id']}/members/{BOB}")
    api.call("POST", f"/api/v1/groups/{group['id']}/members", {"user_id": BOB})
    if not check():
        raise SystemExit("probe membership does not authorize revocation.probe.read; check the role binding")

    started = time.perf_counter()
    api.call("DELETE", f"/api/v1/groups/{group['id']}/members/{BOB}")
    flipped_ms = None
    while (time.perf_counter() - started) < args.timeout:
        if not check():
            flipped_ms = (time.perf_counter() - started) * 1000
            break
        time.sleep(0.05)

    if flipped_ms is None:
        print(json.dumps({"revocation_latency_ms": None, "error": "still allowed after timeout"}))
        return 2
    print(json.dumps({
        "platform": args.platform,
        "permission": PROBE_PERMISSION,
        "revocation_latency_ms": round(flipped_ms, 2),
    }, ensure_ascii=False))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
