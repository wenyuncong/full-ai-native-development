#!/usr/bin/env bash
#
# kernel-gate: fail-closed audit gate.
#
# Runs before every commit / push / CI build. It proves the kernel gateway
# audit chain is online and cryptographically valid; if not, it exits non-zero
# with a human-readable reason on stderr. Nothing is skipped silently.
#
# Environment:
#   AI_KERNEL_GATEWAY_URL   gateway base URL (default http://127.0.0.1:8088)
#   AI_KERNEL_BEARER_TOKEN  optional bearer token for protected endpoints
#   AI_KERNEL_GATE_ALLOW_INSECURE=1  escape hatch (NOT recommended; logs a warning)
#
# Exit codes:
#   0  audit chain valid -> proceed
#   1  audit chain invalid / gateway unreachable / unhealthy -> block
#   2  misconfigured (bad usage)
set -uo pipefail

GATEWAY_URL="${AI_KERNEL_GATEWAY_URL:-http://127.0.0.1:8088}"
TAG="${KERNEL_GATE_TAG:-gate}"

die() { echo "kernel-gate[$TAG]: $*" >&2; exit 1; }

if [[ "${AI_KERNEL_GATE_ALLOW_INSECURE:-0}" == "1" ]]; then
  echo "kernel-gate[$TAG]: WARNING AI_KERNEL_GATE_ALLOW_INSECURE=1 set, bypassing audit gate" >&2
  exit 0
fi

# Preferred path: the kernel CLI gives a single canonical verdict.
if command -v kernel >/dev/null 2>&1; then
  if out="$(kernel check-audit "$GATEWAY_URL" 2>&1)"; then
    echo "kernel-gate[$TAG]: $out"
    exit 0
  else
    die "kernel check-audit failed: $out"
  fi
fi

# Fallback: probe the gateway HTTP endpoints directly.
health="$(curl -fsS --max-time 5 "$GATEWAY_URL/healthz" 2>/dev/null)" \
  || die "gateway unreachable at $GATEWAY_URL (no /healthz); start kernel-gateway or set AI_KERNEL_GATEWAY_URL"

if ! command -v curl >/dev/null 2>&1; then
  die "neither 'kernel' CLI nor 'curl' available for audit probe"
fi

auth_header=()
if [[ -n "${AI_KERNEL_BEARER_TOKEN:-}" ]]; then
  auth_header=(-H "Authorization: Bearer ${AI_KERNEL_BEARER_TOKEN}")
fi

chain="$(curl -fsS --max-time 5 "${auth_header[@]}" "$GATEWAY_URL/v1/audit/chain" 2>/dev/null)" \
  || die "cannot read audit chain from $GATEWAY_URL/v1/audit/chain (is the gateway up and authenticated?)"

# Minimal JSON verdict: enabled=true and valid=true.
enabled="$(printf '%s' "$chain" | sed -n 's/.*"enabled"[[:space:]]*:[[:space:]]*\([a-z]*\).*/\1/p')"
valid="$(printf '%s' "$chain" | sed -n 's/.*"valid"[[:space:]]*:[[:space:]]*\([a-z]*\).*/\1/p')"
if [[ "$enabled" != "true" || "$valid" != "true" ]]; then
  die "audit chain NOT valid (enabled=$enabled valid=$valid); fix the chain before committing"
fi

echo "kernel-gate[$TAG]: audit chain valid against $GATEWAY_URL"
exit 0
