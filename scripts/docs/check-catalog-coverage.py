#!/usr/bin/env python3
"""Verify every OpenAPI route has an iamctl command or is explicitly excluded.

    python3 scripts/docs/check-catalog-coverage.py

The reverse of check-admin-commands.py: that one proves catalog ⊆ spec, this
one proves spec ⊆ catalog ∪ exclude-list, so no CLI-invocable route is silently
missing from the command catalog.
"""
from __future__ import annotations

import json
import pathlib
import re
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent.parent
SPEC = ROOT / "api" / "openapi.yaml"
CATALOG = ROOT / "internal" / "iamctl" / "catalog.json"
EXCLUDE = ROOT / "internal" / "iamctl" / "catalog-exclude.txt"

PATH_RE = re.compile(r"^  (/[^:]+):\s*$")
METHOD_RE = re.compile(r"^    (get|post|put|patch|delete):\s*$")
PARAM_RE = re.compile(r"\{[^}]+\}")


def norm(path: str) -> str:
    return PARAM_RE.sub("{}", path)


def spec_routes() -> list[tuple[str, str]]:
    out: list[tuple[str, str]] = []
    path = None
    for line in SPEC.read_text().splitlines():
        if m := PATH_RE.match(line):
            path = m.group(1)
            continue
        if path and (m := METHOD_RE.match(line)):
            out.append((m.group(1).upper(), path))
    return out


def exclusions() -> list[str]:
    out: list[str] = []
    if EXCLUDE.exists():
        for line in EXCLUDE.read_text().splitlines():
            line = line.strip()
            if line and not line.startswith("#"):
                out.append(line)
    return out


def covered(pattern: str, path: str) -> bool:
    return path == pattern or path.startswith(pattern)


def main() -> int:
    cat = json.loads(CATALOG.read_text())
    catalog = {(c["method"].upper(), norm(c["path"])) for c in cat["commands"]}
    exc = exclusions()

    missing = []
    for method, path in spec_routes():
        if (method, norm(path)) in catalog:
            continue
        if any(covered(e, path) for e in exc):
            continue
        missing.append(f"{method} {path}")

    if missing:
        print("routes without an iamctl command (add one or list them in catalog-exclude.txt):", file=sys.stderr)
        for m in missing:
            print("  " + m, file=sys.stderr)
        return 1
    print(f"catalog covers all {len(catalog)} documented routes (exclusions: {len(exc)})")
    return 0


if __name__ == "__main__":
    sys.exit(main())
