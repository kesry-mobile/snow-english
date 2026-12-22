# CI/CD 说明

所有编译、测试、打包、镜像发布都在 GitHub Actions 完成；本机不要求安装 Go/JDK/Android SDK/Docker。

## 1. 工作流

| 工作流 | 文件 | 触发 | 主要步骤 |
| --- | --- | --- | --- |
| 服务端 | `.github/workflows/server.yml` | `server/**` 或本工作流变更；`server-v*` 标签；PR；手动 | go vet → go test → 静态构建 → 构建镜像 →（标签）推送镜像 + Release |
| Android | `.github/workflows/android.yml` | `android/**` 或本工作流变更；`android-v*` 标签；PR；手动 | 校验版本 → 单元测试 → assembleDebug → 上传 APK →（标签）Release |
| 扩展 | `.github/workflows/extension.yml` | `extension/**` 或本工作流变更；`extension-v*` 标签；PR；手动 | 校验版本 → npm test → npm run build → 打包 zip →（标签）Release |

路径过滤只对分支推送生效；标签推送总会触发对应工作流，再由"版本校验"步骤保证标签与版本文件一致。

## 2. 权限与并发

```yaml
permissions:
  contents: write      # 创建 Release
  packages: write      # 推送 GHCR
concurrency:
  group: server-${{ github.ref }}
  cancel-in-progress: true
```

## 3. 服务端镜像

- 构建：`docker/build-push-action`，平台 `linux/amd64,linux/arm64`，多阶段 `Dockerfile`。
- 标签：
  - `server-vX.Y.Z` → `vX.Y.Z`、`latest`、`sha-<short>`
  - `main` 分支 → `edge`、`sha-<short>`
- 仓库：`ghcr.io/kesry-mobile/snow-english-server`
- Docker Hub（可选）：`docker.io/<DOCKERHUB_USERNAME>/snow-english-server`。配置以下 Secrets 后自动启用：
  - `DOCKERHUB_USERNAME`
  - `DOCKERHUB_TOKEN`
  - 未配置时跳过 Docker Hub 步骤，不影响 GHCR 发布。
- GHCR 使用内置 `GITHUB_TOKEN`，无需额外 Secret。
- GHCR 镜像默认对公开仓库可匿名拉取；若 Packages 设置为私有，请在仓库的 Packages 页面将 `snow-english-server` 可见性改为 Public，或部署时先 `docker login ghcr.io`。
- 验证镜像：`docker pull ghcr.io/kesry-mobile/snow-english-server:latest`；`main` 分支推送产出 `:edge` 与 `:sha-<short>`，标签 `server-vX.Y.Z` 产出 `:vX.Y.Z`、`:latest`、`:sha-<short>`。

## 4. 所需 Secrets / Variables

| 名称 | 类型 | 必需 | 用途 |
| --- | --- | --- | --- |
| `GITHUB_TOKEN` | 内置 | 是 | GHCR 登录、创建 Release |
| `DOCKERHUB_USERNAME` | Secret | 否 | Docker Hub 用户名 |
| `DOCKERHUB_TOKEN` | Secret | 否 | Docker Hub Access Token（Read & Write） |
| `ANDROID_API_BASE_URL` | Variable | 否 | Android 默认服务端地址（缺省使用占位域名） |

> 本地记录放在 `.security/`（已被 `.gitignore` 忽略），禁止提交。文档中只出现占位值。

## 5. 构建环境

| 组件 | 运行器 | 工具 |
| --- | --- | --- |
| 服务端 | ubuntu-latest | `actions/setup-go`（Go 1.24）、`docker/setup-buildx-action` |
| Android | ubuntu-latest | `actions/setup-java`（Temurin 17）、`android-actions/setup-android`、Gradle Wrapper |
| 扩展 | ubuntu-latest | `actions/setup-node`（Node 22）、npm cache |

## 6. 缓存

- 服务端：`actions/setup-go` 自带模块缓存（go.sum 哈希）。
- Android：`gradle/actions/setup-gradle` 缓存。
- 扩展：`actions/setup-node` 的 npm 缓存。

## 7. 制品

- 每次运行上传 Artifact（保留 14 天）：
  - `server-binary`：`snow-server-linux-amd64`、`snow-server-linux-arm64`
  - `android-apk`：`snow-english-android-<version>-debug.apk`
  - `extension-zip`：`snow-english-extension-<version>.zip`
- 标签运行额外创建 GitHub Release 并附加对应制品。

## 8. 常见失败排查

| 现象 | 原因 | 处理 |
| --- | --- | --- |
| 标签校验失败 | 标签版本与版本文件不一致 | 修改版本文件后重新打标签 |
| GHCR push 403 | 工作流缺少 `packages: write` 或仓库包权限 | 检查权限配置与仓库 Settings → Actions |
| Android 依赖下载失败 | 网络波动 | 重跑工作流 |
| 扩展 npm ci 失败 | lock 文件与 package.json 不一致 | 本地 `npm install` 更新 lock 后提交 |
| Docker Hub 步骤被跳过 | 未配置 Secrets | 属预期行为 |

## 9. 部署（手动）

```bash
docker pull ghcr.io/kesry-mobile/snow-english-server:latest
docker run -d --name snow-server -p 8080:8080 \
  -e SNOW_JWT_SECRET='<随机长字符串>' \
  -e SNOW_CORS_ORIGINS='*' \
  -v /srv/snow-english/data:/data \
  ghcr.io/kesry-mobile/snow-english-server:latest
curl -s http://localhost:8080/healthz
```

后续可部署到用户提供的 LXC 容器，Android 端在设置中切换服务器地址即可。

### 9.1 无 Docker 的原生部署

容器环境不支持 Docker 时，可直接运行静态二进制并由 systemd 托管，见 [deploy/README.md](../deploy/README.md)（含 `deploy/install.sh`、`deploy/snow-english.service`、`deploy/snow-english.env.example`）。
