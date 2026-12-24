# 知识导入与分发设计（v0.5.0）

## 1. 目标

管理员在后台导入英语学习资料（PDF / Word / 文本），服务端自动完成：

1. 提取纯文本；
2. 拆分句子，并按短句 / 长句 / 长难句分类；
3. 识别语法点、提取单词与词频；
4. 为单词补全释义、音标、例句，生成一个可下载的词库包；
5. 给资料标记级别（小学 / 初中 / 高中 / 大学 / CET-4 / 专业领域）与领域；
6. 发布后，普通用户在 Android 端可看到资料、下载对应单词并查看分类句子。

分析完全在服务端本地完成（词典释义除外，沿用现有有道 / MyMemory 免费词典并缓存到 `word_translations`）。

## 2. 文件与文本提取（`internal/importer`）

支持格式：

| 格式 | 处理方式 |
| --- | --- |
| `.txt` / `.md` | 按 UTF-8 读取，去掉 BOM；`.md` 去掉常见 Markdown 标记（标题 `#`、列表 `-`/`*`、代码围栏、链接语法保留文字） |
| `.docx` | 用 `archive/zip` 读取 `word/document.xml`，按 `<w:p>` 分段，拼接 `<w:t>` 文本（`<w:tab/>` → 空格，`<w:br/>` → 换行） |
| `.pdf` | 使用内置纯 Go PDF 文本提取（`internal/pdf`，BSD 许可，来自 rsc.io/pdf / dslipak/pdf），仅支持文字型 PDF；扫描件/图片型 PDF 提取为空 |
| `.doc` | 不支持，提示“请另存为 .docx 后重试” |
| 粘贴文本 | 管理后台可直接提交 `text` 字段，优先级低于上传文件 |

限制：

- 上传文件 ≤ 10 MiB；提取文本 ≤ 200,000 字符；超过则返回 `BAD_REQUEST`。
- 提取为空或只含空白/符号：返回“未提取到文字（可能是扫描件），请改用文字版 PDF、.docx 或直接粘贴文本”。
- 不做 OCR，不保留 PDF/Word 排版（只保留段落分隔）。
- 文件只保存在内存中处理，不落盘；原始文件名写入 `knowledge_imports.source_name`。

## 3. 分析规则（`internal/analyze` 扩展）

### 3.1 句子切分

复用现有 `analyze.SplitSentences`（`docs/design/passage-analysis.md` §4.1）。整段文本先按空行/段落分段，再逐段切句；不合并跨段句子。

### 3.2 句子分类（新增 `analyze.ClassifySentence`）

- 词数 `wordCount`：正则 `[A-Za-z]+(?:'[A-Za-z]+)?` 的匹配数（含停用词）。
- 语法命中数 `grammarCount = len(DetectGrammar(text))`。
- 从句标记：语法命中含 `relative_clause` / `object_clause` / `adverbial_clause` 任一。
- 分类：
  - `hard`（长难句）：`wordCount > 20`，或 `grammarCount >= 3`，或（`wordCount >= 14` 且含从句）；
  - `long`（长句）：非 `hard` 且 `wordCount >= 9`；
  - `short`（短句）：其余（`wordCount <= 8`）。

每句保存 `kind`、`wordCount`、`grammar_json`、`words_json`（内容词 lemma，来自 `ExtractWords`）。

### 3.3 单词与词频（新增 `analyze.WordFrequencies`）

- 用 `ExtractWords` 的归一化规则（小写、去停用词、简单词形还原）统计每个词的出现次数；
- 返回 `word → {frequency, firstSentence}`，按词频降序、首次出现顺序排序；
- 每篇最多取前 300 个词（`MAX_IMPORT_WORDS`）。

### 3.4 单词释义解析（导入时）

对每个候选词依次尝试：

1. 现有 `words` 表中同 headword 且 `deleted = 0` 的条目（优先 `source='seed'`，取第一个）→ 复用 `definitions`、`phonetic_uk/us`、`part_of_speech`；
2. `word_translations` 缓存；
3. 调用 `internal/dict`（有道 → MyMemory），并发上限 4，单次 8s，整体上限 45s；成功则写入 `word_translations`；
4. 仍失败则跳过该词，计入 `skippedWordCount`。

生成的新词条目：

- `headword`：lemma；
- `definitions`：命中的释义（没有词性时 `pos=""`）；`example` 取首次出现的句子（截断到 200 字符），`exampleZh` 为空；
- `phonetic_uk/us`、`part_of_speech`：来自命中来源，否则空；
- `difficulty`：3（默认）；
- `tags`：`["import", level]`，`domain` 非空时追加领域；
- `source = "admin"`，`version = 导入版本`。

若最终可用单词为 0，导入失败并返回 `BAD_REQUEST`（“未提取到可用的单词”），不创建导入记录。

## 4. 数据模型

### knowledge_imports

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| id | INTEGER PK | |
| title | TEXT NOT NULL | 标题（≤200 字符） |
| level | TEXT NOT NULL | `primary` / `junior` / `senior` / `college` / `cet4` / `domain` |
| domain | TEXT NOT NULL DEFAULT '' | 领域，如“计算机”“医学” |
| description | TEXT NOT NULL DEFAULT '' | 说明（≤1000 字符） |
| source_type | TEXT NOT NULL | `text` / `txt` / `md` / `docx` / `pdf` |
| source_name | TEXT NOT NULL DEFAULT '' | 上传文件名 |
| status | TEXT NOT NULL DEFAULT 'draft' | `draft` / `published` |
| pack_code | TEXT NOT NULL DEFAULT '' | 发布用词库包代码，固定为 `knowledge-<id>` |
| raw_text | TEXT NOT NULL DEFAULT '' | 提取出的原始文本（≤200000 字符） |
| sentence_count | INTEGER NOT NULL DEFAULT 0 | 句子总数 |
| short_count | INTEGER NOT NULL DEFAULT 0 | 短句数 |
| long_count | INTEGER NOT NULL DEFAULT 0 | 长句数 |
| hard_count | INTEGER NOT NULL DEFAULT 0 | 长难句数 |
| word_count | INTEGER NOT NULL DEFAULT 0 | 写入词库包的单词数 |
| skipped_word_count | INTEGER NOT NULL DEFAULT 0 | 未取到释义而跳过的单词数 |
| version | TEXT NOT NULL DEFAULT '' | 内容版本（导入时间戳） |
| created_by | INTEGER NOT NULL DEFAULT 0 | 管理员 user id |
| created_at / updated_at | TEXT NOT NULL | |
| published_at | TEXT NOT NULL DEFAULT '' | 最近一次发布时间；下线时清空 |

### knowledge_sentences

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| id | INTEGER PK | |
| import_id | INTEGER NOT NULL REFERENCES knowledge_imports(id) ON DELETE CASCADE | |
| position | INTEGER NOT NULL | 全文句序（从 0 开始） |
| text | TEXT NOT NULL | 英文原句 |
| translation | TEXT NOT NULL DEFAULT '' | 译文（当前导入不生成，预留） |
| kind | TEXT NOT NULL | `short` / `long` / `hard` |
| word_count | INTEGER NOT NULL DEFAULT 0 | 词数 |
| grammar_json | TEXT NOT NULL DEFAULT '[]' | `[{code,label,explanation,evidence}]` |
| words_json | TEXT NOT NULL DEFAULT '[]' | 内容词 lemma |
| created_at | TEXT NOT NULL | |
| | | INDEX(import_id, kind, position) |

### knowledge_words

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| id | INTEGER PK | |
| import_id | INTEGER NOT NULL REFERENCES knowledge_imports(id) ON DELETE CASCADE | |
| word_id | INTEGER NOT NULL | `words.id`（导入包内的单词） |
| headword | TEXT NOT NULL | |
| frequency | INTEGER NOT NULL DEFAULT 0 | 全文出现次数 |
| first_sentence | TEXT NOT NULL DEFAULT '' | 首次出现的句子 |
| created_at | TEXT NOT NULL | |
| | | INDEX(import_id, frequency DESC) |

### word_packs 变更

新增列 `visible INTEGER NOT NULL DEFAULT 1`：

- 种子包默认 `1`；导入包创建时 `visible = 0`；
- 发布 → `visible = 1`；下线 → `visible = 0`；
- 公开的 `GET /content/manifest`、`GET /packs/{code}/words` 只返回/允许 `visible = 1` 的包；管理后台仍可看到全部包；
- 删除导入时删除导入包、包内单词、相关 `word_progress`，以及 `knowledge_*` 行。

## 5. 管理 API（admin JWT）

统一错误体；分页 `limit` 默认 50、最大 200；`cursor` 为不透明字符串。

### POST `/api/v1/admin/imports`

`Content-Type: multipart/form-data`。字段：

| 字段 | 必填 | 说明 |
| --- | --- | --- |
| title | 是 | 标题，≤200 |
| level | 是 | `primary`/`junior`/`senior`/`college`/`cet4`/`domain` |
| domain | 否 | 领域，≤100；`level=domain` 时必填 |
| description | 否 | 说明，≤1000 |
| file | 与 text 二选一 | `.pdf`/`.docx`/`.txt`/`.md`，≤10 MiB |
| text | 与 file 二选一 | 直接粘贴的文本，≤200,000 字符 |
| sourceName | 否 | 显示的文件名（`text` 模式下使用） |

- 同时提供 `file` 与 `text` 时以 `file` 为准。
- 响应 `201`：导入摘要（见下）。

### GET `/api/v1/admin/imports?status=&level=&limit=&cursor=`

按 `id` 倒序返回导入摘要；`status` 可选 `draft`/`published`，`level` 可选。

```json
{
  "items": [
    {
      "id": 1,
      "title": "科技英语精选",
      "level": "senior",
      "domain": "科技",
      "description": "…",
      "sourceType": "pdf",
      "sourceName": "science.pdf",
      "status": "draft",
      "packCode": "knowledge-1",
      "sentenceCount": 30,
      "shortCount": 10,
      "longCount": 12,
      "hardCount": 8,
      "wordCount": 120,
      "skippedWordCount": 3,
      "version": "2026-12-24T10:00:00Z",
      "createdAt": "2026-12-24T10:00:00Z",
      "updatedAt": "2026-12-24T10:00:00Z",
      "publishedAt": ""
    }
  ],
  "nextCursor": ""
}
```

### GET `/api/v1/admin/imports/{id}`

返回单个导入摘要（字段同上）。

### GET `/api/v1/admin/imports/{id}/sentences?kind=&limit=&cursor=`

按 `position` 升序返回句子；`kind` 可选 `short`/`long`/`hard`。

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

### GET `/api/v1/admin/imports/{id}/words?q=&limit=&cursor=`

按 `frequency` 倒序返回单词（`q` 对 headword 做不区分大小写的子串过滤）。

```json
{
  "items": [
    {
      "wordId": 501,
      "headword": "abandon",
      "frequency": 3,
      "firstSentence": "They abandoned the plan yesterday.",
      "phoneticUk": "",
      "phoneticUs": "",
      "partOfSpeech": "v.",
      "definitions": [ { "pos": "v.", "meaning": "放弃", "example": "They abandoned the plan yesterday.", "exampleZh": "" } ]
    }
  ],
  "nextCursor": ""
}
```

### POST `/api/v1/admin/imports/{id}/publish`

- `draft` → `published`，`word_packs.visible = 1`，设置 `published_at` 与内容版本；
- 已发布时幂等返回当前摘要。

### POST `/api/v1/admin/imports/{id}/unpublish`

- `published` → `draft`，`word_packs.visible = 0`，清空 `published_at`；
- 已草稿时幂等返回当前摘要。

### DELETE `/api/v1/admin/imports/{id}`

删除导入及其句子、单词关联、导入包（`words`、`word_packs`）和对应 `word_progress`。不可恢复。

## 6. 普通用户 API（需登录，任意角色）

### GET `/api/v1/knowledge?level=&limit=&cursor=`

只返回 `status='published'` 的导入摘要（结构同管理端摘要），按 `published_at` 倒序、`id` 倒序。`level` 可选过滤。

### GET `/api/v1/knowledge/{id}/sentences?kind=&limit=&cursor=`

只允许已发布导入；结构同管理端句子列表。`kind` 可选。

> 单词下载沿用现有 `GET /api/v1/packs/{code}/words`（`packCode = knowledge-<id>`），Android 端通过既有词库下载流程缓存到 Room。

## 7. 管理后台 UI（admin_assets）

新增「知识导入」标签页：

- 上传表单：标题、级别（小学/初中/高中/大学/CET-4/专业领域）、领域、说明、文件选择（`.pdf,.docx,.txt,.md`）、粘贴文本、提交按钮；提交时禁用按钮并显示“分析中…”。
- 导入列表：ID、标题、级别/领域、状态、短/长/难句数、单词数、创建时间、操作（查看、发布/下线、删除）。
- 查看面板：导入摘要 + 句子列表（全部/短句/长句/长难句筛选）+ 单词列表（词频、释义）；可加载更多。
- 发布/下线/删除均二次确认；成功后刷新列表与概览。
- 所有文本使用 `textContent` 渲染，禁止 `innerHTML` 拼接。

## 8. Android 端

- 首页快捷入口新增「资料」，进入 `KnowledgeScreen`。
- `KnowledgeScreen`：列出已发布导入（标题、级别/领域、句数、短/长/难分布、词数、词库包下载状态）；操作：
  - 「下载单词」：调用现有 `downloadPack(packCode)`，把导入单词缓存到 Room，可离线学习；
  - 「查看句子」：进入 `KnowledgeDetailScreen`。
- `KnowledgeDetailScreen`：全部 / 短句 / 长句 / 长难句 筛选，展示句子、语法标签、内容词；分页加载。
- 知识列表与句子为在线接口（需网络）；已下载的单词通过既有词库/学习/复习/做题离线可用。
- 级别标签新增 `college` → 大学、`domain` → 专业领域。

## 9. 版本

- 服务端 `0.5.0`，Android `0.9.0`，扩展 `0.4.0`（不变）。
- 详见 `docs/versioning.md`。

## 10. 测试

- `internal/importer`：txt/md 清理、docx 段落提取、不支持的 .doc 报错、空文本报错、PDF 解析（使用最小文字型 PDF 夹具）。
- `internal/analyze`：句子分类（短/长/长难句边界）、词频统计。
- `internal/store`：导入创建/句子/单词/发布/下线/删除、可见包过滤。
- `internal/httpapi`：管理员导入（multipart 文本）、列表/句子/单词分页、发布/下线、普通用户仅见已发布、权限校验。
- Android：现有单元测试保持通过；知识页相关纯逻辑（如级别标签）可加单元测试。
