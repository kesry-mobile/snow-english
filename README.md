# 雪英语 Snow English

[![Server CI](https://github.com/kesry-mobile/snow-english/actions/workflows/server.yml/badge.svg)](https://github.com/kesry-mobile/snow-english/actions/workflows/server.yml)
[![Android CI](https://github.com/kesry-mobile/snow-english/actions/workflows/android.yml/badge.svg)](https://github.com/kesry-mobile/snow-english/actions/workflows/android.yml)
[![Extension CI](https://github.com/kesry-mobile/snow-english/actions/workflows/extension.yml/badge.svg)](https://github.com/kesry-mobile/snow-english/actions/workflows/extension.yml)

一套自托管的英语学习系统：**浏览器里查词 → 服务端沉淀 → 手机上背词**。

| 组件 | 目录 | 技术 | 版本 |
| --- | --- | --- | --- |
| Android 学习端 | [`android/`](android/) | Kotlin · Jetpack Compose · Room · Retrofit（无 WebView） | `android/VERSION` |
| 服务端 | [`server/`](server/) | Go · 纯静态二进制 · SQLite | `server/VERSION` |
| 浏览器扩展 | [`extension/`](extension/) | Chrome Manifest V3 · TypeScript · esbuild | `extension/manifest.json` |
| 文档 | [`docs/`](docs/) | Markdown · Mermaid | — |

## 功能概览

- **知识导入**：管理后台可上传 PDF / Word(.docx) / TXT / Markdown 或粘贴文本，自动分析短句、长句、长难句与单词，标记级别（小学/初中/高中/大学/CET-4/专业领域）与领域，发布后 Android 用户可下载对应单词并查看分类句子。
- **扩展**：划词翻译、右键翻译、整页翻译（双语对照 / 仅译文）；翻译结果自动保存到服务端，未配置服务端/离线时本地暂存并在之后自动同步。翻译源免费（百度词典 / 必应 / MyMemory / Chrome 内置），多源自动回退；单词优先展示多语境释义。
- **服务端**：账号（JWT）、词库与语法内容分发（小学 / 初中 / 高中 / CET-4 核心词 / 常用短语）、单词本、学习进度、每日打卡、统计；Docker 镜像推送 GHCR（可选 Docker Hub）。
- **Android**：词库下载与离线学习、SRS 间隔重复、复习队列、做题（选择 / 默写 / 填写 / 听力）、语法学习、单词本、打卡与统计、自动同步；TTS 支持系统音色/语速/音调调节，并可切换微软 Edge 神经音色（46 个英文音色，男女声/多地区口音）、有道/百度免费在线 TTS（失败自动回退系统）。
- **管理后台**：服务端自带 `/admin/` Web 管理后台（多用户、角色/状态、注册开关、内容与提交管理），普通用户数据严格隔离。
- **首次启动**：服务端首次启动自动创建 `admin` 管理员并生成随机密码，用户名/密码输出到控制台（`journalctl -u snow-english`）。
- **单词释义补全**：自动收集的单词若不在内置词库，服务端后台调用词典接口补全中文释义与音标并缓存。
- **自动保存与优先学习**：扩展翻译的单词/句子/整页段落自动保存（未配置服务端时本地暂存，配置后同步）；服务端统计单词/句子重复次数，Android 优先推送重复词与高频句子；支持"已记住"（30 天内不再推送）。
- **更新**：扩展与 Android 均可在设置/弹窗中"检查更新"并引导下载新版本；扩展更新不会清除 `chrome.storage.local` 中的设置、登录态与待同步单词；Android 配置固定签名后覆盖安装可保留本地数据（见 [docs/ci-cd.md](docs/ci-cd.md)）。

## 文档

从 [docs/README.md](docs/README.md) 开始：需求文档、需求流程图、架构、API、数据模型、版本管理、CI/CD 与各端设计。

## 快速开始

### 服务端

```bash
# 使用镜像（推荐）
# 数据目录需要可被容器内的非 root 用户（uid 65532）写入：先创建并授权，或改用命名卷 -v snow-data:/data
install -d -o 65532 -g 65532 /srv/snow-english/data
docker run -d --name snow-server -p 8080:8080 \
  -e SNOW_JWT_SECRET='change-me-to-a-long-random-string' \
  -v /srv/snow-english/data:/data \
  ghcr.io/kesry-mobile/snow-english-server:latest

# 或本地构建（需要 Go 1.24+）
cd server && CGO_ENABLED=0 go build -o snow-server ./cmd/server && ./snow-server
```

- 健康检查：`GET http://localhost:8080/healthz`
- 默认监听 `:8080`，数据库 `/data/snow.db`；首次启动自动导入种子内容。
- 无法运行 Docker 的 LXC / 裸机环境：使用 [deploy/README.md](deploy/README.md) 的原生 systemd 部署脚本。

### 浏览器扩展

```bash
cd extension
npm install
npm run build     # 产物在 extension/dist
```

Chrome 打开 `chrome://extensions` → 开启"开发者模式" → "加载已解压的扩展程序" → 选择 `extension/dist`。
在扩展设置页填写服务器地址并登录/注册。本地加载的升级步骤见 [extension/README.md](extension/README.md)。

### Android

```bash
cd android
./gradlew assembleDebug
# 产物：android/app/build/outputs/apk/debug/app-debug.apk
```

> 本仓库的编译、测试与发布全部由 GitHub Actions 完成，详见 [docs/ci-cd.md](docs/ci-cd.md)。

## 版本与发布

三个组件独立版本、独立标签：`server-v*`、`android-v*`、`extension-v*`。规则见 [docs/versioning.md](docs/versioning.md)。

## 许可证

[MIT](LICENSE) © 2026 kesry-mobile
