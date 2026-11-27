#!/usr/bin/env bash
# StockForge 备份：MySQL 全量 mysqldump + 附件归档 + 校验和 + 保留策略
#
# 一次性执行：
#   MYSQL_PWD='***' MYSQL_HOST=127.0.0.1 ./backup.sh
# 常驻执行（Docker Compose backup 服务）：
#   BACKUP_LOOP_SECONDS=86400 ./backup.sh
#
# 环境变量（均有安全默认值，密码只从环境读取，不写命令行）：
#   MYSQL_HOST=mysql MYSQL_PORT=3306 MYSQL_DATABASE=stockforge MYSQL_USER=root
#   MYSQL_PWD（必填，mysqldump 自动读取）
#   BACKUP_DIR=/backups DATA_DIR=/var/lib/stockforge FILES_SUBDIR=files
#   RETENTION_DAYS=30 BACKUP_LOOP_SECONDS=0 BACKUP_INTERVAL_JITTER_SECONDS=0
#   BACKUP_GPG_RECIPIENT（可选，设置后 gpg 加密 .gpg）
#
# 说明：脚本不负责异机/对象存储上传；可在宿主机用 cron/rsync 同步 BACKUP_DIR。
set -Eeuo pipefail
IFS=$'\n\t'
umask 077

MYSQL_HOST="${MYSQL_HOST:-mysql}"
MYSQL_PORT="${MYSQL_PORT:-3306}"
MYSQL_DATABASE="${MYSQL_DATABASE:-stockforge}"
MYSQL_USER="${MYSQL_USER:-root}"
BACKUP_DIR="${BACKUP_DIR:-/backups}"
DATA_DIR="${DATA_DIR:-/var/lib/stockforge}"
FILES_SUBDIR="${FILES_SUBDIR:-files}"
RETENTION_DAYS="${RETENTION_DAYS:-30}"
LOOP_SECONDS="${BACKUP_LOOP_SECONDS:-0}"
JITTER_SECONDS="${BACKUP_INTERVAL_JITTER_SECONDS:-0}"
GPG_RECIPIENT="${BACKUP_GPG_RECIPIENT:-}"

log()  { printf '[stockforge backup] %s %s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$*"; }
warn() { printf '[stockforge backup] WARN: %s\n' "$*" >&2; }
die()  { printf '[stockforge backup] ERROR: %s\n' "$*" >&2; exit 1; }

need_cmd() {
  command -v "$1" >/dev/null 2>&1 || die "缺少命令：$1"
}

validate_env() {
  [ -n "${MYSQL_PWD:-}" ] || die "MYSQL_PWD 未设置（通过环境变量传递数据库密码）"
  case "$RETENTION_DAYS" in
    ''|*[!0-9]*) die "RETENTION_DAYS 必须是正整数，当前：$RETENTION_DAYS" ;;
  esac
  [ "$RETENTION_DAYS" -ge 1 ] || die "RETENTION_DAYS 必须 >= 1"
  case "$LOOP_SECONDS" in
    ''|*[!0-9]*) die "BACKUP_LOOP_SECONDS 必须是整数" ;;
  esac
  case "$JITTER_SECONDS" in
    ''|*[!0-9]*) die "BACKUP_INTERVAL_JITTER_SECONDS 必须是整数" ;;
  esac
  if [ -n "$GPG_RECIPIENT" ]; then
    need_cmd gpg
  fi
}

cleanup_tmp() {
  if [ -n "${TMP_SQL:-}" ]; then rm -f "$TMP_SQL"; fi
  if [ -n "${TMP_FILES:-}" ]; then rm -f "$TMP_FILES"; fi
  if [ -n "${TMP_SUM:-}" ]; then rm -f "$TMP_SUM"; fi
}
trap cleanup_tmp EXIT

encrypt_if_configured() {
  local file="$1"
  if [ -n "$GPG_RECIPIENT" ]; then
    gpg --batch --yes --trust-model always --recipient "$GPG_RECIPIENT" \
      --output "${file}.gpg" --encrypt "$file"
    rm -f "$file"
    printf '%s' "${file}.gpg"
  else
    printf '%s' "$file"
  fi
}

run_backup() {
  need_cmd mysqldump
  need_cmd gzip
  need_cmd tar
  need_cmd sha256sum
  need_cmd find
  validate_env

  mkdir -p "$BACKUP_DIR"
  local ts prefix sql_file files_file checksum_file
  ts="$(date -u +%Y%m%d-%H%M%S)"
  prefix="$BACKUP_DIR/${MYSQL_DATABASE}-${ts}"

  log "开始备份数据库 ${MYSQL_DATABASE}@${MYSQL_HOST}:${MYSQL_PORT}"

  TMP_SQL="${prefix}.sql.gz.tmp"
  # --single-transaction：InnoDB 一致性快照，不锁表
  # MYSQL_PWD 由环境传入，避免密码出现在进程参数中
  mysqldump \
    --host="$MYSQL_HOST" \
    --port="$MYSQL_PORT" \
    --user="$MYSQL_USER" \
    --single-transaction \
    --quick \
    --lock-tables=false \
    --routines \
    --triggers \
    --events \
    --set-gtid-purged=OFF \
    --no-tablespaces \
    --default-character-set=utf8mb4 \
    "$MYSQL_DATABASE" | gzip -9 >"$TMP_SQL"

  gzip -t "$TMP_SQL" || die "SQL 备份 gzip 校验失败"
  sql_file="${prefix}.sql.gz"
  mv "$TMP_SQL" "$sql_file"
  TMP_SQL=""
  sql_file="$(encrypt_if_configured "$sql_file")"
  log "数据库备份完成：$sql_file"

  local artifacts=("$sql_file")

  if [ -d "$DATA_DIR/$FILES_SUBDIR" ]; then
    TMP_FILES="${prefix}-files.tar.gz.tmp"
    tar -C "$DATA_DIR" -czf "$TMP_FILES" "$FILES_SUBDIR"
    tar -tzf "$TMP_FILES" >/dev/null || die "附件归档校验失败"
    files_file="${prefix}-files.tar.gz"
    mv "$TMP_FILES" "$files_file"
    TMP_FILES=""
    files_file="$(encrypt_if_configured "$files_file")"
    log "附件备份完成：$files_file"
    artifacts+=("$files_file")
  else
    warn "附件目录不存在，跳过：$DATA_DIR/$FILES_SUBDIR"
  fi

  # 校验和文件使用相对文件名，便于 restore.sh 在同目录校验
  TMP_SUM="${prefix}.sha256.tmp"
  (
    cd "$BACKUP_DIR"
    for f in "${artifacts[@]}"; do
      sha256sum "${f##*/}"
    done >"$TMP_SUM"
  )
  checksum_file="${prefix}.sha256"
  mv "$TMP_SUM" "$checksum_file"
  TMP_SUM=""
  log "校验和完成：$checksum_file"

  # 保留策略：只清理本脚本命名的备份文件
  find "$BACKUP_DIR" -maxdepth 1 -type f \
    \( -name '*.sql.gz' -o -name '*.sql.gz.gpg' \
       -o -name '*-files.tar.gz' -o -name '*-files.tar.gz.gpg' \
       -o -name '*.sha256' \) \
    -mtime +"$RETENTION_DAYS" -print -delete 2>/dev/null || true
  log "备份成功；保留 ${RETENTION_DAYS} 天"
}

main() {
  if [ "$LOOP_SECONDS" -le 0 ]; then
    run_backup
    return 0
  fi
  trap 'log "收到停止信号，退出备份循环"; exit 0' INT TERM
  while :; do
    # 子 shell 隔离单轮失败，避免 die 终止常驻进程
    if ( run_backup ); then
      log "下一轮备份在 ${LOOP_SECONDS}s（含抖动 ${JITTER_SECONDS}s）后"
    else
      warn "本轮备份失败，将在下一轮重试"
    fi
    local delay="$LOOP_SECONDS"
    if [ "$JITTER_SECONDS" -gt 0 ]; then
      delay=$((LOOP_SECONDS + RANDOM % (JITTER_SECONDS + 1)))
    fi
    sleep "$delay" &
    wait $! || true
  done
}

main "$@"
