#!/usr/bin/env python3
"""Convert Keycloak users into an IAM `POST /api/v1/users/import` payload.

    kcadm get users -r main --fields id,username,email,firstName,lastName,emailVerified > kc-users.json
    python3 scripts/import/keycloak-users-to-json.py kc-users.json \
        --issuer https://iam.example.com/auth/realms/main > users.json
    curl -s -X POST localhost:8080/api/v1/users/import \
        -H 'Content-Type: application/json' -d @users.json

Pre-binding `issuer` + `subject` (= Keycloak user id) means the person's first
login maps to the existing IAM user instead of creating a new one.
"""
from __future__ import annotations

import argparse
import json
import sys


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("file", help="JSON array from kcadm get users")
    ap.add_argument("--issuer", required=True, help="token issuer, e.g. https://host/auth/realms/main")
    ap.add_argument("--include-disabled", action="store_true")
    args = ap.parse_args()

    with open(args.file, encoding="utf-8") as fh:
        raw = json.load(fh)
    users = raw if isinstance(raw, list) else raw.get("users", [])

    out = []
    for u in users:
        username = (u.get("username") or "").strip()
        if not username:
            continue
        if u.get("enabled") is False and not args.include_disabled:
            continue
        display = " ".join(p for p in [u.get("firstName"), u.get("lastName")] if p).strip() or username
        item = {
            "username": username,
            "display_name": display,
            "email": (u.get("email") or "").strip(),
            "email_verified": bool(u.get("emailVerified")),
            "issuer": args.issuer,
            "subject": u.get("id", ""),
        }
        if not item["subject"]:
            sys.stderr.write(f"skip {username}: no id\n")
            continue
        out.append(item)

    json.dump({"users": out}, sys.stdout, ensure_ascii=False, indent=2)
    sys.stderr.write(f"{len(out)} users\n")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
