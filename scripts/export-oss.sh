#!/usr/bin/env bash
# Build the public tree from HEAD and push it to the open-source repo.
#
#   bash scripts/export-oss.sh                 # build /tmp/iam-oss and verify it
#   bash scripts/export-oss.sh --push          # also commit and push to origin
#
# The public repo is a *view* of this one: only tracked files reach it, the
# private deployment/runbook paths are pruned, and gitleaks must report nothing
# before anything is written to git.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DEST="${DEST:-/tmp/iam-oss}"
PUSH=0
for arg in "$@"; do
  case "$arg" in
    --push) PUSH=1 ;;
    -h|--help) sed -n '2,10p' "$0"; exit 0 ;;
    *) echo "unknown flag: $arg" >&2; exit 2 ;;
  esac
done

command -v gitleaks >/dev/null || { echo "gitleaks is required (brew install gitleaks)"; exit 1; }

SHA="$(git -C "$ROOT" rev-parse --short HEAD)"
DIRTY=""
[ -n "$(git -C "$ROOT" status --porcelain)" ] && DIRTY=" (working tree has uncommitted changes)"

echo "→ exporting $SHA$DIRTY to $DEST"
rm -rf "$DEST"
mkdir -p "$DEST"
# Tracked files only: no .git, no ignored artifacts.
git -C "$ROOT" archive HEAD | tar -x -C "$DEST"

# Private: real hosts, certificates, systemd units, runbooks with internal IPs.
rm -rf "$DEST/deployment/prod" "$DEST/docs/operations"
rm -f "$DEST/AGENTS.md"    # Codex-specific working notes, not project docs
rm -f "$DEST/HANDOFF.md"   # internal handover runbook (assets, hosts, secrets)
rm -rf "$DEST/.github"     # the public repository runs no CI
find "$DEST" -name '.env' -o -name '.env.local' -o -name '.env.*.local' | xargs -r rm -f
find "$DEST" -name '._*' -delete

echo "→ pruning links to private material"
python3 - "$DEST" <<'PYPRUNE'
import re, sys
from pathlib import Path

root = Path(sys.argv[1])
link = re.compile(r"\[([^\]]*)\]\(((?:\.\./)?operations/[^)]*|\.\./HANDOFF\.md|\.\./AGENTS\.md|\.\./deployment/prod/[^)]*)\)")

index = root / "docs/README.md"
for path in root.rglob("*.md"):
    if "node_modules" in path.parts:
        continue
    text = path.read_text()
    if path == index:
        text = "\n".join(l for l in text.splitlines() if not link.search(l)) + "\n"
        text = re.sub(r"## 4\. 运维.*?(?=\n## 5\.)", "## 4. 运维\n\n运维手册只随私有仓发布（部署、证书、密钥位置）。\n\n", text, flags=re.S)
        text = text.replace("`operations/runbook.md`", "私有仓的 runbook")
    else:
        text = link.sub(lambda m: m.group(1) + "（仅私有仓）", text)
    path.write_text(text)
PYPRUNE

echo "→ gitleaks"
# The export is not a git repository, so scan the tree itself.
if gitleaks dir --help >/dev/null 2>&1; then
  gitleaks dir "$DEST" --no-banner --redact
else
  gitleaks detect --no-git --source "$DEST" --no-banner --redact
fi

echo "→ go build"
( cd "$DEST" && go build ./... )

echo "→ go vet"
( cd "$DEST" && go vet ./... )

echo "→ docs links in the export"
python3 scripts/check-docs.py --tree "$DEST"

echo "→ leftovers of the old brand/hosts"
# Build the deprecated brand from bytes so this script never contains it itself.
OLD_BRAND=$(printf '\x42\x45\x54\x41')                 # four ASCII bytes
OLD_HOST=$(printf '\x62\x65\x74\x61\x73\x64\x63')   # six ASCII bytes
PATTERN="${OLD_BRAND} SDC|${OLD_BRAND}-SDC|${OLD_HOST}|westlake\.edu"
if grep -rIl --exclude-dir=.git --exclude=export-oss.sh -E "$PATTERN" "$DEST" | head -1 | grep -q .; then
  echo "ERROR: private identifiers survived the export:" >&2
  grep -rIl --exclude-dir=.git --exclude=export-oss.sh -E "$PATTERN" "$DEST" >&2
  exit 1
fi

if [ "$PUSH" -eq 1 ]; then
  cd "$DEST"
  git init -q -b main
  git add -A
  git -c user.name="${GIT_AUTHOR_NAME:-JieteXue}" \
      -c user.email="${GIT_AUTHOR_EMAIL:-1456535453@qq.com}" \
      commit -q -m "IAM ${SHA}"
  git remote add origin "${OSS_REMOTE:?set OSS_REMOTE=git@github.com:JieteXue/iam-platform.git}"
  git push -f origin main
  echo "→ pushed $(git rev-parse --short HEAD) to $OSS_REMOTE"
else
  echo "→ export ready at $DEST (re-run with --push to publish)"
fi
