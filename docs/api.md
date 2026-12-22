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

响应 `201`：

```json
{
  "token": "<jwt>",
  "user": { "id": 1, "username": "alice", "displayName": "Alice", "dailyGoal": 20, "createdAt": "2026-12-22T08:00:00Z" }
}
```

### POST `/auth/login`

```json
{ "username": "alice", "password":"example-pass-123" }
```

响应 `200`：同注册响应体（`token` + `user`）。

### GET `/me`

响应 `200`：

```json
{
  "id": 1,
  "username": "alice",
  "displayName": "Alice",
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
{ "status": "mastered" }
```

响应 `200`：更新后的单词本条目。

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
      "lastReviewedAt": "2026-12-22T08:00:00Z"
    }
  ]
}
```

- `state`：`new` | `learning` | `review` | `relearning` | `mastered`。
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
    { "wordId": 101, "state": "review", "dueAt": "2026-12-25T08:00:00Z", "intervalDays": 3, "ease": 2.5, "repetitions": 2, "lapses": 0, "lastReviewedAt": "2026-12-22T08:00:00Z", "updatedAt": "2026-12-22T08:00:05Z" }
  ],
  "nextCursor": ""
}
```

---

## 6. 打卡与统计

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

返回当前用户保存内容中包含该词的句子（按时间倒序），供 Android 端展示“更多例句”：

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
      "createdAt": "2026-12-22T08:00:00Z"
    }
  ]
}
```

## 8. 分页与增量约定

- 列表接口使用 `cursor`（不透明字符串，客户端原样回传）+ `limit`。
- 增量接口使用 `since`（RFC3339），只返回 `updatedAt > since` 的记录。
- 排序：内容类按 `id` 升序；同步类按 `updatedAt, id` 升序。
- `nextCursor` 为空字符串表示没有更多数据。

## 9. 示例（curl）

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
