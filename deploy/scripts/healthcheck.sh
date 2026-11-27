#!/usr/bin/env bash
# StockForge 部署后健康检查（可接监控/cron）
#
# 用法：
#   ./healthcheck.sh
#   SERVER_URL=https://stockforge.example.com MYSQL_HOST=127.0.0.1 MYSQL_PWD='***' ./healthcheck.sh
#   CHROMIUM_URL=http://127.0.0.1:9222 ./healthcheck.sh
#
# 退出码：0 全部通过；1 至少一项失败；2 脚本用法/依赖错误。
# 说明：/readyz 已由服务端聚合 DB、字体与 Chromium 可达性；直连检查为可选项。
set -Eeuo pipefail
IFS=$'\n\t'

SERVER_URL="${SERVER_URL:-http://127.0.0.1:8080}"
CHROMIUM_URL="${CHROMIUM_URL:-}"
MYSQL_HOST="${MYSQL_HOST:-}"
MYSQL_PORT="${MYSQL_PORT:-3306}"
MYSQL_USER="${MYSQL_USER:-root}"
TIMEOUT_SECONDS="${HEALTHCHECK_TIMEOUT:-5}"

PASS=0
FAIL=0

log()  { printf '[stockforge healthcheck] %s\n' "$*"; }
ok()   { PASS=$((PASS + 1)); log "OK   $*"; }
bad()  { FAIL=$((FAIL + 1)); log "FAIL $*" >&2; }

command -v curl >/dev/null 2>&1 || { printf '缺少 curl\n' >&2; exit 2; }

check_http() {
  local name="$1" url="$2"
  if curl -fsS --max-time "$TIMEOUT_SECONDS" -o /dev/null "$url"; then
    ok "$name ($url)"
  else
    bad "$name ($url)"
  fi
}

check_mysql() {
  if ! command -v mysqladmin >/dev/null 2>&1; then
    log "SKIP MySQL：未安装 mysqladmin"
    return 0
  fi
  if [ -z "${MYSQL_PWD:-}" ]; then
    log "SKIP MySQL：MYSQL_PWD 未设置"
    return 0
  fi
  if mysqladmin --host="$MYSQL_HOST" --port="$MYSQL_PORT" --user="$MYSQL_USER" \
      --connect-timeout="$TIMEOUT_SECONDS" ping --silent; then
    ok "MySQL ($MYSQL_HOST:$MYSQL_PORT)"
  else
    bad "MySQL ($MYSQL_HOST:$MYSQL_PORT)"
  fi
}

check_chromium() {
  if [ -z "$CHROMIUM_URL" ]; then
    log "SKIP Chromium：CHROMIUM_URL 未设置"
    return 0
  fi
  if curl -fsS --max-time "$TIMEOUT_SECONDS" -o /dev/null "${CHROMIUM_URL%/}/json/version"; then
    ok "Chromium ($CHROMIUM_URL)"
  else
    bad "Chromium ($CHROMIUM_URL)"
  fi
}

log "目标：$SERVER_URL"
check_http "process /healthz" "$SERVER_URL/healthz"
check_http "ready /readyz" "$SERVER_URL/readyz"
if [ -n "$MYSQL_HOST" ]; then
  check_mysql
else
  log "SKIP MySQL：MYSQL_HOST 未设置"
fi
check_chromium

log "结果：通过 $PASS 项，失败 $FAIL 项"
[ "$FAIL" -eq 0 ] || exit 1
exit 0
