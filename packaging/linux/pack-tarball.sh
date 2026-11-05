#!/usr/bin/env bash
#
# Produce the Linux server tarball: prebuilt binary + install.sh + uninstall.sh
# + systemd unit template + README. Idempotent; rebuilds from scratch each run.
#
# Output: packaging/build/ai-kernel-gateway-linux-amd64-<version>.tar.gz
#
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
OUT_DIR="${OUT_DIR:-$REPO_ROOT/packaging/build}"
mkdir -p "$OUT_DIR"

VERSION="0.0.0"
if [ -f "$REPO_ROOT/contracts/VERSION" ]; then
  VERSION="$(tr -d '[:space:]' < "$REPO_ROOT/contracts/VERSION")"
fi

# 1. Cross-compile.
GOOS=linux GOARCH=amd64 OUT_DIR="$OUT_DIR" bash "$SCRIPT_DIR/build.sh"
BIN="$OUT_DIR/kernel-gateway-linux-amd64"
[ -f "$BIN" ] || { echo "binary missing: $BIN" >&2; exit 1; }

# 2. Stage bundle.
STAGE="$OUT_DIR/_bundle"
rm -rf "$STAGE"
mkdir -p "$STAGE"
cp "$BIN" "$STAGE/kernel-gateway"
cp "$SCRIPT_DIR/install.sh" "$STAGE/install.sh"
cp "$SCRIPT_DIR/uninstall.sh" "$STAGE/uninstall.sh"
cp "$SCRIPT_DIR/kernel-gateway.service" "$STAGE/kernel-gateway.service"
cp "$SCRIPT_DIR/README.md" "$STAGE/README.md"
chmod +x "$STAGE/install.sh" "$STAGE/uninstall.sh" "$STAGE/kernel-gateway"

# 3. Tarball.
NAME="ai-kernel-gateway-linux-amd64-$VERSION"
TARBALL="$OUT_DIR/$NAME.tar.gz"
rm -f "$TARBALL"
tar -C "$OUT_DIR" -czf "$TARBALL" "$(basename "$STAGE")"
# rename the top folder inside the tarball for a clean extract.
tar -tzf "$TARBALL" >/dev/null

# checksum
SUM="$TARBALL.sha256"
if command -v sha256sum >/dev/null 2>&1; then
  (cd "$OUT_DIR" && sha256sum "$(basename "$TARBALL")" > "$(basename "$SUM")")
fi

echo "TARBALL: $TARBALL"
[ -f "$SUM" ] && echo "CHECKSUM: $SUM"
ls -l "$TARBALL"
