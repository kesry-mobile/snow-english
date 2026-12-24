# 管理后台（Admin UI）与访问控制设计（v0.3.0）

## 1. 目标

服务端提供一个自带的 Web 管理后台，用于：

1. 查看运行概览（用户、内容、提交、打卡数量）；
2. 管理用户：创建、审核、禁用/启用、设为管理员、重置密码、删除；
3. 控制注册开关：`open`（开放注册）/ `approval`（注册后需管理员审核）/ `closed`（关闭注册）；
4. 管理内容：单词、语法点的查询/新增/编辑/删除（软删除）；
5. 管理用户提交：查看/删除扩展保存的句子/文章、单词本条目；
6. 防止"随便提交"：管理员可关闭注册、审核/禁用账号；被禁用账号的已有 token 立即失效。

管理后台页面由服务端静态资源提供（`go:embed`，无外部 CDN），所有管理 API 都需要 **admin 角色 JWT**。

## 2. 用户角色与状态

`users` 表新增字段：

| 字段 | 类型 | 默认 | 说明 |
| --- | --- | --- | --- |
| `role` | TEXT | `user` | `user` / `admin` |
| `status` | TEXT | `active` | `active` / `pending` / `disabled` |

- 登录：
  - 密码错误 → 401 `INVALID_CREDENTIALS`
  - `status=pending` → 403 `ACCOUNT_PENDING`（"账号待管理员审核"）
  - `status=disabled` → 403 `ACCOUNT_DISABLED`（"账号已被禁用"）
  - 成功响应中的 `user` 增加 `role`、`status` 字段；`GET /me` 同样返回。
- 鉴权中间件：解析 JWT 后按 `user_id` 查询用户；用户不存在/被禁用/待审核时分别返回 401/403，已签发 token 立即失效；`role=admin` 才可访问 `/api/v1/admin/*`，否则 403 `FORBIDDEN`。
- 注册（`POST /api/v1/auth/register`）按 `app_settings.registration_mode` 决定：
  - `open`：创建 `active` 用户，返回 201 `{token, user}`（保持原行为）；
  - `approval`：创建 `pending` 用户，返回 201 `{pending:true, user}`（无 token）；管理员审核后用户才能登录；
  - `closed`：返回 403 `REGISTRATION_CLOSED`（"注册已关闭，请联系管理员"）。
- 管理员引导（v0.4.0）：不存在管理员时，若环境变量 `SNOW_ADMIN_USERNAME` + `SNOW_ADMIN_PASSWORD` 提供则使用；否则自动创建 `admin` + 随机密码并输出到控制台（仅首次）。环境变量方式：
  - 用户不存在 → 创建 `role=admin,status=active`；
  - 已存在 → 确保 `role=admin,status=active`（不重置密码）；
  - 日志只打印用户名，不打印密码。
- 初始注册模式：环境变量 `SNOW_REGISTRATION_MODE`（`open|approval|closed`，默认 `open`），仅当 `app_settings.registration_mode` 不存在时写入。

## 3. 数据模型变更

### users（新增列）

```sql
ALTER TABLE users ADD COLUMN role TEXT NOT NULL DEFAULT 'user';
ALTER TABLE users ADD COLUMN status TEXT NOT NULL DEFAULT 'active';
```

### app_settings

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| key | TEXT PK | 如 `registration_mode` |
| value | TEXT NOT NULL | |
| updated_at | TEXT NOT NULL | |

### 内容表（words / grammar_points）

新增列：

| 字段 | 类型 | 默认 | 说明 |
| --- | --- | --- | --- |
| `source` | TEXT | `seed` | `seed`（种子导入）/ `admin`（后台创建或编辑） |
| `deleted` | INTEGER | 0 | 软删除标记 |

- 种子导入：`source='admin'` 的行不覆盖；`deleted=1` 的种子行不恢复（保持删除状态）；新种子行写入 `source='seed'`。
- 所有面向客户端的查询（`/words`、`/packs/{code}/words`、`/grammar`）过滤 `deleted=0`。
- 后台新增/编辑：写入 `source='admin'`、`deleted=0`、`version=contentVersion`；若同包同 headword（或同 level+title）已存在且被软删除，则恢复并更新。单词的新增 / 编辑 / 删除 / 恢复会更新所在词库包的 `version`，语法点的变更会更新 `grammar_version`，使已下载的客户端重新拉取（v0.5.1）。
- 后台删除：置 `deleted=1`；同时删除该词的 `word_progress` 行（不删除单词本条目）。

## 4. 管理 API（`/api/v1/admin/*`，均需 admin JWT）

统一错误体 `{"error":{"code","message"}}`。分页 `limit` 默认 50、最大 200；`cursor` 为不透明字符串；`nextCursor` 为空表示无更多。

### GET `/overview`

```json
{
  "users": { "total": 3, "active": 2, "pending": 0, "disabled": 1, "admins": 1 },
  "content": { "packs": 5, "words": 312, "grammar": 28 },
  "submissions": { "passages": 2, "sentences": 3, "wordbook": 10 },
  "checkins": { "total": 2, "today": 1 },
  "registrationMode": "closed",
  "serverVersion": "0.3.0",
  "contentVersion": "2026-12-22.1"
}
```

### GET `/users?status=&q=&limit=&cursor=`

- `q` 模糊匹配 username / displayName；`status` 可选。
- 按 `id` 升序；`cursor` = 上一页最后 id。

```json
{
  "items": [
    {
      "id": 1, "username": "demo", "displayName": "Demo", "role": "user", "status": "active",
      "dailyGoal": 20, "createdAt": "2026-12-22T08:00:00Z", "updatedAt": "2026-12-22T08:00:00Z",
      "stats": { "wordbook": 10, "passages": 2, "checkins": 1 }
    }
  ],
  "nextCursor": ""
}
```

### POST `/users`

请求：`{ "username": "alice", "password": "至少8位", "displayName": "Alice", "role": "user", "status": "active", "dailyGoal": 20 }`（后四项可选，默认 `user`/`active`/20）。响应 201：用户对象（同列表项，不含 stats 或 stats 为 0）。用户名冲突 409 `USERNAME_TAKEN`。

### PATCH `/users/{id}`

请求任意字段：`displayName`、`role`、`status`、`dailyGoal`、`password`（重置密码）。
- 不能修改自己的 `role`/`status`；不能把最后一个 active admin 降级或禁用（409 `LAST_ADMIN`）；不能禁用/删除自己（409 `SELF_FORBIDDEN`）。
- 响应 200：更新后的用户对象。

### DELETE `/users/{id}`

- 不能删除自己；不能删除最后一个 admin（409）。
- 事务删除该用户的 wordbook、word_progress、checkins、passages（级联 sentences/sentence_words）、users 行。响应 204。

### GET `/passages?userId=&kind=&limit=&cursor=`

按 `id` 倒序。响应：

```json
{
  "items": [
    {
      "id": 2, "userId": 1, "username": "demo", "kind": "article", "title": "Demo article",
      "sourceUrl": "https://example.com/b", "preview": "If you work hard, you will succeed.",
      "sentenceCount": 2, "wordCount": 7, "grammarCount": 3,
      "createdAt": "2026-12-22T08:00:00Z", "updatedAt": "2026-12-22T08:00:00Z"
    }
  ],
  "nextCursor": ""
}
```

### DELETE `/passages/{id}`

级联删除句子与 sentence_words，响应 204。

### GET `/wordbook?userId=&q=&limit=&cursor=`

按 `id` 倒序。响应项：`{id, userId, username, word, translation, phonetic, context, sourceUrl, source, status, createdAt, updatedAt}`。

### DELETE `/wordbook/{id}`

响应 204。

### 内容管理

- `GET /packs` → `{ "items": [{code,name,description,level,sortOrder,wordCount,version,updatedAt}] }`（不含软删除的词）。
- `GET /words?pack=&q=&limit=&cursor=` → 单词列表（结构同 `/api/v1/words`，额外含 `source`、`deleted=0`），按 `id` 升序。
- `POST /words` → 创建；请求体同 Word 字段（不含 id）：`packCode, headword, phoneticUk, phoneticUs, partOfSpeech, definitions, phrases, tags, difficulty, audioUrl`。响应 201：Word（含 id/source）。
- `PUT /words/{id}` → 更新（同上字段）；响应 200：Word。
- `DELETE /words/{id}` → 软删除 + 清理 word_progress；204。
- `GET /grammar?level=&q=&limit=&cursor=` → 语法点列表（结构同 `/api/v1/grammar` 列表，额外 `source`）。
- `POST /grammar` → 创建 `{level,title,summary,sections,examples,tips}`；201。
- `PUT /grammar/{id}` → 更新；200。
- `DELETE /grammar/{id}` → 软删除；204。

校验：`headword`/`title` 非空；`packCode` 存在；`level` 合法；`definitions`/`sections` 等数组格式正确；`difficulty` 1–5。非法返回 400 `BAD_REQUEST`。

### 知识导入（v0.5.0）

- `POST /imports`：`multipart/form-data`，字段 `title`（必填）、`level`（必填：`primary`/`junior`/`senior`/`college`/`cet4`/`domain`）、`domain`（`level=domain` 时必填）、`description`、`file`（.pdf/.docx/.txt/.md，≤10 MiB）或 `text`（≤200,000 字符）、`sourceName`。返回 201 导入摘要；解析/分析失败返回 400 与可读原因（如扫描件 PDF、未提取到可用单词）。
- `GET /imports?status=&level=&limit=&cursor=`：按 `id` 倒序，返回导入摘要列表与 `nextCursor`。
- `GET /imports/{id}`：单个导入摘要。
- `GET /imports/{id}/sentences?kind=&limit=&cursor=`：按 `position` 升序返回句子（`kind` 可选 `short`/`long`/`hard`）。
- `GET /imports/{id}/words?q=&limit=&cursor=`：按 `frequency` 倒序返回单词（含释义/音标/词性/首次出现句子）。
- `POST /imports/{id}/publish`、`POST /imports/{id}/unpublish`：发布/下线；切换 `word_packs.visible` 并设置/清空 `publishedAt`，幂等。
- `DELETE /imports/{id}`：删除导入、句子、单词关联、导入词库包与对应 `word_progress`；204。
- 导入创建时即生成隐藏词库包 `knowledge-<id>`（`visible=0`）；草稿对普通用户的 `/knowledge` 与 `/content/manifest` 不可见。
- 校验与字段详见 [knowledge-import.md](knowledge-import.md)。

### 设置

- `GET /settings` → `{ "registrationMode": "open|approval|closed" }`
- `PATCH /settings` → `{ "registrationMode": "..." }` → 返回更新后的设置。

## 5. 管理后台页面（`/admin/`）

- `GET /` → 302 `/admin/`。
- `GET /admin` → 302 `/admin/`。
- `GET /admin/` → 返回内嵌的 `admin_assets/index.html`。
- `GET /admin/assets/admin.css`、`GET /admin/assets/admin.js` → 内嵌静态资源（`go:embed admin_assets`）。
- 页面为单页应用（vanilla JS，无外部依赖），所有 API 通过 `fetch` 调用 `/api/v1/...`，token 存 `localStorage`（键 `snow_admin_token`），401 时回登录页。
- 页面结构：
  1. **登录**：用户名、密码 → `POST /api/v1/auth/login`；返回 `user.role !== 'admin'` 时提示"非管理员账号"并清除 token。
  2. **概览**：调用 `GET /admin/overview`，展示用户/内容/提交/打卡统计、当前注册模式、服务端版本。
  3. **用户**：列表（状态筛选、搜索）、创建用户、批准（pending → active）、禁用/启用、设为管理员/普通用户、重置密码、删除。操作前确认，成功后刷新列表。
  4. **提交内容**：句子/文章列表（可按用户/类型筛选、删除、查看预览）与单词本列表（删除）。
  5. **内容**：单词列表（按词库/搜索）、新增/编辑/删除（表单：词库、单词、音标、词性、释义 JSON、短语 JSON、标签、难度）；语法点列表、新增/编辑/删除（表单：等级、标题、摘要、段落 JSON、例句 JSON、提示 JSON）。JSON 字段给出示例占位符并在前端校验。
  6. **知识导入**：上传/粘贴资料（标题、级别、领域、说明、文件或文本），查看导入列表与句子/单词分析结果，发布/下线/删除。
  7. **设置**：注册模式三选一（open/approval/closed）并保存，说明各模式含义。
- 安全：使用 `textContent` 渲染用户输入（防 XSS）；不把 token 写入 HTML；操作后提示成功/失败。
- 响应式：桌面与手机均可操作；深色/浅色使用系统偏好即可。

## 6. 安全与运维

- 管理后台与 API 同源；所有 `/api/v1/admin/*` 强制 admin JWT。
- 登录接口已有按 IP 限流；管理后台登录复用该接口。
- 生产环境建议通过 Nginx/Caddy 提供 HTTPS 反向代理；纯 HTTP 下管理密码会明文传输。
- 默认注册模式保持 `open` 以兼容旧行为；部署时可设 `SNOW_REGISTRATION_MODE=closed` 或 `approval`，也可在后台页面切换。
- 环境变量新增：`SNOW_ADMIN_USERNAME`、`SNOW_ADMIN_PASSWORD`、`SNOW_REGISTRATION_MODE`。

## 7. 版本

- 随 `server 0.3.0` 发布；扩展/Android 无需改动（新增的 `role`/`status` 字段会被客户端忽略；注册关闭时客户端会显示服务端错误信息）。

## 8. 多用户隔离（必须满足）

- 所有普通用户接口的 `user_id` **只从 JWT 解析**，不接受客户端传入的 `userId`；客户端无法读取或修改其他用户的数据。
- 以下数据按用户隔离：
  - `wordbook`（单词本，含扩展自动收集的词）；
  - `passages` / `sentences` / `sentence_words`（整句、整篇及其分析）；
  - `word_progress`（学习进度）；
  - `checkins`（每日打卡与统计）；
  - `GET /api/v1/examples` 只返回当前用户自己保存的句子，不跨用户；
  - 扩展/Android 各自使用登录账号的 token，切换账号即切换数据。
- 种子内容（词库、语法点）是全局共享的只读内容；后台对内容的编辑对所有用户生效。
- 管理员接口（`/api/v1/admin/*`）可查看所有用户的数据并支持按 `userId` 筛选，但仅 `role=admin` 可访问；普通用户访问返回 403。
- 管理后台页面：
  - 用户列表展示每个用户的统计（单词本数、提交数、打卡数）；
  - 提交内容/单词本页面可按用户筛选、查看该用户的提交并删除；
  - 管理员可创建用户、审核 pending、禁用/启用、重置密码、删除用户（删除用户会清理其全部数据）。
