#!/usr/bin/env bash
# StockForge 服务端 deb/rpm 卸载前脚本（由 nfpm 调用，以 root 运行）
# 升级时保持服务运行；卸载时停止并禁用服务。数据目录默认保留。
set -Eeuo pipefail
IFS=$'\n\t'

SERVICE_NAME="${SERVICE_NAME:-stockforge-server.service}"

log()  { printf '[stockforge preremove] %s\n' "$*"; }
warn() { printf '[stockforge preremove] WARN: %s\n' "$*" >&2; }

# deb: remove | purge | upgrade；rpm: 0=卸载，1=升级
case "${1:-}" in
  upgrade|1)
    log "检测到升级操作，保留服务运行。"
    exit 0
    ;;
esac

if [ "$(id -u)" -ne 0 ]; then
  warn "非 root 运行，跳过服务停止。"
  exit 0
fi

if command -v systemctl >/dev/null 2>&1 && [ -d /run/systemd/system ]; then
  systemctl stop "$SERVICE_NAME" 2>/dev/null || true
  systemctl disable "$SERVICE_NAME" 2>/dev/null || true
  systemctl daemon-reload 2>/dev/null || true
fi

log "服务已停止并禁用；数据目录 /opt/apps/stockforge/data 与日志未删除。"
exit 0
