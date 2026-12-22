# 原生部署（无 Docker 的 LXC / 裸机）

服务端是 `CGO_ENABLED=0` 的静态单二进制，不依赖 Docker，可直接运行在 LXC 容器或任意 Linux 主机上。本文以 systemd 托管为例。

## 1. 下载对应架构的二进制

从 GitHub Release 下载（`amd64` / `arm64` 按主机 `uname -m` 选择）：

```bash
# x86_64 主机
curl -L -o snow-server \
  https://github.com/kesry-mobile/snow-english/releases/download/server-v0.1.0/snow-server-linux-amd64

# arm64 主机
curl -L -o snow-server \
  https://github.com/kesry-mobile/snow-english/releases/download/server-v0.1.0/snow-server-linux-arm64

chmod +x snow-server
```

## 2. 一键安装为 systemd 服务

```bash
sudo ./deploy/install.sh ./snow-server
```

脚本会：

- 创建系统用户 `snow`（无登录 shell）；
- 安装二进制到 `/opt/snow-english/snow-server`；
- 创建数据目录 `/var/lib/snow-english`（属主 `snow`）；
- 首次安装时生成 `/etc/snow-english/env`（含随机 JWT 密钥，权限 600）；
- 安装并启用 `snow-english.service`，启动服务。

## 3. 验证

```bash
curl -s http://127.0.0.1:8080/healthz
curl -s http://127.0.0.1:8080/api/v1/version
systemctl status snow-english
journalctl -u snow-english -f
```

## 4. 配置

编辑 `/etc/snow-english/env` 后 `systemctl restart snow-english`：

| 变量 | 默认 | 说明 |
| --- | --- | --- |
| `SNOW_ADDR` | `:8080` | 监听地址 |
| `SNOW_DB_PATH` | `/data/snow.db` | SQLite 路径（本部署为 `/var/lib/snow-english/snow.db`） |
| `SNOW_JWT_SECRET` | 随机（警告） | JWT 签名密钥，生产必须固定设置 |
| `SNOW_CORS_ORIGINS` | `*` | 允许的来源，逗号分隔 |
| `SNOW_SEED` | `true` | 启动时幂等导入种子内容 |
| `SNOW_LOG_LEVEL` | `info` | 日志级别 |

> 端口提示：`SNOW_ADDR=:18080` 这类写法会让 Go 监听所有地址（IPv4 + IPv6 双栈）。家宽/运营商环境如 8080 被占用或受限，改用 `:18080` 等高位端口即可。
>
> IPv6 提示：容器/主机拥有公网 IPv6 时，可直接用 `http://[IPv6地址]:端口` 访问；需在路由器/防火墙放行对应 TCP 端口。Android 端填写 IPv6 地址时使用方括号形式（v0.1.1+ 支持），扩展端可直接填写。

## 5. 升级

```bash
curl -L -o snow-server https://github.com/kesry-mobile/snow-english/releases/download/server-vX.Y.Z/snow-server-linux-arm64
sudo ./deploy/install.sh ./snow-server   # 保留已有 env 与数据
```

## 6. 客户端接入

- 服务端地址：`http://<主机或容器 IP>:8080`（客户端会自动拼接 `/api/v1`）。
- Android：设置 → 服务器地址。
- 扩展：选项页 → 服务器地址，然后登录/注册。

## 7. 安全建议

- 对外暴露时建议前置 Nginx/Caddy 做 HTTPS 反向代理，并收紧 `SNOW_CORS_ORIGINS`。
- 限制 8080 端口的访问来源（防火墙/安全组）。
- 定期备份 `/var/lib/snow-english/snow.db`（SQLite WAL 模式，备份前可 `systemctl stop` 或使用 `sqlite3 .backup`）。
