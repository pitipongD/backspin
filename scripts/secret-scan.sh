#!/usr/bin/env bash
# Secret scan with gitleaks (docs/ADR/ADR-0015-TOOLCHAIN-CI-RUNTIME.md). Findings are always redacted in output.
# Usage: scripts/secret-scan.sh [tree|staged|history]
#   tree     scan the working tree (default)
#   staged   scan only staged changes (used by .githooks/pre-commit)
#   history  scan committed history (skipped when there are no commits yet)
# Exit codes: 0 clean, 1 findings or a safety check failed, 2 scanner not installed.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
GITLEAKS="$ROOT/tools/gitleaks"
CONFIG="$ROOT/.gitleaks.toml"
MODE="${1:-tree}"

if [ ! -x "$GITLEAKS" ]; then
  echo "gitleaks is not installed at tools/gitleaks (see ADR-015, secret scanning); cannot scan" >&2
  exit 2
fi

# The local .env holds secrets and is skipped by the scan only because git ignores it: refuse to continue otherwise.
if [ -f "$ROOT/.env" ] && ! git -C "$ROOT" check-ignore -q .env; then
  echo ".env exists but is not ignored by git; fix .gitignore before scanning or committing" >&2
  exit 1
fi

# Always scan with paths relative to the repository root: the allowlists in .gitleaks.toml are anchored to
# relative paths, and absolute paths would also match parent directories of the checkout.
cd "$ROOT"
common=(--config "$CONFIG" --redact --no-banner)
case "$MODE" in
  tree)    "$GITLEAKS" dir . "${common[@]}" ;;
  staged)  "$GITLEAKS" git --staged "${common[@]}" . ;;
  history)
    if git -C "$ROOT" rev-parse --verify HEAD >/dev/null 2>&1; then
      "$GITLEAKS" git "${common[@]}" .
    else
      echo "no commits yet; history scan skipped"
    fi
    ;;
  *) echo "usage: $0 [tree|staged|history]" >&2; exit 2 ;;
esac
