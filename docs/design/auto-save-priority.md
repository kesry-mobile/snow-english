# 自动保存、重复统计与"已记住"设计（v0.3.0）

## 1. 目标

1. 扩展端翻译过的**单词/整句/整篇文章段落**自动保存到服务端，不需要用户手动点"保存"；
2. 未配置服务端（或未登录/离线）时自动保存到本地队列，配置/登录后自动同步；
3. 服务端记录每个用户哪些**单词**、**句子**重复出现（出现次数），并提供优先学习列表；
4. Android 端优先推送重复出现的单词（学习队列）与句子（首页高频句子/例句排序）；
5. Android 端提供"已记住"按钮：用户手动标记后，短时间内（默认 30 天）不再推送该词。

## 2. 扩展端自动保存

### 2.1 触发时机

- **划词翻译成功**：自动把选中文本 + 译文作为一条 `kind=sentence` 的 passage 保存（单词、短语、句子均自动保存）。
- **整页翻译完成**（或用户停止翻译且有已翻译块）：自动把已翻译块 `segments:[{text,translation}]` 作为一条 `kind=article` 的 passage 保存。
- 不再需要"保存句子""保存整篇"按钮；翻译卡片只保留复制/朗读/关闭与自动保存状态（"已自动保存"/"已暂存，稍后同步"）。
- 手动"加入单词本"按钮移除（服务端会从 passage 自动收集单词到单词本）；上下文菜单可保留作为可选补充。

### 2.2 本地队列与"未配置服务端"

- 判断服务端未配置：`settings.serverUrl` 为空或等于默认占位 `https://api.snow-english.example`。
- 未配置/未登录/网络失败：写入 `chrome.storage.local` 的 `passageQueue`，不弹错误；UI 显示"已暂存（本地）"。
- 配置服务器并登录后，`syncNow`/定时 alarm 自动同步 `passageQueue`；同步成功后显示"已自动保存"。
- 队列与已有 `wordQueue` 逻辑一致：批量 ≤20、幂等、401 保留。

### 2.3 幂等 clientId

自动保存使用**确定性 clientId**，避免重复翻译/刷新产生重复记录：

```
clientId = "auto-" + sha256hex(kind + "|" + normalizedSourceUrl + "|" + normalizedText).slice(0, 40)
```

- `normalizedSourceUrl`：去掉 `#hash` 与末尾 `/`。
- `normalizedText`：段落文本用 `\n` 连接；trim + 折叠空白。
- 同一页面重复翻译同一句/同一篇 → 相同 clientId → 服务端返回 `duplicate`，不重复入库。

## 3. 服务端重复统计

### 3.1 数据变更

- `sentences.text_hash TEXT NOT NULL DEFAULT ''`：句子的归一化文本 SHA-256（小写、折叠空白、去掉首尾句末标点），索引 `(user_id, text_hash)`；旧数据启动时回填。
- `word_progress.snoozed_until TEXT`（可空，RFC3339）。
- `wordbook.snoozed_until TEXT`（可空，RFC3339）。

重复次数按用户实时统计（不新增计数表）：

- 单词出现次数 = 该用户 `sentence_words` 中该 `word` 的行数（即包含该词的句子数）；`sentenceCount` = 包含该词的句子数；`lastSeenAt` = 最近出现句子时间。
- 句子出现次数 = 该用户 `sentences` 中相同 `text_hash` 的行数。

### 3.2 新增接口 `GET /api/v1/priority?limit=<1-50>`（需登录）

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

- `limit` 默认 20，最大 50；`words`、`sentences` 各取前 `limit` 条。
- 排序：`occurrences` 降序 → `lastSeenAt` 降序 → `word`/`text` 升序。
- 仅统计当前用户的数据（多用户隔离）。
- `wordId`：词库 `words` 中 headword 匹配的最小 id（无则 null）；`wordbookId`：用户单词本条目 id（无则 null）。
- `translation`/`phonetic`：优先取单词本，其次词库释义/音标；无则为空字符串。

**过滤规则（"已记住"生效）**：以下单词不出现在 `words` 中：

- 单词本条目 `status='mastered'`，或 `snoozed_until > now`；
- 对应 `word_progress` 存在且 `state='mastered'`，或 `snoozed_until > now`，或（`state != 'new'` 且 `due_at > now`）。

句子不做过滤。

### 3.3 现有接口增强

- `GET /api/v1/wordbook`：每项增加 `frequency`（该词出现句子数）与 `snoozedUntil`。
- `GET /api/v1/examples?word=`：按句子重复次数降序、再按时间降序；每项增加 `occurrences`。
- `POST /api/v1/progress/sync` 与 `GET /api/v1/progress`：新增可选字段 `snoozedUntil`（RFC3339 或 null）。
- `PATCH /api/v1/wordbook/{id}`：请求体新增可选 `snoozedUntil`（RFC3339 或 null），响应含 `snoozedUntil`。
- `POST /api/v1/passages/sync`：写入 `sentences.text_hash`。

## 4. Android 端

### 4.1 优先推送重复单词

- 学习会话开始时调用 `GET /api/v1/priority?limit=20`，取 `words`。
- 队列顺序：到期复习词（dueAt ≤ now）→ 优先词（重复次数高、未掌握/未 snooze、且不在当前队列中）→ 新词（按每日目标）。
- 优先词映射：有 `wordId` 且本地词库有该词 → 用词库 Word；否则用单词本信息构造卡片（`word`、`translation`、`phonetic`、`partOfSpeech`），进度使用负 id（沿用现有单词本本地学习机制）。
- 首页新增"高频句子"卡片：展示 `priority.sentences` 前 3 条（英文、中文、出现次数），可折叠/隐藏。
- 单词卡片"更多例句"优先展示重复次数高的句子（服务端已排序），并显示"出现 N 次"。

### 4.2 "已记住"（30 天不再推送）

- 学习卡片增加"已记住"按钮（单词本条目也可提供）。
- 点击后：
  - `snoozeUntil = now + 30 天`；
  - 本地 progress：`state = 'review'`、`dueAt = snoozeUntil`、`snoozedUntil = snoozeUntil`、`lastReviewedAt = now`，写入 pending 进度同步；
  - 若存在单词本条目：`status = 'learning'`、`snoozedUntil = snoozeUntil`，写入待同步；
  - 从当前会话移除该卡片并跳到下一张；提示"已记住，30 天内不再推送"。
- Room 升级：`progress`、`wordbook` 表新增 `snoozedUntil` 列（DB 版本 +1，迁移不清空数据）。
- 同步 DTO：progress 增加 `snoozedUntil`；wordbook PATCH 增加 `snoozedUntil`。
- 服务端 `/priority` 按第 3.2 节过滤；30 天后 `snoozedUntil` 过期且 `dueAt` 到期，单词会重新进入复习/优先队列。

## 5. 版本

- 随 `server 0.3.0`、`extension 0.3.0`、`android 0.3.0` 发布（MAJOR 均为 0）。
