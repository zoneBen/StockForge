#!/usr/bin/env bash
# StockForge tar.gz 安装脚本
# 用法：sudo ./install.sh [--no-start]
# 要求：Linux + systemd；安装到 /opt/apps/stockforge。
# 本脚本只做安装，不初始化数据库；首次启动前请编辑 etc/config.yaml。
set -Eeuo pipefail
IFS=$'\n\t'

APP_DIR="${APP_DIR:-/opt/apps/stockforge}"
APP_USER="${APP_USER:-stockforge}"
APP_GROUP="${APP_GROUP:-stockforge}"
SERVICE_NAME="stockforge-server.service"
NOLOGIN_SHELL="${NOLOGIN_SHELL:-$(command -v nologin 2>/dev/null || echo /sbin/nologin)}"
SRC_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
SKIP_START=0

log()  { printf '[stockforge install] %s\n' "$*"; }
warn() { printf '[stockforge install] WARN: %s\n' "$*" >&2; }
die()  { printf '[stockforge install] ERROR: %s\n' "$*" >&2; exit 1; }

usage() {
  cat <<'EOF'
用法：sudo ./install.sh [选项]

选项：
  --no-start   安装并启用服务，但不立即启动
  -h, --help   显示帮助

环境变量：
  APP_DIR      安装目录（默认 /opt/apps/stockforge）
EOF
}

for arg in "$@"; do
  case "$arg" in
    --no-start) SKIP_START=1 ;;
    -h|--help) usage; exit 0 ;;
    *) die "未知参数：$arg（使用 --help 查看用法）" ;;
  esac
done

[ "$(id -u)" -eq 0 ] || die "请使用 root 运行（sudo ./install.sh）"
[ "$(uname -s)" = "Linux" ] || die "当前仅支持 Linux"
[ -x "$SRC_DIR/stockforge-server" ] || die "未找到可执行文件 $SRC_DIR/stockforge-server"
[ -f "$SRC_DIR/systemd/stockforge-server.service" ] || \
  [ -f "$SRC_DIR/stockforge-server.service" ] || \
  die "未找到 systemd 单元文件"

# ---- 用户与组 ----
if ! getent group "$APP_GROUP" >/dev/null 2>&1; then
  groupadd --system "$APP_GROUP"
fi
if ! getent passwd "$APP_USER" >/dev/null 2>&1; then
  useradd --system --gid "$APP_GROUP" --home-dir "$APP_DIR" \
    --no-create-home --shell "$NOLOGIN_SHELL" "$APP_USER"
fi

# ---- 目录 ----
install -d -m 0755 "$APP_DIR" "$APP_DIR/bin"
install -d -m 0750 "$APP_DIR/etc" "$APP_DIR/data" "$APP_DIR/data/files" \
  "$APP_DIR/data/pdf-cache" "$APP_DIR/logs" "$APP_DIR/share" \
  "$APP_DIR/share/fonts" "$APP_DIR/share/templates" "$APP_DIR/share/migrations" \
  "$APP_DIR/scripts"

chown -R "$APP_USER:$APP_GROUP" "$APP_DIR/data" "$APP_DIR/logs"
chown root:"$APP_GROUP" "$APP_DIR/etc"

# ---- 升级时先停止旧服务，避免运行中替换二进制/迁移冲突 ----
if command -v systemctl >/dev/null 2>&1 && [ -d /run/systemd/system ]; then
  systemctl stop "$SERVICE_NAME" 2>/dev/null || true
fi

# ---- 二进制 ----
install -m 0755 "$SRC_DIR/stockforge-server" "$APP_DIR/bin/stockforge-server"
log "已安装二进制：$APP_DIR/bin/stockforge-server"

# ---- systemd ----
if [ -f "$SRC_DIR/systemd/stockforge-server.service" ]; then
  UNIT_SRC="$SRC_DIR/systemd/stockforge-server.service"
else
  UNIT_SRC="$SRC_DIR/stockforge-server.service"
fi
install -m 0644 "$UNIT_SRC" "/etc/systemd/system/$SERVICE_NAME"
log "已安装 systemd 单元：/etc/systemd/system/$SERVICE_NAME"

# ---- 配置（升级时保留现有配置）----
if [ -f "$SRC_DIR/etc/config.yaml" ]; then
  if [ -f "$APP_DIR/etc/config.yaml" ]; then
    log "保留现有配置：$APP_DIR/etc/config.yaml（模板位于 $SRC_DIR/etc/config.yaml）"
  else
    install -m 0640 "$SRC_DIR/etc/config.yaml" "$APP_DIR/etc/config.yaml"
    log "已安装配置：$APP_DIR/etc/config.yaml（请修改数据库连接与 JWT 密钥）"
  fi
fi
chown root:"$APP_GROUP" "$APP_DIR/etc/config.yaml" 2>/dev/null || true
chmod 0640 "$APP_DIR/etc/config.yaml" 2>/dev/null || true

# ---- 迁移、模板、字体、运维脚本（尽力而为）----
if [ -d "$SRC_DIR/migrations" ]; then
  cp -a "$SRC_DIR/migrations/." "$APP_DIR/share/migrations/"
fi
if [ -d "$SRC_DIR/share/templates" ]; then
  cp -a "$SRC_DIR/share/templates/." "$APP_DIR/share/templates/"
fi
if [ -d "$SRC_DIR/share/fonts" ]; then
  cp -a "$SRC_DIR/share/fonts/." "$APP_DIR/share/fonts/"
  [ -n "$(find "$APP_DIR/share/fonts" -type f \( -name '*.otf' -o -name '*.ttf' \) -print -quit)" ] || \
    warn "share/fonts 未包含字体文件；中文 PDF 可能缺字，请参考 README 放入 Noto CJK 字体。"
fi
if [ -d "$SRC_DIR/scripts" ]; then
  cp -a "$SRC_DIR/scripts/." "$APP_DIR/scripts/"
  chmod 0755 "$APP_DIR"/scripts/*.sh 2>/dev/null || true
fi

# ---- 环境变量文件 ----
ENV_FILE="$APP_DIR/etc/stockforge.env"
if [ ! -f "$ENV_FILE" ]; then
  cat >"$ENV_FILE" <<'EOF'
# StockForge 敏感环境变量（systemd EnvironmentFile）
# STOCKFORGE_AUTH_JWT_SECRET=
# STOCKFORGE_DATABASE_DSN=
EOF
fi
chown root:"$APP_GROUP" "$ENV_FILE"
chmod 0640 "$ENV_FILE"

# ---- 启用服务 ----
if command -v systemctl >/dev/null 2>&1 && [ -d /run/systemd/system ]; then
  systemctl daemon-reload
  systemctl enable "$SERVICE_NAME"
  if [ "$SKIP_START" -eq 1 ]; then
    log "已启用 $SERVICE_NAME（按 --no-start 未启动）"
  elif systemctl restart "$SERVICE_NAME"; then
    log "服务已启动：$SERVICE_NAME"
  else
    warn "服务启动失败；请检查配置与数据库后执行 systemctl status $SERVICE_NAME"
  fi
else
  warn "systemd 未运行；请手动执行 systemctl daemon-reload && systemctl enable --now $SERVICE_NAME"
fi

log "安装完成。配置：$APP_DIR/etc/config.yaml；数据：$APP_DIR/data；日志：$APP_DIR/logs"
log "卸载：$SRC_DIR/uninstall.sh（保留数据）或 sudo $SRC_DIR/uninstall.sh --purge（删除数据）"
