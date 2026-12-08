#!/usr/bin/env python3
"""End-to-end acceptance for the IAM API (works against local dev or 生产).

    # local (dev auth, no tokens)
    python3 scripts/test/acceptance.py --base http://localhost:8080 --no-auth

    # 生产 (admin token from the ops client, optional service token for checks)
    set -a; . /etc/iam/ops-client.env; set +a
    IAM_SERVICE_CLIENT_SECRET=... python3 scripts/test/acceptance.py \
        --base https://iam.example.com

Covers: meta/health, platform lifecycle, roles/permissions, groups/bindings,
authorization checks, invitations, reports (JSON+CSV), notify providers, SCIM,
sessions (skips when not configured), webhooks, audit.

Exit code 0 = all mandatory checks passed (skips are reported separately).
"""
from __future__ import annotations

import argparse
import json
import os
import sys
import time
import urllib.error
import urllib.parse
import urllib.request

RESULTS: list[tuple[str, str, str]] = []  # (status, name, detail)


def record(status: str, name: str, detail: str = "") -> None:
    RESULTS.append((status, name, detail))
    icon = {"PASS": "✓", "FAIL": "✗", "SKIP": "–"}.get(status, "?")
    print(f"{icon} {status:<4} {name}" + (f"  ({detail})" if detail else ""))


class API:
    def __init__(self, base: str, token: str | None, service_token: str | None, no_auth: bool):
        self.base = base.rstrip("/")
        self.token = token
        self.service_token = service_token
        self.no_auth = no_auth

    def call(self, method: str, path: str, body=None, token: str | None = None, raw: bool = False,
             expect: int | None = 200, actor: str | None = None):
        data = json.dumps(body).encode() if body is not None else None
        req = urllib.request.Request(self.base + path, data=data, method=method)
        req.add_header("Content-Type", "application/json")
        tok = token if token is not None else (None if self.no_auth else self.token)
        if tok:
            req.add_header("Authorization", f"Bearer {tok}")
        if actor and self.no_auth:
            req.add_header("X-IAM-Dev-User", actor)
        try:
            with urllib.request.urlopen(req, timeout=20) as res:
                payload = res.read()
                status = res.status
        except urllib.error.HTTPError as err:
            payload = err.read()
            status = err.code
        if expect is not None and status != expect:
            raise AssertionError(f"{method} {path} -> {status}: {payload[:300]!r}")
        if raw:
            return status, payload
        return status, (json.loads(payload) if payload else {})


def fetch_token(token_url: str, client_id: str, client_secret: str) -> str:
    body = urllib.parse.urlencode({
        "grant_type": "client_credentials", "client_id": client_id, "client_secret": client_secret,
    }).encode()
    req = urllib.request.Request(token_url, data=body, method="POST")
    req.add_header("Content-Type", "application/x-www-form-urlencoded")
    with urllib.request.urlopen(req, timeout=15) as res:
        return json.loads(res.read())["access_token"]


class SkipTest(Exception):
    pass


def check(name: str, fn) -> None:
    try:
        detail = fn()
        record("PASS", name, detail or "")
    except SkipTest as err:
        record("SKIP", name, str(err))
    except AssertionError as err:
        record("FAIL", name, str(err)[:300])
    except Exception as err:  # noqa: BLE001 - report any unexpected error
        record("FAIL", name, f"{type(err).__name__}: {err}"[:300])


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--base", default=os.environ.get("IAM_BASE", "http://localhost:8080"))
    ap.add_argument("--token", default=os.environ.get("IAM_TOKEN", ""))
    ap.add_argument("--service-token", default=os.environ.get("IAM_SERVICE_TOKEN", ""))
    ap.add_argument("--no-auth", action="store_true", help="dev mode: send no Authorization header")
    ap.add_argument("--keep-platform", action="store_true", help="leave the scratch platform enabled")
    args = ap.parse_args()

    # Local dev convenience: no credentials against localhost means dev auth.
    if (not args.no_auth and not args.token and not os.environ.get("IAM_OPS_CLIENT_ID")
            and urllib.parse.urlparse(args.base).hostname in {"localhost", "127.0.0.1", "::1"}):
        args.no_auth = True
        print("note: localhost without credentials -> dev auth (no Authorization header)")

    admin_token = args.token
    if not admin_token and not args.no_auth and os.environ.get("IAM_OPS_CLIENT_ID"):
        admin_token = fetch_token(os.environ["IAM_TOKEN_URL"], os.environ["IAM_OPS_CLIENT_ID"], os.environ["IAM_OPS_CLIENT_SECRET"])
    service_token = args.service_token
    if not service_token and os.environ.get("IAM_SERVICE_CLIENT_SECRET"):
        service_token = fetch_token(
            os.environ.get("IAM_TOKEN_URL", ""),
            os.environ.get("IAM_SERVICE_CLIENT_ID", "iam-service"),
            os.environ["IAM_SERVICE_CLIENT_SECRET"],
        )
    api = API(args.base, admin_token, service_token, args.no_auth)
    svc = API(args.base, service_token, service_token, args.no_auth)
    suffix = str(int(time.time()))
    platform_code = f"accept-{suffix}"
    state: dict[str, any] = {"platform": None}

    def meta():
        _, doc = api.call("GET", "/api/v1/meta")
        assert doc.get("api_version") == "v1", doc
        return f"engine={doc.get('authz_engine')}"

    def health():
        _, doc = api.call("GET", "/healthz")
        assert doc.get("status") == "ok", doc

    def pick_users():
        _, doc = api.call("GET", "/api/v1/users?limit=5")
        assert doc["total"] >= 2, doc
        return doc["items"][0]["id"], doc["items"][1]["id"]

    def platform_lifecycle():
        owner, member = pick_users()
        _, p = api.call("POST", "/api/v1/platforms", {"code": platform_code, "name": "Acceptance Platform", "owner_user_ids": [owner]}, expect=201)
        state["platform"] = p["id"]
        state["owner"] = owner
        state["member"] = member

        _, perm = api.call("POST", f"/api/v1/platforms/{p['id']}/permissions", {"code": "accept.read", "name": "Accept Read", "resource_type": "doc", "action": "read"}, expect=201)
        _, role = api.call("POST", f"/api/v1/platforms/{p['id']}/roles", {"code": "accept-reader", "name": "Accept Reader"}, expect=201)
        api.call("PUT", f"/api/v1/roles/{role['id']}/permissions", {"permission_ids": [perm["id"]]})

        _, group = api.call("POST", f"/api/v1/platform-admin/{p['id']}/groups", {"code": "accept-group", "name": "Accept Group"}, expect=201)
        api.call("POST", f"/api/v1/platform-admin/{p['id']}/groups/{group['id']}/members", {"user_id": member})
        api.call("POST", f"/api/v1/platform-admin/{p['id']}/bindings", {"group_id": group["id"], "role_id": role["id"], "scope_type": "GLOBAL"}, expect=201)
        state.update({"perm": perm["id"], "role": role["id"], "group": group["id"]})
        return f"platform={platform_code}"

    def authorization():
        if not (svc.token or args.no_auth):
            raise SkipTest("no service token")
        def decide():
            _, d = svc.call("POST", "/api/v1/authorization/check", {
                "user_id": state["member"], "platform": platform_code,
                "resource": {"type": "", "id": ""}, "action": "accept.read",
            })
            return d["allowed"]
        assert decide() is True, "expected ALLOW after binding"
        api.call("POST", f"/api/v1/permissions/{state['perm']}/disable")
        assert decide() is False, "expected DENY after permission disable"
        api.call("POST", f"/api/v1/permissions/{state['perm']}/enable")
        api.call("POST", f"/api/v1/platform-admin/{state['platform']}/groups/{state['group']}/disable")
        assert decide() is False, "expected DENY after group disable"
        api.call("POST", f"/api/v1/platform-admin/{state['platform']}/groups/{state['group']}/enable")
        assert decide() is True, "expected ALLOW after re-enable"

    def invitations():
        pid = state["platform"]
        _, inv = api.call("POST", f"/api/v1/platform-admin/{pid}/invitations", {"email": f"accept-{suffix}@example.com", "role_ids": [state["role"]]}, expect=201)
        token, iid = inv["token"], inv["invitation"]["id"]
        _, preview = api.call("GET", f"/api/v1/public/invitations/{token}")
        assert preview["status"] == "pending", preview
        _, resent = api.call("POST", f"/api/v1/platform-admin/{pid}/invitations/{iid}/resend")
        assert resent["token"] != token, "resend must rotate the token"
        api.call("DELETE", f"/api/v1/platform-admin/{pid}/invitations/{iid}", expect=204)
        _, after = api.call("GET", f"/api/v1/public/invitations/{resent['token']}")
        assert after["status"] == "revoked", after

    def reports():
        _, doc = api.call("GET", f"/api/v1/reports/access-review?platform_id={state['platform']}")
        assert "items" in doc and "total" in doc, doc
        _, csv = api.call("GET", f"/api/v1/reports/access-review?platform_id={state['platform']}&format=csv", raw=True)
        header = csv.decode("utf-8-sig").splitlines()[0]
        for col in ("platform_code", "role_code", "username", "source_type", "scope_type", "last_login_at"):
            assert col in header, f"missing {col} in CSV header: {header}"
        return f"rows={doc['total']}"

    def notify_providers():
        _, p = api.call("POST", "/api/v1/notify-providers", {
            "name": f"accept-smtp-{suffix}", "type": "smtp",
            "config": {"host": "127.0.0.1", "port": 9, "username": "u", "password": "s3cret",
                       "from": "IAM <no-reply@test.local>", "tls": "none"},
        }, expect=201)
        pid = p.get("id") or p.get("provider", {}).get("id")
        _, listed = api.call("GET", "/api/v1/notify-providers")
        found = [x for x in listed["items"] if x["name"] == f"accept-smtp-{suffix}"]
        assert found, "provider not listed"
        raw = json.dumps(found[0])
        assert '"password":' not in raw and found[0].get("password_set") is True, f"password leaked: {raw}"
        api.call("DELETE", f"/api/v1/notify-providers/{pid}", expect=204)

    def scim():
        _, cfg = api.call("GET", "/api/v1/scim/v2/ServiceProviderConfig")
        assert cfg.get("schemas"), cfg
        _, users = api.call("GET", "/api/v1/scim/v2/Users?count=1")
        assert "Resources" in users and users.get("schemas"), users

    def join_codes():
        pid = state["platform"]
        _, created = api.call("POST", f"/api/v1/platform-admin/{pid}/join-codes", {
            "name": f"accept-join-{suffix}", "default_role_ids": [state["role"]],
            "require_approval": False, "max_uses": 3,
        }, expect=201)
        code = created["join_code"]["code"]
        _, info = api.call("GET", f"/api/v1/public/join-codes/{code}")
        assert info["valid"] and info["remaining_uses"] == 3, info
        actor = f"join-{suffix}"
        _, reg = api.call("POST", f"/api/v1/public/join-codes/{code}/registrations", {
            "email": f"{actor}@dev.local", "display_name": "Join Tester",
        }, expect=201)
        assert reg["next"] == "login", reg
        _, mine = api.call("GET", "/api/v1/me/memberships", actor=actor)
        found = [p for p in mine["platforms"] if p["code"] == platform_code]
        assert found and any(r["role_code"] == "accept-reader" for r in found[0]["roles"]), mine
        return f"code={code}"

    def sessions():
        try:
            api.call("GET", f"/api/v1/users/{state['owner']}/sessions")
        except AssertionError as err:
            if "501" in str(err):
                raise SkipTest("Keycloak admin not configured") from err
            raise

    def webhooks():
        _, w = api.call("POST", "/api/v1/webhooks", {
            "platform_id": state["platform"], "url": "http://127.0.0.1:9/hook",
            "events": ["GROUP_MEMBER_ADDED"], "max_retries": 1,
        }, expect=201)
        wid = w["webhook"]["id"]
        assert w["webhook"]["secret_set"] is True, w
        _, listed = api.call("GET", f"/api/v1/webhooks?platform_id={state['platform']}")
        assert listed["total"] >= 1, listed
        api.call("POST", f"/api/v1/webhooks/{wid}/rotate-secret")
        _, deliveries = api.call("GET", f"/api/v1/webhooks/{wid}/deliveries")
        assert "items" in deliveries, deliveries
        api.call("DELETE", f"/api/v1/webhooks/{wid}", expect=204)

    def audit():
        _, logs = api.call("GET", f"/api/v1/audit-logs?q={platform_code}&limit=5")
        assert logs["total"] > 0, logs

    print(f"IAM acceptance · {args.base} · scratch platform {platform_code}\n")
    check("meta", meta)
    check("healthz", health)
    check("platform lifecycle", platform_lifecycle)
    check("authorization checks", authorization)
    check("invitations", invitations)
    check("join codes", join_codes)
    check("access review report", reports)
    check("notify providers", notify_providers)
    check("SCIM", scim)
    check("sessions", sessions)
    check("webhooks", webhooks)
    check("audit", audit)

    if state.get("platform") and not args.keep_platform:
        try:
            api.call("POST", f"/api/v1/platforms/{state['platform']}/disable")
            record("PASS", "cleanup", "scratch platform disabled")
        except Exception as err:  # noqa: BLE001
            record("FAIL", "cleanup", str(err)[:200])

    failed = [r for r in RESULTS if r[0] == "FAIL"]
    skipped = [r for r in RESULTS if r[0] == "SKIP"]
    print(f"\n{len(RESULTS) - len(failed) - len(skipped)} passed, {len(failed)} failed, {len(skipped)} skipped")
    return 1 if failed else 0


if __name__ == "__main__":
    raise SystemExit(main())
