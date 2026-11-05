#!/usr/bin/env bash
# Git pre-push hook: block push unless kernel audit chain is valid.
set -uo pipefail
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
export KERNEL_GATE_TAG="pre-push"
exec "$HERE/gate-check.sh"
