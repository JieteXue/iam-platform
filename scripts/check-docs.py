#!/usr/bin/env python3
"""Documentation guard: one index, no dead links, nothing unlisted.

- every tracked Markdown file (except the index itself) must be linked exactly
  once from docs/README.md;
- every relative link in every Markdown file must resolve.

Run with `make docs-check` (also part of scripts/check.sh).
"""
import re
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
INDEX = ROOT / "docs/README.md"
LINK = re.compile(r"\[[^\]]*\]\(([^)\s]+)\)")


def tracked_md() -> list[Path]:
    out = subprocess.run(["git", "ls-files", "*.md"], cwd=ROOT, capture_output=True, text=True, check=True)
    files = []
    for line in out.stdout.splitlines():
        if not line or "node_modules/" in line or line.startswith("web/auth-portal/test-results/") or line.startswith("integrations/platform-sdk-typescript/node_modules/"):
            continue
        files.append(ROOT / line)
    return files


def links_in(path: Path) -> list[str]:
    text = path.read_text(errors="ignore")
    in_fence = False
    found = []
    for line in text.splitlines():
        if line.strip().startswith("```"):
            in_fence = not in_fence
            continue
        if in_fence:
            continue
        found.extend(LINK.findall(line))
    return found


def relative_target(src: Path, target: str) -> Path | None:
    if target.startswith(("http://", "https://", "mailto:", "#")):
        return None
    target = target.split("#", 1)[0]
    if not target:
        return None
    return (src.parent / target).resolve()


def main() -> int:
    if len(sys.argv) == 3 and sys.argv[1] == "--tree":
        return check_tree(Path(sys.argv[2]).resolve())
    if len(sys.argv) != 1:
        print("usage: check-docs.py [--tree DIR]", file=sys.stderr)
        return 2
    problems: list[str] = []
    files = tracked_md()

    indexed: dict[Path, int] = {}
    for target in links_in(INDEX):
        resolved = relative_target(INDEX, target)
        if resolved is None:
            continue
        indexed[resolved] = indexed.get(resolved, 0) + 1

    for path in files:
        if path == INDEX:
            continue
        count = indexed.get(path, 0)
        if count == 0:
            problems.append(f"not linked from docs/README.md: {path.relative_to(ROOT)}")
        elif count > 1:
            problems.append(f"linked {count} times from docs/README.md: {path.relative_to(ROOT)}")

    for path in files:
        for target in links_in(path):
            resolved = relative_target(path, target)
            if resolved is not None and not resolved.exists():
                problems.append(f"dead link in {path.relative_to(ROOT)}: {target}")

    if problems:
        print("documentation problems:", file=sys.stderr)
        for p in problems:
            print(f"  - {p}", file=sys.stderr)
        return 1
    print(f"docs ok ({len(files) - 1} documents indexed, links resolve)")
    return 0




def check_tree(root: Path) -> int:
    """Validate relative links in an exported tree (no git, no index)."""
    problems: list[str] = []
    for path in root.rglob("*.md"):
        if "node_modules" in path.parts or "test-results" in path.parts:
            continue
        for target in links_in(path):
            resolved = relative_target(path, target)
            if resolved is not None and not resolved.exists():
                problems.append(f"dead link in {path.relative_to(root)}: {target}")
    if problems:
        print("documentation problems:", file=sys.stderr)
        for p in problems:
            print(f"  - {p}", file=sys.stderr)
        return 1
    print("exported docs: links resolve")
    return 0

if __name__ == "__main__":
    sys.exit(main())
