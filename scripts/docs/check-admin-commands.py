#!/usr/bin/env python3
"""Verify the admin command catalog against api/openapi.yaml.

    python3 scripts/docs/check-admin-commands.py

Fails when a catalog entry points at a method/path that the spec does not
declare (typo, renamed route, removed endpoint).
"""
from __future__ import annotations

import json
import pathlib
import re
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent.parent
SPEC = ROOT / "api" / "openapi.yaml"
CATALOG = ROOT / "internal" / "iamctl" / "catalog.json"

PATH_RE = re.compile(r"^  (/[^:]+):\s*$")
METHOD_RE = re.compile(r"^    (get|post|put|patch|delete):\s*$")
PARAM_RE = re.compile(r"\{[^}]+\}")


def spec_routes() -> set[tuple[str, str]]:
    routes: set[tuple[str, str]] = set()
    path = None
    for line in SPEC.read_text().splitlines():
        if m := PATH_RE.match(line):
            path = PARAM_RE.sub("{}", m.group(1))
            continue
        if path and (m := METHOD_RE.match(line)):
            routes.add((m.group(1).upper(), path))
    return routes


def main() -> int:
    routes = spec_routes()
    catalog = json.loads(CATALOG.read_text())
    missing = []
    for cmd in catalog["commands"]:
        method = cmd["method"].upper()
        path = PARAM_RE.sub("{}", cmd["path"])
        if (method, path) not in routes:
            missing.append(f"{cmd['id']}: {method} {cmd['path']}")
    if missing:
        print("catalog entries missing from api/openapi.yaml:", file=sys.stderr)
        for m in missing:
            print("  " + m, file=sys.stderr)
        return 1
    print(f"admin command catalog ok ({len(catalog['commands'])} entries)")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
