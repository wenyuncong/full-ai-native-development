#!/usr/bin/env bash
#
# Cross-compile the AI Development Kernel gateway for Linux (amd64) with the
# governance console SPA embedded (go:embed, build tag spa_embed).
#
# Idempotent / repeatable. Run from a build machine that has Go + the repo.
# The target Linux box needs nothing but this binary + install.sh.
#
# Environment overrides:
#   GOOS=linux GOARCH=amd64   (defaults below; override for arm64 etc.)
#
set -euo pipefail

# packaging/linux/build.sh -> repo root is two levels up.
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"

GOOS="${GOOS:-linux}"
GOARCH="${GOARCH:-amd64}"
OUT_DIR="${OUT_DIR:-$SCRIPT_DIR/../build}"
OUT_DIR="$(cd "$(dirname "$OUT_DIR")" && pwd)/$(basename "$OUT_DIR")"
mkdir -p "$OUT_DIR"

if ! command -v go >/dev/null 2>&1; then
  echo "go toolchain not found on PATH" >&2
  exit 1
fi

if [ ! -f "$REPO_ROOT/console-spa/dist/index.html" ]; then
  echo "console-spa/dist/index.html not found; build the frontend first (npm run build in console-spa)." >&2
  exit 1
fi

VERSION="0.0.0"
if [ -f "$REPO_ROOT/contracts/VERSION" ]; then
  VERSION="$(tr -d '[:space:]' < "$REPO_ROOT/contracts/VERSION")"
fi

OUT_BIN="$OUT_DIR/kernel-gateway-${GOOS}-${GOARCH}"
rm -f "$OUT_BIN"

echo "Building $OUT_BIN (version $VERSION) ..."
(
  cd "$REPO_ROOT"
  GOOS="$GOOS" GOARCH="$GOARCH" CGO_ENABLED=0 \
    go build \
      -tags spa_embed \
      -trimpath \
      -ldflags "-s -w -X main.packageVersion=$VERSION" \
      -o "$OUT_BIN" \
      ./cmd/kernel-gateway
)

echo "BUILD OK: $OUT_BIN ($(wc -c < "$OUT_BIN") bytes, version $VERSION)"
