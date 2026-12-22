#!/usr/bin/env bash
# 将 Snow English 服务端安装为 systemd 服务（适用于无 Docker 的 LXC / 裸机）。
#
# 用法：
#   sudo ./deploy/install.sh /path/to/snow-server
#
# 说明：
#   - 二进制需与目标主机架构匹配（amd64 / arm64），可从 GitHub Release 下载；
#   - 首次安装会生成 /etc/snow-english/env（含随机 JWT 密钥，权限 600）；
#   - 数据目录 /var/lib/snow-english 由系统用户 snow 持有；
#   - 重复执行可升级二进制（已存在的 env 不会被覆盖）。
set -euo pipefail

if [ "$(id -u)" -ne 0 ]; then
  echo "请以 root 运行（sudo）" >&2
  exit 1
fi

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
BIN="${1:-$SCRIPT_DIR/snow-server}"
if [ ! -f "$BIN" ]; then
  echo "找不到二进制文件: $BIN" >&2
  exit 1
fi

APP_DIR=/opt/snow-english
DATA_DIR=/var/lib/snow-english
ENV_DIR=/etc/snow-english
ENV_FILE="$ENV_DIR/env"
UNIT_SRC="$SCRIPT_DIR/snow-english.service"
ENV_SRC="$SCRIPT_DIR/snow-english.env.example"

# 1. 运行用户
if ! id snow >/dev/null 2>&1; then
  if command -v useradd >/dev/null 2>&1; then
    useradd --system --home-dir "$DATA_DIR" --shell /usr/sbin/nologin --no-create-home snow
  else
    adduser --system --home "$DATA_DIR" --shell /usr/sbin/nologin --no-create-home snow
  fi
fi

# 2. 目录与二进制
install -d -m 755 "$APP_DIR" "$ENV_DIR"
install -d -m 750 -o snow -g snow "$DATA_DIR"
install -m 755 -o root -g root "$BIN" "$APP_DIR/snow-server"

# 3. 环境变量（首次生成随机 JWT 密钥）
if [ ! -f "$ENV_FILE" ]; then
  SECRET="$(head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n')"
  sed "s|change-me-to-a-long-random-string|$SECRET|" "$ENV_SRC" > "$ENV_FILE"
  chmod 600 "$ENV_FILE"
  echo "已生成 $ENV_FILE（含随机 JWT 密钥）"
else
  echo "保留已有 $ENV_FILE"
fi

# 4. systemd
install -m 644 -o root -g root "$UNIT_SRC" /etc/systemd/system/snow-english.service
systemctl daemon-reload
systemctl enable snow-english >/dev/null
systemctl restart snow-english
sleep 2

if systemctl is-active --quiet snow-english; then
  echo "snow-english 已启动"
  echo "健康检查: curl -s http://127.0.0.1:8080/healthz"
else
  echo "启动失败，请查看: journalctl -u snow-english -n 50 --no-pager" >&2
  exit 1
fi
