#!/usr/bin/env python3
"""Compare two hosts that should serve the same IAM surface.

    python3 scripts/check-edge.py https://iam.example.com https://iam.westlakehive.com

Probes every GET/POST path in api/openapi.yaml (placeholder UUIDs, empty JSON
bodies) plus the static/auth entry points. A path counts as broken when the
candidate host answers differently — in practice an edge that only forwards an
allowlist returns nginx's HTML 404 while the origin returns 401/200.

Exit status: 0 when the two hosts agree, 1 when anything differs.
"""
import collections
import re
import subprocess
import sys
from pathlib import Path

import yaml

ROOT = Path(__file__).resolve().parents[1]
STATIC = [
    "/",
    "/favicon.ico",
    "/favicon.png",
    "/apple-touch-icon.png",
    "/theme-init.js",
    "/auth/realms/main/.well-known/openid-configuration",
    "/auth/realms/main/account/",
]


def probes():
    spec = yaml.safe_load((ROOT / "api/openapi.yaml").read_text())
    for path, ops in spec["paths"].items():
        if path == "/metrics":
            continue
        concrete = re.sub(r"\{[^}]+\}", "00000000-0000-4000-8000-000000000000", path)
        if "get" in ops:
            yield "GET", concrete
        elif "post" in ops:
            yield "POST", concrete
    for item in STATIC:
        yield "GET", item


def status(base, method, path, timeout=6):
    cmd = [
        "curl", "-s", "-o", "/dev/null", "--max-time", str(timeout),
        "-w", "%{http_code}", "-X", method, base.rstrip("/") + path,
    ]
    if method == "POST":
        cmd += ["-H", "Content-Type: application/json", "-d", "{}"]
    try:
        return subprocess.run(cmd, capture_output=True, text=True, timeout=timeout + 3).stdout.strip() or "000"
    except Exception:
        return "000"


def main():
    if len(sys.argv) != 3:
        print(__doc__.strip().splitlines()[2], file=sys.stderr)
        return 2
    origin, candidate = sys.argv[1], sys.argv[2]
    rows = []
    for method, path in probes():
        rows.append((method, path, status(origin, method, path), status(candidate, method, path)))
    broken = [r for r in rows if r[2] != r[3]]
    if not broken:
        print(f"ok: {len(rows)} probes match between {origin} and {candidate}")
        return 0
    groups = collections.Counter()
    for method, path, _, _ in broken:
        key = "/".join(path.split("/")[:4]) if path.startswith("/api/") else path
        groups[key] += 1
    print(f"{len(broken)} of {len(rows)} probes differ ({candidate} vs {origin})\n")
    print(f"{'group':40} probes")
    for key, count in groups.most_common():
        print(f"{key:40} {count:5}")
    print("\ndetails:")
    for method, path, want, got in broken:
        print(f"{method:4} {path:66} origin={want:>3} candidate={got:>3}")
    return 1


if __name__ == "__main__":
    sys.exit(main())
