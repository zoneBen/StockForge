#!/usr/bin/env bash
# StockForge 服务端 deb/rpm 安装后脚本（由 nfpm 调用，以 root 运行）
# 职责：创建运行用户与目录、修正权限、启用 systemd、检查 Chromium。
set -Eeuo pipefail
IFS=$'\n\t'

APP_DIR="${APP_DIR:-/opt/apps/stockforge}"
APP_USER="${APP_USER:-stockforge}"
APP_GROUP="${APP_GROUP:-stockforge}"
SERVICE_NAME="${SERVICE_NAME:-stockforge-server.service}"
NOLOGIN_SHELL="${NOLOGIN_SHELL:-$(command -v nologin 2>/dev/null || echo /sbin/nologin)}"

log()  { printf '[stockforge postinstall] %s\n' "$*"; }
warn() { printf '[stockforge postinstall] WARN: %s\n' "$*" >&2; }

if [ "$(id -u)" -ne 0 ]; then
  warn "非 root 运行，跳过用户、目录与 systemd 配置。"
  exit 0
fi

# ---- 用户与组 ----
if ! getent group "$APP_GROUP" >/dev/null 2>&1; then
  if command -v groupadd >/dev/null 2>&1; then
    groupadd --system "$APP_GROUP" 2>/dev/null || warn "创建组 $APP_GROUP 失败（可能已存在）"
  fi
fi

if ! getent passwd "$APP_USER" >/dev/null 2>&1; then
  if command -v useradd >/dev/null 2>&1; then
    useradd --system --gid "$APP_GROUP" --home-dir "$APP_DIR" \
      --no-create-home --shell "$NOLOGIN_SHELL" "$APP_USER" 2>/dev/null || \
      warn "创建用户 $APP_USER 失败（可能已存在）"
  fi
fi

# ---- 目录布局（docs/08 §12.1）----
mkdir -p \
  "$APP_DIR/bin" \
  "$APP_DIR/etc" \
  "$APP_DIR/data/files" \
  "$APP_DIR/data/pdf-cache" \
  "$APP_DIR/logs" \
  "$APP_DIR/share/fonts" \
  "$APP_DIR/share/templates" \
  "$APP_DIR/scripts"

chown -R "$APP_USER:$APP_GROUP" "$APP_DIR/data" "$APP_DIR/logs"
chown root:"$APP_GROUP" "$APP_DIR/etc" 2>/dev/null || true
chmod 0750 "$APP_DIR/data" "$APP_DIR/data/files" "$APP_DIR/data/pdf-cache" "$APP_DIR/logs" "$APP_DIR/etc" 2>/dev/null || true

if [ -f "$APP_DIR/etc/config.yaml" ]; then
  chown root:"$APP_GROUP" "$APP_DIR/etc/config.yaml" 2>/dev/null || true
  chmod 0640 "$APP_DIR/etc/config.yaml" 2>/dev/null || true
fi

# 环境变量文件（可选，存放敏感项）
ENV_FILE="$APP_DIR/etc/stockforge.env"
if [ ! -f "$ENV_FILE" ]; then
  cat >"$ENV_FILE" <<'EOF'
# StockForge 敏感环境变量（systemd EnvironmentFile）
# 由安装脚本创建。请填入强随机值并保持 root:stockforge 0640。
# STOCKFORGE_AUTH_JWT_SECRET=
# STOCKFORGE_DATABASE_DSN=
EOF
fi
chown root:"$APP_GROUP" "$ENV_FILE" 2>/dev/null || true
chmod 0640 "$ENV_FILE" 2>/dev/null || true

# ---- systemd ----
if command -v systemctl >/dev/null 2>&1 && [ -d /run/systemd/system ]; then
  systemctl daemon-reload || warn "systemctl daemon-reload 失败"
  systemctl enable "$SERVICE_NAME" || warn "启用 $SERVICE_NAME 失败"
  if systemctl restart "$SERVICE_NAME"; then
    log "服务已启动：$SERVICE_NAME"
  else
    warn "服务启动失败。请检查 $APP_DIR/etc/config.yaml 与 MySQL 连接后执行："
    warn "  systemctl status $SERVICE_NAME"
  fi
else
  warn "systemd 未运行；请在目标主机执行："
  warn "  systemctl daemon-reload && systemctl enable --now $SERVICE_NAME"
fi

# ---- PDF 渲染依赖 ----
if ! command -v chromium >/dev/null 2>&1 && \
   ! command -v chromium-browser >/dev/null 2>&1 && \
   ! command -v google-chrome >/dev/null 2>&1 && \
   ! command -v microsoft-edge >/dev/null 2>&1; then
  warn "未检测到 Chromium/Chrome/Edge。PDF 打印将不可用，请安装 chromium 或 chromium-browser。"
fi

log "安装完成。配置：$APP_DIR/etc/config.yaml；数据：$APP_DIR/data；日志：$APP_DIR/logs"
exit 0
