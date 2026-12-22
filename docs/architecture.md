# 系统架构设计

## 1. 总览

```mermaid
flowchart TB
    subgraph 客户端
        EXT["Chrome 扩展 (MV3 + TypeScript)<br/>Content Script / Service Worker / Popup / Options"]
        APP["Android App (Kotlin + Compose)<br/>UI → ViewModel → Repository → Room / Retrofit"]
    end
    subgraph 服务端["Go 服务端（单二进制，CGO_ENABLED=0）"]
        HTTP["net/http 路由 + 中间件<br/>JWT / CORS / 限流 / 日志"]
        SVC["Service 层<br/>auth / content / wordbook / progress / checkin"]
        STORE["Store 层 (database/sql)"]
        SEED["go:embed 种子数据"]
        HTTP --> SVC --> STORE
        SEED --> SVC
    end
    DB[("SQLite (WAL)<br/>/data/snow.db")]
    GHCR["GHCR 镜像<br/>ghcr.io/kesry-mobile/snow-english-server"]

    EXT -- "HTTPS / JSON<br/>Bearer JWT" --> HTTP
    APP -- "HTTPS / JSON<br/>Bearer JWT" --> HTTP
    STORE --> DB
    GHCR -. "docker run" .-> 服务端
```

## 2. 技术选型

| 组件 | 选型 | 理由 |
| --- | --- | --- |
| 服务端语言 | Go 1.24（`CGO_ENABLED=0`） | 静态单二进制、部署简单、标准库 HTTP 足够 |
| 服务端存储 | SQLite（`modernc.org/sqlite` 纯 Go 驱动） | 零外部依赖、单文件备份、适合自托管 |
| 鉴权 | JWT（HS256，`github.com/golang-jwt/jwt/v5`） | 无状态、移动端与扩展通用 |
| 密码 | bcrypt（`golang.org/x/crypto`） | 行业标准 |
| 镜像 | 多阶段构建，`scratch`/distroless，非 root | 体积小、攻击面小 |
| Android | Kotlin 2.0 + Jetpack Compose + Material 3 + Navigation Compose | 原生 UI，无 WebView |
| Android 数据 | Room（本地 SQLite）+ DataStore（配置）+ Retrofit/OkHttp + kotlinx.serialization | 离线优先 |
| Android 后台 | WorkManager | 可靠的后台同步与重试 |
| 扩展 | Manifest V3 + TypeScript + esbuild + vitest | 构建简单、无框架负担、易测试 |
| CI/CD | GitHub Actions（三套独立工作流） | 用户要求全部编译走 CI |

## 3. 目录结构

```
snow-english/
├── .github/workflows/
│   ├── server.yml        # 服务端：测试、构建、镜像、发布
│   ├── android.yml       # Android：测试、构建 APK、发布
│   └── extension.yml     # 扩展：测试、构建 zip、发布
├── android/
│   ├── VERSION           # 版本号（独立）
│   ├── settings.gradle.kts
│   ├── build.gradle.kts
│   ├── gradle.properties
│   ├── gradlew / gradlew.bat / gradle/wrapper/
│   └── app/
│       ├── build.gradle.kts
│       └── src/main/java/com/kesry/snowenglish/...
│       └── src/main/res/...
│       └── src/test/...
├── server/
│   ├── VERSION           # 版本号（独立）
│   ├── go.mod / go.sum
│   ├── Dockerfile
│   ├── .dockerignore
│   ├── cmd/server/main.go
│   └── internal/
│       ├── config/  httpapi/  auth/  store/  seed/  model/  ...
├── extension/
│   ├── manifest.json     # 版本号（独立，source of truth）
│   ├── package.json
│   ├── scripts/build.mjs
│   ├── src/  tests/
└── docs/
```

## 4. 核心设计决策

### 4.1 离线优先（Android）

- 内容（词库、语法）首次登录后全量/增量下载到 Room，之后可离线学习。
- 学习行为（进度、打卡）先写本地，并写入 `pending_*` 队列表；WorkManager 在联网时批量上传，成功后清理队列。
- 同步采用"客户端幂等 + 服务端 upsert"，重复上传不产生副作用。
- 时间统一以 UTC RFC3339 存储与传输；打卡日期按用户本地日期 `YYYY-MM-DD`。

### 4.2 扩展离线队列

- `chrome.storage.local` 中维护 `wordQueue`（待同步）与 `auth`（token、服务器地址）。
- 保存单词时先入队，再尝试立即同步；同步成功才出队。
- 定时同步：`chrome.alarms`（默认 5 分钟）+ 浏览器启动 + 手动触发。
- `clientId` 使用 `crypto.randomUUID()`，服务端 `(user_id, client_id)` 唯一约束保证幂等。

### 4.3 翻译源抽象（扩展）

```ts
interface TranslationProvider {
  id: 'bing' | 'youdao' | 'mymemory' | 'chrome';
  translate(req: { text: string; from: string; to: string; signal?: AbortSignal }): Promise<string>;
}
```

- 后台 Service Worker 依次尝试 `auto` 顺序中的提供方，失败则回退下一个。
- 必应：先取 `https://edge.microsoft.com/translate/auth` 的短期 token，再调用 `https://api-edge.cognitive.microsofttranslator.com/translate`。
- 有道：`https://fanyi.youdao.com/translate`（JSON）。
- MyMemory：`https://api.mymemory.translated.net/get`。
- Chrome 内置：在内容脚本上下文中检测 `globalThis.Translator`，通过消息通道由内容脚本调用；不可用则跳过。
- 所有网络请求在 Service Worker 中发起（具备 host 权限，不受页面 CORS 限制）。

### 4.4 服务端内容版本

- 每个词库包与语法集合有 `version`（内容哈希或日期版本）与 `updatedAt`。
- 客户端通过 `/content/manifest` 比较版本，决定是否增量拉取。
- 种子数据通过 `go:embed` 打包，启动时按 `pack_code` 幂等 upsert；`SNOW_SEED=false` 可关闭。

### 4.5 安全

- 所有 `/api/v1/*`（除注册/登录/健康检查/版本）需要 `Authorization: Bearer <token>`。
- JWT 密钥必须通过环境变量 `SNOW_JWT_SECRET` 提供；未提供时开发模式使用随机密钥并打印警告。
- CORS：`SNOW_CORS_ORIGINS` 逗号分隔，默认 `*`（仅 Bearer 鉴权，不使用 Cookie）。
- 请求体上限 1 MB；登录/注册按 IP 限流（简单内存令牌桶）。
- 日志不输出密码、token、Authorization 头。
- 扩展权限：`storage`、`contextMenus`、`alarms`、`activeTab`、`scripting`；`host_permissions: <all_urls>`（整页翻译必需），不使用 `<all_urls>` 收集浏览数据。

### 4.6 版本独立

- 服务端版本来自 `server/VERSION`，经 `-ldflags -X main.version=...` 注入，`/api/v1/version` 返回。
- Android 版本来自 `android/VERSION`，Gradle 读取后写入 `versionName`，`versionCode` 由版本号计算。
- 扩展版本来自 `extension/manifest.json` 的 `version` 字段，构建时同步到产物；`package.json` 版本保持一致。
- 标签：`server-v*`、`android-v*`、`extension-v*`。详见 [versioning.md](versioning.md)。

## 5. 部署形态

```yaml
# 示例 docker-compose.yml（部署在 LXC 容器或任意 Linux 主机）
services:
  snow-server:
    image: ghcr.io/kesry-mobile/snow-english-server:latest
    container_name: snow-server
    restart: unless-stopped
    ports:
      - "8080:8080"
    environment:
      SNOW_ADDR: ":8080"
      SNOW_DB_PATH: "/data/snow.db"
      SNOW_JWT_SECRET: "change-me-to-a-long-random-string"
      SNOW_CORS_ORIGINS: "*"
      SNOW_SEED: "true"
    volumes:
      - ./data:/data
```

Android 端服务器地址可在"设置 → 服务器地址"随时切换，默认占位 `https://api.snow-english.example`；扩展在"设置 → 服务器地址"配置。

## 6. 错误处理与错误码

- HTTP 状态码语义：400 参数错误、401 未认证、403 无权限、404 不存在、409 冲突、429 限流、500 内部错误。
- 统一响应体：`{"error":{"code":"...","message":"..."}}`。
- 扩展/Android 对 401 统一处理为"需要重新登录"；对 5xx/网络错误做指数退避重试。

## 7. 测试策略

| 组件 | 测试 |
| --- | --- |
| 服务端 | `go test ./...`：auth（JWT/密码）、SRS 无关、handlers（httptest + 临时 SQLite）、幂等同步 |
| Android | `testDebugUnitTest`：SRS 算法、每日目标计算、同步队列序列化 |
| 扩展 | `vitest`：翻译源响应解析与回退、离线队列幂等与批处理 |
| 端到端 | 服务端集成测试；扩展手动加载 `dist/` 验证；Android 安装 APK 验证 |
