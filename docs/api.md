# API 规范（v1）

- Base URL：`http://<host>:8080/api/v1`
- 编码：UTF-8 JSON；请求头 `Content-Type: application/json`
- 时间：UTC，RFC3339（如 `2026-12-22T08:00:00Z`）
- 鉴权：`Authorization: Bearer <JWT>`（注册/登录/健康检查/版本接口除外）
- 错误响应：

```json
{
  "error": {
    "code": "INVALID_CREDENTIALS",
    "message": "用户名或密码错误"
  }
}
```

| 错误码 | HTTP | 说明 |
| --- | --- | --- |
| `BAD_REQUEST` | 400 | 参数缺失/格式错误 |
| `UNAUTHORIZED` | 401 | 缺少或无效 token |
| `INVALID_CREDENTIALS` | 401 | 用户名或密码错误 |
| `FORBIDDEN` | 403 | 无权访问 |
| `NOT_FOUND` | 404 | 资源不存在 |
| `USERNAME_TAKEN` | 409 | 用户名已被占用 |
| `RATE_LIMITED` | 429 | 请求过于频繁 |
| `INTERNAL` | 500 | 内部错误 |

---

## 1. 系统

### GET `/healthz`

无需鉴权（不在 `/api/v1` 下，路径为 `/healthz`）。

```json
{ "status": "ok", "version": "0.1.0", "time": "2026-12-22T08:00:00Z" }
```

### GET `/api/v1/version`

```json
{ "version": "0.1.0", "commit": "abc1234", "builtAt": "2026-12-22T00:00:00Z", "contentVersion": "2026-12-22.1" }
```

---

## 2. 认证与用户

### POST `/auth/register`

```json
{ "username": "alice", "password":"example-pass-123", "displayName": "Alice" }
```

- `username`：3–32 位，`[A-Za-z0-9_]`，唯一。
- `password`：8–128 位。
- `displayName`：可选，默认等于 `username`。
- 注册受服务端 `registration_mode` 控制（v0.3.0+）：
  - `open`：正常创建 `active` 用户并返回 token；
  - `approval`：创建 `pending` 用户，返回 `201 { "pending": true, "user": {...} }`（无 token，需管理员审核后登录）；
  - `closed`：返回 `403 REGISTRATION_CLOSED`（"注册已关闭，请联系管理员"）。

响应 `201`：

```json
{
  "token": "<jwt>",
  "user": { "id": 1, "username": "alice", "displayName": "Alice", "role": "user", "status": "active", "dailyGoal": 20, "createdAt": "2026-12-22T08:00:00Z" }
}
```

### POST `/auth/login`

```json
{ "username": "alice", "password":"example-pass-123" }
```

响应 `200`：同注册响应体（`token` + `user`）。

登录错误（v0.3.0+）：

| 错误码 | HTTP | 说明 |
| --- | --- | --- |
| `INVALID_CREDENTIALS` | 401 | 用户名或密码错误 |
| `ACCOUNT_PENDING` | 403 | 账号待管理员审核 |
| `ACCOUNT_DISABLED` | 403 | 账号已被禁用 |

> 已签发的 token 也会在每次请求时校验用户状态；被禁用或待审核的账号立即失效。

### POST `/auth/change-password`（v0.5.1）

需要登录。请求：

```json
{ "currentPassword": "当前密码", "newPassword": "新密码" }
```

- `newPassword`：8–128 位，否则 `400 BAD_REQUEST`。
- 当前密码错误：`400 INVALID_CURRENT_PASSWORD`（"当前密码不正确"）。故意不返回 401，避免客户端把用户登出。
- 成功：`200 { "token": "<新的 jwt>", "user": {...} }`。修改密码后旧 token 立即失效（包括本次请求所用的 token），客户端必须保存并改用新 token。
- 与登录接口共用每 IP 限流。

令牌失效规则（v0.5.1）：每个 token 携带签发时的账号 `token_version`；管理员重置密码或用户修改密码都会让该版本 +1，此前签发的所有 token 随即返回 `401 UNAUTHORIZED`。升级前签发的 token 没有版本号，按 0 处理，在该账号下次修改密码前继续有效。

### GET `/me`

响应 `200`：

```json
{
  "id": 1,
  "username": "alice",
  "displayName": "Alice",
  "role": "user",
  "status": "active",
  "dailyGoal": 20,
  "createdAt": "2026-12-22T08:00:00Z",
  "stats": { "streak": 3, "totalLearned": 120, "dueToday": 15 }
}
```

### PATCH `/me`

```json
{ "displayName": "Alice W", "dailyGoal": 30 }
```

字段均可选。`dailyGoal` 范围 5–500。响应 `200`：更新后的用户对象（不含 `stats`）。

---

## 3. 内容

### GET `/content/manifest`

响应 `200`：

```json
{
  "packs": [
    { "code": "primary", "name": "小学核心词", "description": "小学阶段常用单词", "level": "primary", "wordCount": 120, "version": "2026-12-22.1", "updatedAt": "2026-12-22T00:00:00Z" }
  ],
  "grammarVersion": "2026-12-22.1",
  "grammarCount": 24,
  "contentVersion": "2026-12-22.1",
  "serverVersion": "0.1.0"
}
```

版本约定（v0.5.1）：`packs[].version` 是各词库包自己的版本，客户端（Android）只在它与已下载的版本不同时重新下载该词库包；`grammarVersion` 变化时客户端刷新语法列表。管理后台新增 / 修改 / 删除 / 恢复单词会更新所在词库包的 `version`（移动到其他词库包时两个包都会更新），新增 / 修改 / 删除 / 恢复语法点会更新 `grammarVersion`。这些版本是单调递增的 UTC 时间戳；内置内容升级（`content_version.txt` 变化）时统一重置为新的内容版本。

### GET `/packs/{code}/words?since=<RFC3339>&cursor=<opaque>&limit=<1-500>`

- `since`：可选，仅返回 `updatedAt > since` 的单词。
- `cursor`：可选，上一页返回的 `nextCursor`。
- `limit`：默认 200，最大 500。

响应 `200`：

```json
{
  "items": [
    {
      "id": 101,
      "packCode": "cet4",
      "headword": "abandon",
      "phoneticUk": "/əˈbændən/",
      "phoneticUs": "/əˈbændən/",
      "partOfSpeech": "v.",
      "definitions": [
        { "pos": "v.", "meaning": "放弃；抛弃", "example": "They abandoned the plan.", "exampleZh": "他们放弃了这个计划。" }
      ],
      "phrases": [
        { "phrase": "abandon oneself to", "meaning": "沉溺于" }
      ],
      "tags": ["cet4", "core"],
      "difficulty": 2,
      "audioUrl": "",
      "version": "2026-12-22.1",
      "updatedAt": "2026-12-22T00:00:00Z"
    }
  ],
  "nextCursor": "eyJpZCI6MTAxfQ==",
  "version": "2026-12-22.1"
}
```

### GET `/words/{id}`

响应 `200`：单个 Word 对象；不存在返回 404。

### GET `/grammar?level=<primary|junior|senior|cet4>&since=<RFC3339>&cursor=<opaque>&limit=<1-200>`

响应 `200`：

```json
{
  "items": [
    { "id": 1, "level": "primary", "title": "一般现在时", "summary": "表示经常发生的动作或存在的状态", "updatedAt": "2026-12-22T00:00:00Z" }
  ],
  "nextCursor": "",
  "version": "2026-12-22.1"
}
```

### GET `/grammar/{id}`

响应 `200`：

```json
{
  "id": 1,
  "level": "primary",
  "title": "一般现在时",
  "summary": "表示经常发生的动作或存在的状态",
  "sections": [
    { "heading": "基本用法", "body": "主语是第三人称单数时，动词要加 -s 或 -es。" }
  ],
  "examples": [
    { "en": "She likes apples.", "zh": "她喜欢苹果。" }
  ],
  "tips": ["注意 be 动词与实义动词的否定形式不同。"],
  "updatedAt": "2026-12-22T00:00:00Z"
}
```

---

## 4. 单词本（扩展 → 服务端）

### POST `/wordbook/sync`

请求：

```json
{
  "items": [
    {
      "clientId": "0b0f8c1e-6d2a-4f6e-9a3b-2f0c1d2e3f40",
      "word": "abandon",
      "translation": "放弃；抛弃",
      "phonetic": "/əˈbændən/",
      "context": "They abandoned the plan.",
      "sourceUrl": "https://example.com/article",
      "source": "extension",
      "capturedAt": "2026-12-22T08:00:00Z"
    }
  ]
}
```

- 单次最多 100 条；`clientId` 必填且用户内唯一；`word` 必填（≤200 字符）。
- 幂等：相同 `(userId, clientId)` 已存在则视为 `duplicate`，不重复插入。

响应 `200`：

```json
{
  "accepted": 1,
  "duplicates": 0,
  "items": [
    { "clientId": "0b0f8c1e-6d2a-4f6e-9a3b-2f0c1d2e3f40", "id": 55, "status": "new" }
  ]
}
```

### GET `/wordbook?status=<new|learning|mastered>&since=<RFC3339>&cursor=<opaque>&limit=<1-500>`

响应 `200`：

```json
{
  "items": [
    {
      "id": 55,
      "clientId": "0b0f8c1e-6d2a-4f6e-9a3b-2f0c1d2e3f40",
      "word": "abandon",
      "translation": "放弃；抛弃",
      "phonetic": "/əˈbændən/",
      "context": "They abandoned the plan.",
      "sourceUrl": "https://example.com/article",
      "source": "extension",
      "status": "new",
      "createdAt": "2026-12-22T08:00:00Z",
      "updatedAt": "2026-12-22T08:00:00Z"
    }
  ],
  "nextCursor": ""
}
```

### PATCH `/wordbook/{id}`

```json
{ "status": "mastered", "snoozedUntil": "2027-01-21T08:00:00Z" }
```

字段均可选；`snoozedUntil` 可为 `null` 清除 snooze（v0.3.0）。响应 `200`：更新后的单词本条目（含 `snoozedUntil`）。

---

## 5. 学习进度（Android ↔ 服务端）

### POST `/progress/sync`

请求：

```json
{
  "items": [
    {
      "wordId": 101,
      "state": "review",
      "dueAt": "2026-12-25T08:00:00Z",
      "intervalDays": 3,
      "ease": 2.5,
      "repetitions": 2,
      "lapses": 0,
      "lastReviewedAt": "2026-12-22T08:00:00Z",
      "snoozedUntil": null
    }
  ]
}
```

- `state`：`new` | `learning` | `review` | `relearning` | `mastered`。
- `snoozedUntil`（可选，v0.3.0）：用户"已记住"后的静默截止时间（RFC3339 或 null）。
- 单次最多 500 条；按 `(userId, wordId)` upsert。

响应 `200`：

```json
{ "accepted": 1, "updatedAt": "2026-12-22T08:00:05Z" }
```

### GET `/progress?since=<RFC3339>&cursor=<opaque>&limit=<1-500>`

响应 `200`：

```json
{
  "items": [
    { "wordId": 101, "state": "review", "dueAt": "2026-12-25T08:00:00Z", "intervalDays": 3, "ease": 2.5, "repetitions": 2, "lapses": 0, "lastReviewedAt": "2026-12-22T08:00:00Z", "snoozedUntil": null, "updatedAt": "2026-12-22T08:00:05Z" }
  ],
  "nextCursor": ""
}
```

---

## 6. 打卡与统计

客户端可在请求中带 `X-Timezone-Offset: <分钟>`（相对 UTC 的偏移，东为正，取值 -720–840；缺失或非法时按 UTC 计算）。打卡日期是客户端的本地日期，服务端据此在用户的本地日历中计算“今天”、连续打卡天数以及 `today` / `last7Days`（v0.5.1）；适用于 `POST /checkins`、`GET /checkins`、`GET /stats/summary` 与 `GET /me`。

### POST `/checkins`

请求（同一天重复提交为更新）：

```json
{
  "date": "2026-12-22",
  "learnedCount": 10,
  "reviewedCount": 15,
  "correctCount": 22,
  "wrongCount": 3,
  "durationSec": 600
}
```

响应 `200`：

```json
{
  "checkin": { "date": "2026-12-22", "learnedCount": 10, "reviewedCount": 15, "correctCount": 22, "wrongCount": 3, "durationSec": 600, "goalMet": true },
  "streak": 4
}
```

### GET `/checkins?from=2026-12-01&to=2026-12-31`

响应 `200`：

```json
{
  "items": [
    { "date": "2026-12-22", "learnedCount": 10, "reviewedCount": 15, "correctCount": 22, "wrongCount": 3, "durationSec": 600, "goalMet": true }
  ],
  "streak": 4
}
```

### GET `/stats/summary`

响应 `200`：

```json
{
  "streak": 4,
  "longestStreak": 7,
  "totalLearned": 120,
  "masteredCount": 35,
  "today": { "learned": 10, "reviewed": 15, "correct": 22, "wrong": 3, "durationSec": 600, "goalMet": true },
  "last7Days": [
    { "date": "2026-12-16", "learned": 8, "reviewed": 12, "correct": 18, "wrong": 2, "durationSec": 480, "goalMet": true }
  ]
}
```

- `streak` 计算：从今天（或昨天，若今天尚未打卡）向前连续有打卡记录的天数。
- `goalMet`：`learnedCount + reviewedCount >= 用户 dailyGoal`。

---

## 7. 句子与整篇文章分析（v0.2.0）

扩展端可把翻译过的**整句**或**整篇文章**（原文 + 译文）保存到服务端。服务端按句切分、识别语法点、提取单词，并把句子保存为可供 Android 展示的例句。详细规则见 [design/passage-analysis.md](design/passage-analysis.md)。

### POST `/passages/sync`

请求（单次最多 20 条；`segments` 可省略，改用 `text` + `translation`）：

```json
{
  "items": [
    {
      "clientId": "8f0f8c1e-6d2a-4f6e-9a3b-2f0c1d2e3f40",
      "kind": "sentence",
      "title": "",
      "sourceUrl": "https://example.com/article",
      "segments": [
        { "text": "They abandoned the plan yesterday.", "translation": "他们昨天放弃了这个计划。" }
      ],
      "collectWords": true,
      "capturedAt": "2026-12-22T08:00:00Z"
    }
  ]
}
```

- `kind`：`sentence` | `article`；`collectWords` 默认 `true`（提取的词自动加入单词本，已存在则跳过）。
- 幂等：`(user_id, clientId)` 重复返回 `status: "duplicate"` 与已有 id。

响应 `200`：

```json
{
  "accepted": 1,
  "duplicates": 0,
  "items": [
    {
      "clientId": "8f0f8c1e-6d2a-4f6e-9a3b-2f0c1d2e3f40",
      "id": 12,
      "status": "created",
      "kind": "sentence",
      "sentenceCount": 1,
      "wordCount": 5,
      "grammarCount": 2,
      "collectedWords": 4,
      "sentences": [
        {
          "id": 31,
          "text": "They abandoned the plan yesterday.",
          "translation": "他们昨天放弃了这个计划。",
          "grammar": [
            { "code": "past_simple", "label": "一般过去时", "explanation": "表示过去发生的动作或状态。", "evidence": "abandoned" }
          ],
          "words": ["abandon", "plan", "yesterday"],
          "matchedWordIds": [101]
        }
      ]
    }
  ]
}
```

### GET `/passages?kind=<sentence|article>&limit=<1-100>&cursor=<opaque>`

返回当前用户的保存记录摘要（`id`、`kind`、`title`、`sourceUrl`、`preview`、`sentenceCount`、`wordCount`、`grammarCount`、`createdAt`、`updatedAt`），按 `updatedAt` 倒序。

### GET `/passages/{id}`

返回单条记录的完整分析（含 `sentences` 数组，结构同上）。

### GET `/examples?word=<word>&limit=<1-20>`

返回当前用户保存内容中包含该词的句子（按句子重复次数降序、再按时间倒序），供 Android 端展示“更多例句”：

```json
{
  "items": [
    {
      "sentenceId": 31,
      "passageId": 12,
      "text": "They abandoned the plan yesterday.",
      "translation": "他们昨天放弃了这个计划。",
      "grammar": [ { "code": "past_simple", "label": "一般过去时", "explanation": "...", "evidence": "abandoned" } ],
      "sourceUrl": "https://example.com/article",
      "occurrences": 3,
      "createdAt": "2026-12-22T08:00:00Z"
    }
  ]
}
```

### GET `/priority?limit=<1-50>`（v0.3.0）

返回当前用户重复出现次数最多的单词与句子，供 Android 优先推送（默认 20 条）。单词会过滤掉已掌握（`mastered`）、处于 snooze、或未到期的复习词。详细规则见 [design/auto-save-priority.md](design/auto-save-priority.md)。

```json
{
  "words": [
    {
      "word": "abandon",
      "wordId": 261,
      "wordbookId": 12,
      "translation": "放弃；抛弃",
      "phonetic": "/əˈbændən/",
      "partOfSpeech": "v.",
      "occurrences": 5,
      "sentenceCount": 4,
      "lastSeenAt": "2026-12-22T08:00:00Z"
    }
  ],
  "sentences": [
    {
      "text": "They abandoned the plan yesterday.",
      "translation": "他们昨天放弃了这个计划。",
      "occurrences": 3,
      "grammar": [ { "code": "past_simple", "label": "一般过去时", "explanation": "...", "evidence": "abandoned" } ],
      "lastSeenAt": "2026-12-22T08:00:00Z"
    }
  ]
}
```

### 单词本与进度的新增字段（v0.3.0）

- `GET /wordbook` 每项增加 `frequency`（该词出现的句子数）与 `snoozedUntil`。
- `GET /examples` 每项增加 `occurrences`（该句重复次数）。
- `POST /progress/sync`、`GET /progress` 增加 `snoozedUntil`。

## 7.5 知识资料（v0.5.0）

管理员在后台导入资料并发布后，普通用户可读取已发布的资料与分类句子；单词通过对应词库包下载。字段与行为详见 [design/knowledge-import.md](design/knowledge-import.md)。

### GET `/knowledge?level=&limit=&cursor=`

只返回 `status=published` 的导入，按 `publishedAt` 倒序、`id` 倒序。`level` 可选（`primary`/`junior`/`senior`/`college`/`cet4`/`domain`）。

```json
{
  "items": [
    {
      "id": 1,
      "title": "科技英语精选",
      "level": "senior",
      "domain": "科技",
      "description": "…",
      "packCode": "knowledge-1",
      "sentenceCount": 30,
      "shortCount": 10,
      "longCount": 12,
      "hardCount": 8,
      "wordCount": 120,
      "version": "2026-12-24T10:00:00Z",
      "updatedAt": "2026-12-24T10:00:00Z",
      "publishedAt": "2026-12-24T10:05:00Z"
    }
  ],
  "nextCursor": ""
}
```

### GET `/knowledge/{id}/sentences?kind=&limit=&cursor=`

只允许已发布导入；`kind` 可选 `short`/`long`/`hard`；按 `position` 升序分页。

```json
{
  "items": [
    {
      "id": 11,
      "position": 0,
      "text": "They abandoned the plan yesterday.",
      "translation": "",
      "kind": "short",
      "wordCount": 5,
      "grammar": [ { "code": "past_simple", "label": "一般过去时", "explanation": "…", "evidence": "abandoned" } ],
      "words": ["abandon", "plan", "yesterday"]
    }
  ],
  "nextCursor": ""
}
```

单词下载沿用 `GET /packs/{code}/words`（`packCode = knowledge-<id>`）；草稿导入对应的词库包不可见。

## 8. 管理后台 API（v0.3.0）

所有 `/api/v1/admin/*` 接口都需要 **admin 角色**的 `Authorization: Bearer <JWT>`，普通用户访问返回 `403 FORBIDDEN`。详细字段与行为见 [design/admin-ui.md](design/admin-ui.md)。

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/admin/overview` | 用户/内容/提交/打卡统计、注册模式、版本 |
| GET | `/admin/users?status=&q=&limit=&cursor=` | 用户列表（含每人的单词本/提交/打卡统计） |
| POST | `/admin/users` | 创建用户（用户名、密码、显示名、角色、状态、每日目标） |
| PATCH | `/admin/users/{id}` | 修改显示名/角色/状态/每日目标/重置密码 |
| DELETE | `/admin/users/{id}` | 删除用户及其全部数据（不能删自己/最后一个管理员） |
| GET | `/admin/passages?userId=&kind=&limit=&cursor=` | 所有用户的句子/文章提交 |
| DELETE | `/admin/passages/{id}` | 删除一条提交（级联句子） |
| GET | `/admin/wordbook?userId=&q=&limit=&cursor=` | 所有用户的单词本条目 |
| DELETE | `/admin/wordbook/{id}` | 删除一条单词本条目 |
| GET | `/admin/packs` | 词库包列表 |
| GET | `/admin/words?pack=&q=&limit=&cursor=` | 单词列表（含 source） |
| POST / PUT / DELETE | `/admin/words`、`/admin/words/{id}` | 新增/编辑/软删除单词（写入 `source=admin`） |
| GET | `/admin/grammar?level=&q=&limit=&cursor=` | 语法点列表 |
| POST / PUT / DELETE | `/admin/grammar`、`/admin/grammar/{id}` | 新增/编辑/软删除语法点 |
| GET / PATCH | `/admin/settings` | 读取/修改 `registrationMode`（`open`/`approval`/`closed`） |
| POST | `/admin/imports` | 上传文件或粘贴文本创建知识导入（multipart；字段见 design/knowledge-import.md） |
| GET | `/admin/imports?status=&level=&limit=&cursor=` | 知识导入列表（按 id 倒序） |
| GET | `/admin/imports/{id}` | 单个导入摘要 |
| GET | `/admin/imports/{id}/sentences?kind=&limit=&cursor=` | 导入句子列表（短/长/难筛选） |
| GET | `/admin/imports/{id}/words?q=&limit=&cursor=` | 导入单词列表（词频、释义） |
| POST | `/admin/imports/{id}/publish`、`/unpublish` | 发布/下线导入（切换词库包可见性） |
| DELETE | `/admin/imports/{id}` | 删除导入及其词库包/句子/单词关联 |

### 静态后台入口

- `GET /`、`GET /admin` → `302 /admin/`
- `GET /admin/` → 管理后台页面（内嵌静态资源，无外部依赖）
- `GET /admin/assets/admin.css`、`GET /admin/assets/admin.js` → 静态资源

### 多用户隔离

- 普通用户接口的 `user_id` 只从 JWT 解析，不能读取/修改其他用户的数据；
- 句子/文章、单词本、进度、打卡、例句均按用户隔离；
- 管理接口可查看全部用户数据并支持按 `userId` 筛选，仅管理员可用。

## 9. 分页与增量约定

- 列表接口使用 `cursor`（不透明字符串，客户端原样回传）+ `limit`。
- 增量接口使用 `since`（RFC3339），只返回 `updatedAt > since` 的记录。
- 排序：内容类按 `id` 升序；同步类按 `updatedAt, id` 升序。
- `nextCursor` 为空字符串表示没有更多数据。

## 10. 示例（curl）

```bash
BASE=http://localhost:8080/api/v1

# 注册
curl -s -X POST $BASE/auth/register \
  -H 'Content-Type: application/json' \
  -d '{"username":"alice","password":"example-pass-123"}'

# 登录并取 token
TOKEN=$(curl -s -X POST $BASE/auth/login -H 'Content-Type: application/json' \
  -d '{"username":"alice","password":"example-pass-123"}' | sed -E 's/.*"token":"([^"]+)".*/\1/')

# 内容清单
curl -s $BASE/content/manifest -H "Authorization: Bearer $TOKEN"

# 同步单词本
curl -s -X POST $BASE/wordbook/sync -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"items":[{"clientId":"11111111-1111-4111-8111-111111111111","word":"abandon","translation":"放弃；抛弃"}]}'

# 打卡
curl -s -X POST $BASE/checkins -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"date":"2026-12-22","learnedCount":10,"reviewedCount":15,"correctCount":22,"wrongCount":3,"durationSec":600}'

# 统计
curl -s $BASE/stats/summary -H "Authorization: Bearer $TOKEN"
```
