# 句子 / 整篇文章分析与例句设计（v0.2.0）

## 1. 目标

扩展端不仅保存单词，还可以保存**整句**和**整篇文章**（原文 + 译文）。服务端对保存内容进行离线分析：

1. 拆分句子（整篇按句切分）；
2. 识别语法点（时态、语态、从句、非谓语等规则）；
3. 提取单词（去停用词、简单词形还原）；
4. 把句子作为例句保存，供 Android 端单词学习时展示；
5. 可选地把提取出的单词自动加入用户单词本（去重）。

分析完全在服务端本地完成，不调用外部 AI / NLP 服务。

## 2. API

### POST `/api/v1/passages/sync`

请求（单次最多 20 条）：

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

- `kind`：`sentence` | `article`。
- `segments`：可选；为空时使用 `text` + `translation` 作为单段。整篇文章可传多个段落/块。
- `text` 单条总长度 ≤ 20,000 字符；`segments` ≤ 200；`collectWords` 默认 `true`。
- 幂等：`(user_id, client_id)` 唯一，重复提交返回 `duplicate` 与已有 id。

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

### GET `/api/v1/passages?kind=<sentence|article>&limit=<1-100>&cursor=<opaque>`

返回当前用户的保存记录摘要（按 `updatedAt` 倒序）：

```json
{
  "items": [
    {
      "id": 12,
      "kind": "sentence",
      "title": "",
      "sourceUrl": "https://example.com/article",
      "preview": "They abandoned the plan yesterday.",
      "sentenceCount": 1,
      "wordCount": 5,
      "grammarCount": 2,
      "createdAt": "2026-12-22T08:00:00Z",
      "updatedAt": "2026-12-22T08:00:00Z"
    }
  ],
  "nextCursor": ""
}
```

### GET `/api/v1/passages/{id}`

返回单条记录的完整分析（`sentences` 结构同上）。

### GET `/api/v1/examples?word=<word>&limit=<1-20>`

返回当前用户保存内容中包含该词的句子（按时间倒序），用于 Android 端“更多例句”：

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

- `word` 大小写不敏感；按归一化词形（lemma）匹配 `sentence_words.word` / `sentence_words.lemma`。
- 无结果返回空数组。

## 3. 数据模型（新增）

### passages

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| id | INTEGER PK | |
| user_id | INTEGER NOT NULL | |
| client_id | TEXT NOT NULL | 幂等键 |
| kind | TEXT NOT NULL | `sentence` / `article` |
| title | TEXT NOT NULL DEFAULT '' | |
| source_url | TEXT NOT NULL DEFAULT '' | |
| translation | TEXT NOT NULL DEFAULT '' | 段落译文拼接 |
| sentence_count | INTEGER NOT NULL DEFAULT 0 | |
| word_count | INTEGER NOT NULL DEFAULT 0 | 去重后的词数 |
| grammar_count | INTEGER NOT NULL DEFAULT 0 | 语法命中总数 |
| created_at | TEXT NOT NULL | |
| updated_at | TEXT NOT NULL | |
| | | UNIQUE(user_id, client_id) |

### sentences

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| id | INTEGER PK | |
| passage_id | INTEGER NOT NULL | |
| user_id | INTEGER NOT NULL | |
| position | INTEGER NOT NULL | 句序 |
| text | TEXT NOT NULL | 原句 |
| translation | TEXT NOT NULL DEFAULT '' | 句译文（尽量对齐） |
| grammar_json | TEXT NOT NULL DEFAULT '[]' | `[{code,label,explanation,evidence}]` |
| words_json | TEXT NOT NULL DEFAULT '[]' | 归一化后的内容词 |
| matched_word_ids_json | TEXT NOT NULL DEFAULT '[]' | 命中词库的 words.id |
| created_at | TEXT NOT NULL | |
| | | INDEX(passage_id), INDEX(user_id) |

### sentence_words

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| id | INTEGER PK | |
| sentence_id | INTEGER NOT NULL | |
| user_id | INTEGER NOT NULL | |
| word | TEXT NOT NULL | 归一化词（lemma） |
| created_at | TEXT NOT NULL | |
| | | INDEX(user_id, word), INDEX(sentence_id) |

### 单词本自动收集

- `collectWords=true` 时，对提取出的唯一内容词（每篇最多 100 个）：
  - 若用户单词本中已存在同名词（大小写不敏感）则跳过；
  - 否则插入 `wordbook`：`client_id = "auto:<lemma>"`，`source = "extension"`，`context` 取该词首次出现的句子，`translation` 取词库释义（命中时）否则为空。
- 已存在手动保存的同名词不覆盖。

## 4. 分析规则（`internal/analyze`）

### 4.1 句子切分 `SplitSentences(text)`

- 按 `.` `!` `?` `。` `！` `？` 切分，句末标点保留在句内；
- 处理常见缩写（Mr. / Mrs. / Ms. / Dr. / etc. / e.g. / i.e.）不切分；
- 处理小数点、引号内句末标点；去除空句与纯符号句。

### 4.2 单词提取 `ExtractWords(text)`

- 正则提取 `[A-Za-z]+(?:'[A-Za-z]+)?`，转小写，去所有格 `'s`；
- 去停用词（a/an/the/is/are/was/were/be/been/being/am/do/does/did/have/has/had/and/or/but/if/then/so/of/to/in/on/at/for/with/from/by/as/that/this/these/those/it/its/he/she/they/we/you/i/me/him/her/them/us/my/your/his/our/their/not/no/yes/will/would/can/could/may/might/must/should/shall/there/here/when/where/who/whom/which/what/why/how 等）；
- 简单词形还原：
  - 不规则表：was/were/been/being/am/is/are→be；has/had→have；did/does→do；went/gone→go；made→make；took/taken→take；came→come；saw/seen→see；said→say；got/gotten→get；gave/given→give；found→find；thought→think；told→tell；became→become；left→leave；felt→feel；brought→bring；began/begun→begin；kept→keep；held→hold；wrote/written→write；stood→stand；heard→hear；meant→mean；met→meet；ran→run；paid→pay；sat→sit；spoke/spoken→speak；led→lead；grew/grown→grow；lost→lose；fell/fallen→fall；sent→send；built→build；understood→understand；drew/drawn→draw；broke/broken→break；spent→spend；cut/put/set/read→原形；等等；
  - 规则：`-ies`→`y`；`-es`（s/x/z/ch/sh 后）→去 `es`；`-s`→去 `s`；`-ing`→去 `ing`（必要时补 `e`）；`-ed`→去 `ed`（必要时补 `e`）；
- 输出按首次出现顺序去重；单词长度 ≥ 2。

### 4.3 语法识别 `DetectGrammar(sentence)`

返回 `[]GrammarHit`，每项 `{code,label,explanation,evidence}`。至少实现以下规则（大小写不敏感）：

| code | 触发（示例） | label | 说明 |
| --- | --- | --- | --- |
| `present_continuous` | `am/is/are + V-ing` | 现在进行时 | be + 动词-ing |
| `present_perfect` | `have/has + 过去分词` | 现在完成时 | have/has + 过去分词 |
| `past_perfect` | `had + 过去分词` | 过去完成时 | had + 过去分词 |
| `past_continuous` | `was/were + V-ing` | 过去进行时 | was/were + 动词-ing |
| `future` | `will + V` / `be going to + V` | 一般将来时 | will / be going to |
| `passive_voice` | `be + 过去分词` | 被动语态 | be + 过去分词 |
| `modal_verbs` | `can/could/may/might/must/should/would/shall/ought to` | 情态动词 | 情态动词 + 动词原形 |
| `relative_clause` | `who/whom/whose/which/that/where/when` | 定语从句 | 关系词引导 |
| `object_clause` | `say/think/know/believe/... + that/if/whether/what/how/...` | 宾语从句 | 动词 + 引导词 |
| `adverbial_clause` | `because/although/though/if/unless/when/while/since/until/as soon as/so that/...` | 状语从句 | 连词引导 |
| `infinitive` | `to + 动词原形`（排除 to the/a/an/代词） | 动词不定式 | to + 动词原形 |
| `gerund` | 介词或特定动词后 `V-ing` | 动名词 | 介词/动词 + V-ing |
| `comparative_superlative` | `more/most/less/least + 形容词` 或常见 `-er/-est` | 比较级/最高级 | 比较级与最高级 |
| `there_be` | `there is/are/was/were/has been/have been` | There be 句型 | 表示存在 |
| `question` | 以 `?` 结尾 | 疑问句 | 一般疑问/特殊疑问 |
| `exclamation` | 以 `!` 结尾 | 感叹句 | — |

- 每条规则匹配后取第一处证据（匹配片段）；
- 同一 code 只返回一次；
- 规则实现为纯函数，附单元测试（正例 + 反例）。

### 4.4 句子/译文对齐

- 每个 segment 先切分英文句子；若 segment 只有一句，译文直接作为该句译文；
- 若多句：按中文句末标点（`。！？；`）切分译文，若数量与英文句数一致则一一对应；否则首句使用整段译文，其余为空。
- `passages.translation` 为各 segment 译文拼接（空格/换行）。

## 5. 扩展端行为

- 划词翻译卡片：新增"保存句子"按钮（选区为多词/句子时）→ `savePassage`（`kind: sentence`，`segments:[{text, translation}]`）。
- 整页翻译完成后：popup 增加"保存整篇"按钮 → 从内容脚本收集已翻译块 `segments:[{text, translation}]` → `savePassage`（`kind: article`）。
- 离线/未登录：写入 `chrome.storage.local` 的 `passageQueue`；登录后/联网自动同步，逻辑与 `wordQueue` 相同（幂等 clientId、批量 ≤20、401 保留、失败重试）。
- popup 状态显示待同步单词数 + 待同步句子/文章数。
- 保存成功后显示服务端返回的分析摘要（句子数/单词数/语法点数）。

## 6. Android 端行为

- 学习卡片新增"更多例句"区域：当卡片显示某个单词时，从 `/api/v1/examples?word=<headword>` 拉取（最多 3 条），显示英文句子、中文译文与语法标签；离线时展示本地缓存。
- 本地缓存：Room 新增 `sentence_examples` 表（`word`, `sentenceId`, `text`, `translation`, `grammarJson`, `sourceUrl`, `updatedAt`），同步或拉取后写入。
- 扩展自动收集的单词通过既有 `/api/v1/wordbook` 同步到 Android 单词本，无需额外接口。

## 7. 版本

- 本功能随 `server 0.2.0`、`extension 0.2.0`、`android 0.2.0` 发布（MAJOR 均为 0，保持一致）。
