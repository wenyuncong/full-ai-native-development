#!/usr/bin/env bash
# Git commit-msg hook: block commit unless kernel audit chain is valid.
# Runs after message editing; the same fail-closed gate applies.
set -uo pipefail
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
export KERNEL_GATE_TAG="commit-msg"
exec "$HERE/gate-check.sh"
