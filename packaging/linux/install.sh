#!/usr/bin/env bash
#
# Install the AI Development Kernel gateway on a Linux server from a bundle
# directory that contains the prebuilt binary + this script.
#
# Idempotent. Re-run to upgrade the binary or change port/paths. Creates a
# dedicated system user, a writable data dir, an EnvironmentFile, and a
# systemd unit. No secrets are bundled: with no bridge credentials the three
# Agent bridges stay disabled (built-in default-deny).
#
# All paths/ports are overridable via environment variables:
#   INSTALL_DIR=/opt/ai-kernel        bin + read-only assets
#   DATA_DIR=/var/lib/ai-kernel       audit/state/logs (writable)
#   CONFIG_DIR=/etc/ai-kernel         env file
#   HOST=127.0.0.1                    listen interface (0.0.0.0 to expose)
#   PORT=8088                         listen port
#   SERVICE_NAME=kernel-gateway       systemd unit name
#   RUN_USER=ai-kernel
#   SKIP_START=0                      set 1 to not start/enable the unit
#
set -euo pipefail

INSTALL_DIR="${INSTALL_DIR:-/opt/ai-kernel}"
DATA_DIR="${DATA_DIR:-/var/lib/ai-kernel}"
CONFIG_DIR="${CONFIG_DIR:-/etc/ai-kernel}"
HOST="${HOST:-127.0.0.1}"
PORT="${PORT:-8088}"
SERVICE_NAME="${SERVICE_NAME:-kernel-gateway}"
RUN_USER="${RUN_USER:-ai-kernel}"
SKIP_START="${SKIP_START:-0}"

BUNDLE_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BINARY_SRC="$BUNDLE_DIR/kernel-gateway"
UNIT_TEMPLATE="$BUNDLE_DIR/kernel-gateway.service"

if [ "$(id -u)" -ne 0 ]; then
  echo "run as root (sudo)." >&2
  exit 1
fi
if [ ! -f "$BINARY_SRC" ]; then
  echo "prebuilt binary not found: $BINARY_SRC" >&2
  exit 1
fi
chmod +x "$BINARY_SRC"
if [ ! -f "$UNIT_TEMPLATE" ]; then
  echo "systemd unit template not found: $UNIT_TEMPLATE" >&2
  exit 1
fi

echo "Install dir : $INSTALL_DIR"
echo "Data dir    : $DATA_DIR"
echo "Config dir  : $CONFIG_DIR"
echo "Listen      : $HOST:$PORT"
echo "Service     : $SERVICE_NAME"

# --- dedicated system user (idempotent) -----------------------------------
if ! id -u "$RUN_USER" >/dev/null 2>&1; then
  useradd --system --no-create-home --shell /usr/sbin/nologin "$RUN_USER"
  echo "created system user: $RUN_USER"
fi

# --- directories ----------------------------------------------------------
mkdir -p "$INSTALL_DIR" "$DATA_DIR" "$CONFIG_DIR"
for d in missions taskgraphs task-runs scheduler logs taskpacks method-packs reviews; do
  mkdir -p "$DATA_DIR/$d"
done

# --- install binary -------------------------------------------------------
install -m 0755 "$BINARY_SRC" "$INSTALL_DIR/kernel-gateway"
echo "binary installed: $INSTALL_DIR/kernel-gateway"

# --- EnvironmentFile (resolved absolute paths; no secrets) ---------------
ENV_FILE="$CONFIG_DIR/kernel-gateway.env"
cat > "$ENV_FILE" <<EOF
# Managed by install.sh. Edit + systemctl restart $SERVICE_NAME to apply.
AI_KERNEL_LISTEN_ADDR=$HOST:$PORT
AI_KERNEL_UI=spa
AI_KERNEL_AUDIT_PATH=$DATA_DIR/audit.jsonl
AI_KERNEL_AUDIT_ANCHOR_PATH=$DATA_DIR/audit-anchors.jsonl
AI_KERNEL_MISSION_PATH=$DATA_DIR/missions
AI_KERNEL_TASKGRAPH_PATH=$DATA_DIR/taskgraphs
AI_KERNEL_TASKRUN_PATH=$DATA_DIR/task-runs
AI_KERNEL_SCHEDULER_PATH=$DATA_DIR/scheduler
AI_KERNEL_TASKPACK_PATH=$DATA_DIR/taskpacks
AI_KERNEL_METHOD_PACK_PATH=$DATA_DIR/method-packs
AI_KERNEL_REVIEW_PATH=$DATA_DIR/reviews
AI_KERNEL_USER_STORE_PATH=$DATA_DIR/users.json
# Agent bridges are OFF until you set their credentials here:
#   AI_KERNEL_GERP_BASE_URL / AI_KERNEL_GERP_DELEGATED_BEARER_TOKEN
#   AI_KERNEL_AIOS_BASE_URL  / AI_KERNEL_AIOS_BRIDGE_TOKEN
#   AI_KERNEL_OA_DEMO_BASE_URL
# Default = deny / disabled.
EOF
chmod 0640 "$ENV_FILE"
chown "root:$RUN_USER" "$ENV_FILE"
echo "env file written: $ENV_FILE"

# --- systemd unit (substitute template vars) -------------------------------
UNIT_FILE="/etc/systemd/system/${SERVICE_NAME}.service"
sed -e "s#__INSTALL_DIR__#$INSTALL_DIR#g" \
    -e "s#__DATA_DIR__#$DATA_DIR#g" \
    "$UNIT_TEMPLATE" > "$UNIT_FILE"
# run as the dedicated user
sed -i "s/^User=.*/User=$RUN_USER/; s/^Group=.*/Group=$RUN_USER/" "$UNIT_FILE"
chmod 0644 "$UNIT_FILE"
echo "unit written: $UNIT_FILE"

# --- ownership -------------------------------------------------------------
chown -R "$RUN_USER:$RUN_USER" "$DATA_DIR"
chown -R "root:$RUN_USER" "$INSTALL_DIR"
chmod 0750 "$DATA_DIR"

# --- start / enable -------------------------------------------------------
systemctl daemon-reload
if [ "$SKIP_START" != "1" ]; then
  systemctl enable "$SERVICE_NAME" >/dev/null 2>&1 || true
  systemctl restart "$SERVICE_NAME"
  echo "waiting for healthz ..."
  ok=0
  for i in $(seq 1 30); do
    if curl -fsS "http://127.0.0.1:$PORT/healthz" 2>/dev/null | grep -q '"status":"ok"'; then
      ok=1; break
    fi
    sleep 1
  done
  if [ "$ok" -eq 1 ]; then
    echo "HEALTH OK: http://127.0.0.1:$PORT/healthz"
    echo "Console  : http://127.0.0.1:$PORT/  (SPA)  and  /console/"
  else
    echo "gateway did not become healthy; journalctl -u $SERVICE_NAME -n 80" >&2
    journalctl -u "$SERVICE_NAME" -n 80 --no-pager || true
    exit 1
  fi
fi

echo "INSTALL COMPLETE."
