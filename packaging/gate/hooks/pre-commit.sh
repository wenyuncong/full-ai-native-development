#!/usr/bin/env bash
# Git pre-commit hook: block commit unless kernel audit chain is valid.
# Installed by install-gate.sh into the target repo.
set -uo pipefail
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
export KERNEL_GATE_TAG="pre-commit"
exec "$HERE/gate-check.sh"
