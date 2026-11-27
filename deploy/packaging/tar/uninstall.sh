#!/usr/bin/env bash
# StockForge tar.gz 卸载脚本
# 用法：sudo ./uninstall.sh [--purge]
# 默认保留 data/ 与 logs/；--purge 删除整个 /opt/apps/stockforge。
set -Eeuo pipefail
IFS=$'\n\t'

APP_DIR="${APP_DIR:-/opt/apps/stockforge}"
APP_USER="${APP_USER:-stockforge}"
APP_GROUP="${APP_GROUP:-stockforge}"
SERVICE_NAME="stockforge-server.service"
PURGE=0

log()  { printf '[stockforge uninstall] %s\n' "$*"; }
warn() { printf '[stockforge uninstall] WARN: %s\n' "$*" >&2; }
die()  { printf '[stockforge uninstall] ERROR: %s\n' "$*" >&2; exit 1; }

usage() {
  cat <<'EOF'
用法：sudo ./uninstall.sh [选项]

选项：
  --purge      同时删除数据与日志（不可恢复）
  --keep-data  保留数据与日志（默认）
  -h, --help   显示帮助
EOF
}

for arg in "$@"; do
  case "$arg" in
    --purge) PURGE=1 ;;
    --keep-data) PURGE=0 ;;
    -h|--help) usage; exit 0 ;;
    *) die "未知参数：$arg（使用 --help 查看用法）" ;;
  esac
done

[ "$(id -u)" -eq 0 ] || die "请使用 root 运行（sudo ./uninstall.sh）"

# ---- 停止并禁用服务 ----
if command -v systemctl >/dev/null 2>&1 && [ -d /run/systemd/system ]; then
  systemctl stop "$SERVICE_NAME" 2>/dev/null || true
  systemctl disable "$SERVICE_NAME" 2>/dev/null || true
  rm -f "/etc/systemd/system/$SERVICE_NAME"
  systemctl daemon-reload 2>/dev/null || true
  log "服务已停止、禁用并移除 systemd 单元"
else
  warn "systemd 未运行；跳过服务停止"
fi

# ---- 删除程序文件，保留数据/日志 ----
rm -rf "$APP_DIR/bin" "$APP_DIR/etc" "$APP_DIR/share" "$APP_DIR/scripts"

if [ "$PURGE" -eq 1 ]; then
  rm -rf "$APP_DIR"
  log "已删除 $APP_DIR（含数据与日志）"
else
  mkdir -p "$APP_DIR/data" "$APP_DIR/logs"
  chown -R "$APP_USER:$APP_GROUP" "$APP_DIR/data" "$APP_DIR/logs" 2>/dev/null || true
  log "程序已卸载；已保留 $APP_DIR/data 与 $APP_DIR/logs"
fi

# 不自动删除用户/组，避免影响同机其他实例；如需删除：
#   userdel "$APP_USER"; groupdel "$APP_GROUP"
log "卸载完成。"
