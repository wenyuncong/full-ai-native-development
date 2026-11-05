#!/usr/bin/env bash
#
# install-gate.sh: one-shot install of the kernel audit gate into a git repo.
#
# Usage:
#   install-gate.sh [repo-root]        default: current directory
#
# Creates <repo>/.githooks/ with gate-check.sh + pre-commit/pre-push/commit-msg
# and sets git core.hooksPath to that directory. Idempotent.
set -euo pipefail

REPO_ROOT="${1:-.}"
REPO_ROOT="$(cd "$REPO_ROOT" && pwd)"

if [[ ! -d "$REPO_ROOT/.git" ]]; then
  echo "install-gate: not a git repository (no .git): $REPO_ROOT" >&2
  exit 2
fi

SRC_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
HOOKS_DIR="$REPO_ROOT/.githooks"
mkdir -p "$HOOKS_DIR"

cp "$SRC_DIR/gate-check.sh" "$HOOKS_DIR/gate-check.sh"
cp "$SRC_DIR/hooks/pre-commit.sh" "$HOOKS_DIR/pre-commit"
cp "$SRC_DIR/hooks/pre-push.sh"   "$HOOKS_DIR/pre-push"
cp "$SRC_DIR/hooks/commit-msg.sh" "$HOOKS_DIR/commit-msg"
chmod +x "$HOOKS_DIR/gate-check.sh" "$HOOKS_DIR/pre-commit" "$HOOKS_DIR/pre-push" "$HOOKS_DIR/commit-msg"

git -C "$REPO_ROOT" config core.hooksPath .githooks

echo "kernel-gate installed into $REPO_ROOT"
echo "  hooks dir : $HOOKS_DIR"
echo "  core.hooksPath = .githooks"
echo "  gateway    : \${AI_KERNEL_GATEWAY_URL:-http://127.0.0.1:8088}"
echo "Uninstall: git -C $REPO_ROOT config --unset core.hooksPath"
