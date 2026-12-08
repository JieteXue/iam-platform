#!/usr/bin/env python3
"""Keep the tree from sprawling.

Fails when:
  * a non-test Go file exceeds MAX_GO lines, or a .tsx file exceeds MAX_TSX;
  * an undocumented directory appears under internal/;
  * a top-level tracked entry is not in the allowlist.

Run with `make layout` (also part of scripts/check.sh).
"""
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
MAX_GO = 600
MAX_TSX = 600
MODULE_DOC = ROOT / "docs/architecture/modules.md"

TOP_LEVEL = {
    ".dockerignore", ".env.example", ".gitignore",
    "AGENTS.md", "CONTRIBUTING.md", "Dockerfile", "HANDOFF.md", "LICENSE",
    "Makefile", "NOTICE", "README.md", "SECURITY.md", "THIRD_PARTY_NOTICES.md",
    "go.mod", "go.sum",
    "api", "authorization", "cmd", "database", "deployment", "docs",
    "integrations", "internal", "scripts", "web",
}


def tracked() -> list[str]:
    out = subprocess.run(["git", "ls-files"], cwd=ROOT, capture_output=True, text=True, check=True)
    return [line for line in out.stdout.splitlines() if line]


def main() -> int:
    problems: list[str] = []
    files = tracked()

    for name in sorted({f.split("/")[0] for f in files}):
        if name not in TOP_LEVEL:
            problems.append(f"unexpected top-level entry: {name} (add it to scripts/check-layout.py if intended)")

    doc = MODULE_DOC.read_text() if MODULE_DOC.exists() else ""
    internal_dirs = {p.name for p in (ROOT / "internal").iterdir() if p.is_dir()}
    for name in sorted(internal_dirs):
        if f"internal/{name}" not in doc and f"`{name}`" not in doc:
            problems.append(f"internal/{name} is not described in docs/architecture/modules.md")

    for f in files:
        if not (f.endswith(".go") or f.endswith(".tsx")) or f.endswith("_test.go"):
            continue
        path = ROOT / f
        if not path.exists():
            continue
        lines = sum(1 for _ in path.open("rb"))
        limit = MAX_GO if f.endswith(".go") else MAX_TSX
        if lines > limit:
            problems.append(f"{f}: {lines} lines (limit {limit}); split it")

    if problems:
        print("layout problems:", file=sys.stderr)
        for p in problems:
            print(f"  - {p}", file=sys.stderr)
        return 1
    print(f"layout ok ({len(files)} tracked files)")
    return 0


if __name__ == "__main__":
    sys.exit(main())
