#!/usr/bin/env bash
#
# Uninstall the AI Development Kernel gateway on Linux.
# Idempotent. Stops + disables + removes the systemd unit, removes install
# dir and config. The data dir is PRESERVED unless -p / PURGE_DATA=1.
#
# Env overrides mirror install.sh:
#   INSTALL_DIR, DATA_DIR, CONFIG_DIR, SERVICE_NAME, RUN_USER, PURGE_DATA=1
#
set -euo pipefail

INSTALL_DIR="${INSTALL_DIR:-/opt/ai-kernel}"
DATA_DIR="${DATA_DIR:-/var/lib/ai-kernel}"
CONFIG_DIR="${CONFIG_DIR:-/etc/ai-kernel}"
SERVICE_NAME="${SERVICE_NAME:-kernel-gateway}"
RUN_USER="${RUN_USER:-ai-kernel}"
PURGE_DATA="${PURGE_DATA:-0}"

if [ "$(id -u)" -ne 0 ]; then
  echo "run as root (sudo)." >&2
  exit 1
fi

UNIT_FILE="/etc/systemd/system/${SERVICE_NAME}.service"

if [ -f "$UNIT_FILE" ]; then
  systemctl stop "$SERVICE_NAME" 2>/dev/null || true
  systemctl disable "$SERVICE_NAME" 2>/dev/null || true
  rm -f "$UNIT_FILE"
  systemctl daemon-reload || true
  echo "unit removed: $UNIT_FILE"
else
  echo "unit not found (already absent)."
fi

# best-effort orphan kill
pkill -f "$INSTALL_DIR/kernel-gateway" 2>/dev/null || true

rm -rf "$INSTALL_DIR"
echo "removed: $INSTALL_DIR"

rm -rf "$CONFIG_DIR"
echo "removed: $CONFIG_DIR"

if [ "$PURGE_DATA" = "1" ]; then
  rm -rf "$DATA_DIR"
  echo "purged data: $DATA_DIR"
else
  echo "data preserved: $DATA_DIR (PURGE_DATA=1 to delete)"
fi

echo "UNINSTALL COMPLETE."
