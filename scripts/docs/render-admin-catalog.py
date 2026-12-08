#!/usr/bin/env python3
"""Copy the canonical catalog to docs/ for browsing.

    python3 scripts/docs/render-admin-catalog.py            # write docs/guides/admin-commands.json
    python3 scripts/docs/render-admin-catalog.py --check    # fail if the copy is stale

Canonical file: internal/iamctl/catalog.json (embedded into the iamctl binary).
"""
from __future__ import annotations

import argparse
import json
import pathlib
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent.parent
SRC = ROOT / "internal" / "iamctl" / "catalog.json"
DST = ROOT / "docs" / "guides" / "admin-commands.json"


def render() -> str:
    data = json.loads(SRC.read_text())
    data["generated_from"] = "internal/iamctl/catalog.json"
    return json.dumps(data, ensure_ascii=False, indent=2) + "\n"


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--check", action="store_true")
    args = ap.parse_args()
    content = render()
    if args.check:
        current = DST.read_text() if DST.exists() else ""
        if current != content:
            print("docs/guides/admin-commands.json is stale; run `make admin-commands`", file=sys.stderr)
            return 1
        return 0
    DST.write_text(content)
    print(f"wrote {DST.relative_to(ROOT)}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
