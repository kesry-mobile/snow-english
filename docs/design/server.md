# 服务端设计（server/）

## 1. 目标

- 单一 Go 二进制、`CGO_ENABLED=0`，可直接运行在 `scratch` 镜像中。
- 仅依赖 SQLite 文件存储；所有状态可随 `/data` 卷迁移。
- 提供 [api.md](../api.md) 定义的 REST API。

## 2. 目录结构

```
server/
├── VERSION
├── go.mod
├── go.sum
├── Dockerfile
├── .dockerignore
├── cmd/server/main.go
├── internal/
│   ├── config/config.go          # 环境变量解析
│   ├── model/model.go            # 领域结构体（Word, GrammarPoint, User, ...）
│   ├── store/
│   │   ├── store.go              # 打开数据库、迁移
│   │   ├── users.go
│   │   ├── content.go
│   │   ├── wordbook.go
│   │   ├── progress.go
│   │   └── checkins.go
│   ├── auth/
│   │   ├── password.go           # bcrypt
│   │   └── jwt.go                # 签发/校验
│   ├── httpapi/
│   │   ├── router.go             # 路由注册
│   │   ├── middleware.go         # 鉴权、CORS、日志、限流、recover
│   │   ├── response.go           # JSON 响应与错误码
│   │   ├── auth_handlers.go
│   │   ├── content_handlers.go
│   │   ├── wordbook_handlers.go
│   │   ├── progress_handlers.go
│   │   ├── checkin_handlers.go
│   │   └── *_test.go
│   └── seed/
│       ├── seed.go               # go:embed + 幂等导入
│       ├── content_version.txt   # 内容版本（如 2026-12-22.1）
│       ├── packs.json
│       ├── words_primary.json
│       ├── words_junior.json
│       ├── words_senior.json
│       ├── words_cet4.json
│       ├── words_phrases.json
│       └── grammar.json
```

## 3. 配置（环境变量）

| 变量 | 默认 | 说明 |
| --- | --- | --- |
| `SNOW_ADDR` | `:8080` | 监听地址 |
| `SNOW_DB_PATH` | `/data/snow.db` | SQLite 路径 |
| `SNOW_JWT_SECRET` | 随机（警告） | JWT 签名密钥；生产必须设置 |
| `SNOW_JWT_TTL` | `720h` | token 有效期 |
| `SNOW_CORS_ORIGINS` | `*` | 逗号分隔的允许来源 |
| `SNOW_SEED` | `true` | 是否启动时导入种子内容 |
| `SNOW_LOGIN_RATE` | `20` | 每 IP 每分钟登录/注册次数上限（0 关闭） |
| `SNOW_ENRICH_RATE` | `600` | 单词释义补全每小时最多的词典查询次数（0 不限制，v0.5.1） |
| `SNOW_LOG_LEVEL` | `info` | `debug`/`info`/`warn`/`error` |

## 4. 启动流程

1. 解析配置；校验 JWT 密钥（缺失则生成随机值并 `warn`）。
2. 打开 SQLite，执行迁移（`CREATE TABLE IF NOT EXISTS ...`）。
3. 若 `SNOW_SEED=true`，幂等导入种子数据（按 `pack_code` / `(level,title)` upsert）。
4. 启动 HTTP 服务；`SIGINT/SIGTERM` 优雅关闭（10s）。

## 5. 中间件

- `recover`：panic → 500 JSON，记录堆栈。
- `requestID`：为每个请求生成/透传 `X-Request-ID`。
- `log`：方法、路径、状态码、耗时、请求 ID；不记录 Authorization 与请求体。
- `cors`：按 `SNOW_CORS_ORIGINS` 返回 `Access-Control-Allow-Origin`，允许 `Authorization, Content-Type`，处理 `OPTIONS`。
- `auth`：解析 Bearer JWT，将 `userID` 写入 `context`；无效返回 401。
- `limitBody`：`http.MaxBytesReader` 1 MB。
- `rateLimit`：登录/注册接口内存令牌桶（按 IP）。

## 6. 存储实现

- 驱动：`modernc.org/sqlite`，DSN 附加 `?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)`。
- 连接池：`SetMaxOpenConns(1)` 写串行化，避免 SQLite 写锁竞争；读也走同一连接（个人规模足够）。
- 每个 Store 方法接收 `context.Context`。
- JSON 字段（definitions/phrases/tags/sections/examples/tips）在 store 层做序列化/反序列化。
- 分页：`cursor` 为 base64url(JSON `{"id":N}`)（内容类）或 `{"updatedAt":"...","id":N}`（同步类）；`limit` 默认 200，最大 500。

## 7. 种子数据

- 词库包：`primary`（小学核心词）、`junior`（初中核心词）、`senior`（高中核心词）、`cet4`（CET-4 核心词）、`phrases`（常用短语）。
- 每包至少 40 条（`cet4` 至少 80 条），字段完整（音标、词性、中文释义、例句、例句翻译）。
- 语法点覆盖 `primary`/`junior`/`senior`/`cet4` 各至少 5 条，共 ≥ 20 条。
- 内容版本：`seed/content_version.txt`，每次内容变更时更新（格式 `YYYY-MM-DD.N`）。
- 导入逻辑：upsert 时以 `version` 标记；`content_meta` 更新 `content_version`；`grammar_version` 与各词库包的 `version` 只在内容版本变化时（记录于 `content_meta.seed_content_version`）重置为内容版本，其余时间由后台编辑与种子改写递增（v0.5.1）。

## 8. 构建与镜像

```dockerfile
# 多阶段构建（示意）
FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
ARG COMMIT=unknown
ARG BUILD_TIME=unknown
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION} -X main.commit=${COMMIT} -X main.buildTime=${BUILD_TIME}" -o /out/snow-server ./cmd/server

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /out/snow-server /snow-server
VOLUME /data
EXPOSE 8080
USER 65532:65532
ENTRYPOINT ["/snow-server"]
```

- `CGO_ENABLED=0` + `modernc.org/sqlite` 保证纯静态。
- 多架构：CI 使用 buildx 构建 `linux/amd64,linux/arm64`。
- 镜像默认监听 `:8080`，数据库 `/data/snow.db`。

## 9. 测试

- `auth`：密码哈希/校验、JWT 签发/过期/篡改。
- `httpapi`：使用 `httptest.NewServer` + 临时目录 SQLite，覆盖注册/登录/内容/同步幂等/打卡/统计。
- `store`：分页、`since` 增量、upsert 幂等。
- 目标：核心处理器覆盖率 ≥ 70%。

## 10. 安全清单

- 密码 bcrypt cost 10。
- 用户名/密码输入校验与长度限制。
- JWT 校验签名算法（仅 HS256）、过期时间、`sub`。
- SQL 全部参数化。
- 错误信息不泄露内部细节（5xx 统一 `INTERNAL`）。
- 不在日志中打印密码、token、Authorization。
