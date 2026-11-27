#!/usr/bin/env bash
# StockForge 恢复：停止服务 -> 校验 -> 恢复 MySQL -> 恢复附件 -> 启动服务
#
# 用法：
#   CONFIRM=yes MYSQL_PWD='***' ./restore.sh /backups/stockforge-20261127-020000.sql.gz
#   CONFIRM=yes MYSQL_PWD='***' FILES_ARCHIVE=/backups/stockforge-20261127-020000-files.tar.gz \
#     ./restore.sh /backups/stockforge-20261127-020000.sql.gz
#
# 危险操作：会覆盖目标库数据。建议先备份当前库，并在临时库演练。
# 恢复后需触发「重建余额对账」并核对关键表行数与金额。
set -Eeuo pipefail
IFS=$'\n\t'
umask 077

MYSQL_HOST="${MYSQL_HOST:-127.0.0.1}"
MYSQL_PORT="${MYSQL_PORT:-3306}"
MYSQL_DATABASE="${MYSQL_DATABASE:-stockforge}"
MYSQL_USER="${MYSQL_USER:-root}"
DATA_DIR="${DATA_DIR:-/opt/apps/stockforge/data}"
SERVICE_NAME="${SERVICE_NAME:-stockforge-server.service}"
STOP_SERVICE="${STOP_SERVICE:-1}"
CONFIRM="${CONFIRM:-}"
BACKUP_FILE="${1:-${BACKUP_FILE:-}}"
FILES_ARCHIVE="${FILES_ARCHIVE:-}"

log()  { printf '[stockforge restore] %s\n' "$*"; }
warn() { printf '[stockforge restore] WARN: %s\n' "$*" >&2; }
die()  { printf '[stockforge restore] ERROR: %s\n' "$*" >&2; exit 1; }

usage() {
  cat <<'EOF'
用法：CONFIRM=yes MYSQL_PWD='***' ./restore.sh <backup.sql.gz[.gpg]>

必填环境变量：
  MYSQL_PWD       数据库密码
  CONFIRM=yes     确认覆盖目标库

可选环境变量：
  MYSQL_HOST=127.0.0.1 MYSQL_PORT=3306 MYSQL_DATABASE=stockforge MYSQL_USER=root
  FILES_ARCHIVE   附件归档路径（*-files.tar.gz[.gpg]）
  DATA_DIR=/opt/apps/stockforge/data
  STOP_SERVICE=1  恢复期间停止 stockforge-server
EOF
}

[ -n "$BACKUP_FILE" ] || { usage; exit 2; }
[ "$CONFIRM" = "yes" ] || die "拒绝执行：请设置 CONFIRM=yes 以确认覆盖数据库 $MYSQL_DATABASE"
[ -f "$BACKUP_FILE" ] || die "备份文件不存在：$BACKUP_FILE"
[ -n "${MYSQL_PWD:-}" ] || die "MYSQL_PWD 未设置"
command -v gunzip >/dev/null 2>&1 || die "缺少 gunzip"
command -v mysql >/dev/null 2>&1 || die "缺少 mysql 客户端"

# ---- 校验和 ----
SUM_FILE=""
case "$BACKUP_FILE" in
  *.sql.gz)     SUM_FILE="${BACKUP_FILE%.sql.gz}.sha256" ;;
  *.sql.gz.gpg) SUM_FILE="${BACKUP_FILE%.sql.gz.gpg}.sha256" ;;
  *) warn "无法识别的备份后缀，跳过校验和检查" ;;
esac
if [ -n "$SUM_FILE" ] && [ -f "$SUM_FILE" ]; then
  log "校验备份完整性：$SUM_FILE"
  ( cd -- "$(dirname -- "$BACKUP_FILE")" && sha256sum -c "$(basename -- "$SUM_FILE")" ) || \
    die "校验和失败，备份文件可能损坏"
elif [ -n "$SUM_FILE" ]; then
  warn "未找到校验和文件，跳过：$SUM_FILE"
fi

# ---- 停止服务 ----
if [ "$STOP_SERVICE" = "1" ]; then
  if [ "$(id -u)" -eq 0 ] && command -v systemctl >/dev/null 2>&1 && [ -d /run/systemd/system ]; then
    systemctl stop "$SERVICE_NAME" 2>/dev/null || true
    log "已停止 $SERVICE_NAME"
  else
    warn "未以 root 运行或 systemd 不可用；请确认客户端已停止写入"
  fi
fi

# ---- 恢复数据库 ----
log "恢复数据库 $MYSQL_DATABASE（$MYSQL_HOST:$MYSQL_PORT）"
case "$BACKUP_FILE" in
  *.gpg)
    command -v gpg >/dev/null 2>&1 || die "备份已加密，但未安装 gpg"
    gpg --decrypt --batch --quiet "$BACKUP_FILE"
    ;;
  *)
    cat -- "$BACKUP_FILE"
    ;;
esac | gunzip -c | mysql \
  --host="$MYSQL_HOST" \
  --port="$MYSQL_PORT" \
  --user="$MYSQL_USER" \
  --database="$MYSQL_DATABASE" \
  --default-character-set=utf8mb4
log "数据库恢复完成"

# ---- 恢复附件 ----
if [ -n "$FILES_ARCHIVE" ]; then
  [ -f "$FILES_ARCHIVE" ] || die "附件归档不存在：$FILES_ARCHIVE"
  command -v tar >/dev/null 2>&1 || die "缺少 tar"
  mkdir -p "$DATA_DIR"
  log "恢复附件到 $DATA_DIR"
  case "$FILES_ARCHIVE" in
    *.gpg)
      command -v gpg >/dev/null 2>&1 || die "附件已加密，但未安装 gpg"
      gpg --decrypt --batch --quiet "$FILES_ARCHIVE" | tar -xzf - -C "$DATA_DIR"
      ;;
    *)
      tar -xzf "$FILES_ARCHIVE" -C "$DATA_DIR"
      ;;
  esac
  log "附件恢复完成"
else
  warn "未指定 FILES_ARCHIVE；跳过附件恢复"
fi

# ---- 启动服务 ----
if [ "$STOP_SERVICE" = "1" ]; then
  if [ "$(id -u)" -eq 0 ] && command -v systemctl >/dev/null 2>&1 && [ -d /run/systemd/system ]; then
    systemctl start "$SERVICE_NAME" || warn "服务启动失败，请检查日志"
    log "已尝试启动 $SERVICE_NAME"
  fi
fi

log "恢复完成。后续：1) 触发重建余额对账；2) 核对关键表行数与金额；3) 记录恢复演练结果。"
