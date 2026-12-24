# 数据模型（服务端 SQLite）

- 文件：`$SNOW_DB_PATH`（默认 `/data/snow.db`）
- 模式：WAL，`foreign_keys=ON`，`busy_timeout=5000`
- 所有时间字段使用 UTC RFC3339 文本（`TEXT`），由应用层写入
- 主键均为自增 `INTEGER PRIMARY KEY AUTOINCREMENT`
- 迁移：启动时执行 `CREATE TABLE IF NOT EXISTS`；后续版本通过 `schema_migrations` 记录

## 1. 表结构

### users

| 字段 | 类型 | 约束 | 说明 |
| --- | --- | --- | --- |
| id | INTEGER | PK | |
| username | TEXT | UNIQUE NOT NULL | 3–32 位 `[A-Za-z0-9_]` |
| password_hash | TEXT | NOT NULL | bcrypt |
| display_name | TEXT | NOT NULL | 默认等于 username |
| role | TEXT | NOT NULL DEFAULT 'user' | `user` / `admin`（v0.3.0） |
| status | TEXT | NOT NULL DEFAULT 'active' | `active` / `pending` / `disabled`（v0.3.0） |
| daily_goal | INTEGER | NOT NULL DEFAULT 20 | 每日目标（新学+复习） |
| created_at | TEXT | NOT NULL | |
| updated_at | TEXT | NOT NULL | |

### word_packs

| 字段 | 类型 | 约束 | 说明 |
| --- | --- | --- | --- |
| code | TEXT | PK | `primary` / `junior` / `senior` / `cet4` / `phrases` |
| name | TEXT | NOT NULL | 中文名称 |
| description | TEXT | NOT NULL | |
| level | TEXT | NOT NULL | `primary` / `junior` / `senior` / `cet4` / `phrase` |
| version | TEXT | NOT NULL | 内容版本 |
| sort_order | INTEGER | NOT NULL DEFAULT 0 | 展示顺序 |
| visible | INTEGER | NOT NULL DEFAULT 1 | 是否对普通用户可见（v0.5.0：导入包草稿为 0） |
| updated_at | TEXT | NOT NULL | |

### words

| 字段 | 类型 | 约束 | 说明 |
| --- | --- | --- | --- |
| id | INTEGER | PK | |
| pack_code | TEXT | NOT NULL REFERENCES word_packs(code) | |
| headword | TEXT | NOT NULL | 单词/短语 |
| phonetic_uk | TEXT | | |
| phonetic_us | TEXT | | |
| part_of_speech | TEXT | | 主词性 |
| definitions_json | TEXT | NOT NULL | `[{"pos","meaning","example","exampleZh"}]` |
| phrases_json | TEXT | NOT NULL DEFAULT '[]' | `[{"phrase","meaning"}]` |
| tags_json | TEXT | NOT NULL DEFAULT '[]' | |
| difficulty | INTEGER | NOT NULL DEFAULT 1 | 1–5 |
| audio_url | TEXT | NOT NULL DEFAULT '' | 预留 |
| source | TEXT | NOT NULL DEFAULT 'seed' | `seed` / `admin`（v0.3.0） |
| deleted | INTEGER | NOT NULL DEFAULT 0 | 软删除标记（v0.3.0） |
| version | TEXT | NOT NULL | |
| created_at | TEXT | NOT NULL | |
| updated_at | TEXT | NOT NULL | |
| | | UNIQUE(pack_code, headword) | 同包内不重复 |
| | | INDEX(pack_code, id) | |

### grammar_points

| 字段 | 类型 | 约束 | 说明 |
| --- | --- | --- | --- |
| id | INTEGER | PK | |
| level | TEXT | NOT NULL | `primary` / `junior` / `senior` / `cet4` |
| title | TEXT | NOT NULL | |
| summary | TEXT | NOT NULL | |
| sections_json | TEXT | NOT NULL | `[{"heading","body"}]` |
| examples_json | TEXT | NOT NULL | `[{"en","zh"}]` |
| tips_json | TEXT | NOT NULL DEFAULT '[]' | |
| sort_order | INTEGER | NOT NULL DEFAULT 0 | |
| source | TEXT | NOT NULL DEFAULT 'seed' | `seed` / `admin`（v0.3.0） |
| deleted | INTEGER | NOT NULL DEFAULT 0 | 软删除标记（v0.3.0） |
| version | TEXT | NOT NULL | |
| created_at | TEXT | NOT NULL | |
| updated_at | TEXT | NOT NULL | |
| | | UNIQUE(level, title) | |

### wordbook

扩展采集、用户收藏的单词。

| 字段 | 类型 | 约束 | 说明 |
| --- | --- | --- | --- |
| id | INTEGER | PK | |
| user_id | INTEGER | NOT NULL REFERENCES users(id) | |
| client_id | TEXT | NOT NULL | 扩展生成的 UUID |
| word | TEXT | NOT NULL | |
| translation | TEXT | NOT NULL DEFAULT '' | |
| phonetic | TEXT | NOT NULL DEFAULT '' | |
| context | TEXT | NOT NULL DEFAULT '' | 上下文句子 |
| source_url | TEXT | NOT NULL DEFAULT '' | |
| source | TEXT | NOT NULL DEFAULT 'extension' | `extension` / `app` |
| status | TEXT | NOT NULL DEFAULT 'new' | `new` / `learning` / `mastered` |
| snoozed_until | TEXT | | "已记住"静默截止时间（v0.3.0） |
| created_at | TEXT | NOT NULL | |
| updated_at | TEXT | NOT NULL | |
| | | UNIQUE(user_id, client_id) | 幂等键 |
| | | INDEX(user_id, updated_at) | |

### word_progress

用户对某个单词的 SRS 状态（`wordId` 来自 `words.id`）。

| 字段 | 类型 | 约束 | 说明 |
| --- | --- | --- | --- |
| user_id | INTEGER | NOT NULL REFERENCES users(id) | |
| word_id | INTEGER | NOT NULL | |
| state | TEXT | NOT NULL | `new` / `learning` / `review` / `relearning` / `mastered` |
| due_at | TEXT | NOT NULL | 下次到期时间 |
| interval_days | REAL | NOT NULL DEFAULT 0 | |
| ease | REAL | NOT NULL DEFAULT 2.5 | 难度因子 |
| repetitions | INTEGER | NOT NULL DEFAULT 0 | |
| lapses | INTEGER | NOT NULL DEFAULT 0 | |
| last_reviewed_at | TEXT | | |
| snoozed_until | TEXT | | "已记住"静默截止时间（v0.3.0） |
| updated_at | TEXT | NOT NULL | |
| | | PRIMARY KEY(user_id, word_id) | |
| | | INDEX(user_id, due_at) | |

### checkins

| 字段 | 类型 | 约束 | 说明 |
| --- | --- | --- | --- |
| user_id | INTEGER | NOT NULL REFERENCES users(id) | |
| date | TEXT | NOT NULL | 本地日期 `YYYY-MM-DD` |
| learned_count | INTEGER | NOT NULL DEFAULT 0 | |
| reviewed_count | INTEGER | NOT NULL DEFAULT 0 | |
| correct_count | INTEGER | NOT NULL DEFAULT 0 | |
| wrong_count | INTEGER | NOT NULL DEFAULT 0 | |
| duration_sec | INTEGER | NOT NULL DEFAULT 0 | |
| created_at | TEXT | NOT NULL | |
| updated_at | TEXT | NOT NULL | |
| | | PRIMARY KEY(user_id, date) | |

### content_meta

| 字段 | 类型 | 约束 | 说明 |
| --- | --- | --- | --- |
| key | TEXT | PK | 如 `content_version`、`grammar_version` |
| value | TEXT | NOT NULL | |
| updated_at | TEXT | NOT NULL | |

### app_settings（v0.3.0）

| 字段 | 类型 | 约束 | 说明 |
| --- | --- | --- | --- |
| key | TEXT | PK | 如 `registration_mode` |
| value | TEXT | NOT NULL | `open` / `approval` / `closed` |
| updated_at | TEXT | NOT NULL | |

### passages（v0.2.0）

扩展端保存的整句/整篇文章。

| 字段 | 类型 | 约束 | 说明 |
| --- | --- | --- | --- |
| id | INTEGER | PK | |
| user_id | INTEGER | NOT NULL REFERENCES users(id) | |
| client_id | TEXT | NOT NULL | 幂等键 |
| kind | TEXT | NOT NULL | `sentence` / `article` |
| title | TEXT | NOT NULL DEFAULT '' | |
| source_url | TEXT | NOT NULL DEFAULT '' | |
| translation | TEXT | NOT NULL DEFAULT '' | 译文拼接 |
| sentence_count | INTEGER | NOT NULL DEFAULT 0 | |
| word_count | INTEGER | NOT NULL DEFAULT 0 | 去重词数 |
| grammar_count | INTEGER | NOT NULL DEFAULT 0 | 语法命中总数 |
| created_at | TEXT | NOT NULL | |
| updated_at | TEXT | NOT NULL | |
| | | UNIQUE(user_id, client_id) | 幂等 |
| | | INDEX(user_id, updated_at) | |

### sentences（v0.2.0）

| 字段 | 类型 | 约束 | 说明 |
| --- | --- | --- | --- |
| id | INTEGER | PK | |
| passage_id | INTEGER | NOT NULL REFERENCES passages(id) | |
| user_id | INTEGER | NOT NULL REFERENCES users(id) | |
| position | INTEGER | NOT NULL | 句序 |
| text | TEXT | NOT NULL | 原句 |
| translation | TEXT | NOT NULL DEFAULT '' | 句译文 |
| grammar_json | TEXT | NOT NULL DEFAULT '[]' | `[{code,label,explanation,evidence}]` |
| words_json | TEXT | NOT NULL DEFAULT '[]' | 归一化内容词 |
| matched_word_ids_json | TEXT | NOT NULL DEFAULT '[]' | 命中词库的 words.id |
| text_hash | TEXT | NOT NULL DEFAULT '' | 归一化句子文本 SHA-256（v0.3.0，用于重复统计） |
| created_at | TEXT | NOT NULL | |
| | | INDEX(passage_id), INDEX(user_id), INDEX(user_id, text_hash) | |

### sentence_words（v0.2.0）

句子与归一化单词的倒排表，用于 `/examples?word=`。

| 字段 | 类型 | 约束 | 说明 |
| --- | --- | --- | --- |
| id | INTEGER | PK | |
| sentence_id | INTEGER | NOT NULL REFERENCES sentences(id) | |
| user_id | INTEGER | NOT NULL REFERENCES users(id) | |
| word | TEXT | NOT NULL | 归一化词形 |
| created_at | TEXT | NOT NULL | |
| | | INDEX(user_id, word), INDEX(sentence_id) | |

> `wordbook` 在 `collectWords=true` 时自动写入：`client_id = "auto:<lemma>"`、`source = "extension"`，已存在同名词则跳过。

## 2. 关系图

```mermaid
erDiagram
    users ||--o{ wordbook : has
    users ||--o{ word_progress : has
    users ||--o{ checkins : has
    word_packs ||--o{ words : contains
    words ||--o{ word_progress : tracked_by
    users ||--o{ passages : saves
    passages ||--o{ sentences : contains
    sentences ||--o{ sentence_words : indexes

    users {
        int id PK
        text username UK
        text password_hash
        text display_name
        int daily_goal
    }
    word_packs {
        text code PK
        text name
        text level
        text version
    }
    words {
        int id PK
        text pack_code FK
        text headword
        text definitions_json
    }
    wordbook {
        int id PK
        int user_id FK
        text client_id
        text word
        text status
    }
    word_progress {
        int user_id PK
        int word_id PK
        text state
        text due_at
    }
    checkins {
        int user_id PK
        text date PK
        int learned_count
        int reviewed_count
    }
```

## 3. 数据一致性约定

1. **幂等**：`wordbook` 以 `(user_id, client_id)` 唯一；`word_progress` 以 `(user_id, word_id)` upsert；`checkins` 以 `(user_id, date)` upsert。
2. **增量同步**：所有可同步记录均带 `updated_at`；客户端用 `since` 拉取变更。
3. **内容版本**：`words.version`、`grammar_points.version` 与 `word_packs.version` 在种子导入时统一设为内容版本（如 `2026-12-22.1`）。
4. **删除**：v0.1.0 不做物理删除同步；单词本状态用 `mastered` 表示掌握。
5. **打卡连续天数**：由 `checkins` 按日期倒序计算，允许"今天未打卡但昨天打过"时连续天数仍保留。

### word_translations（v0.4.0）

全局词典缓存（不包含用户内容），用于补全单词本中空释义/空音标。

| 字段 | 类型 | 约束 | 说明 |
| --- | --- | --- | --- |
| word | TEXT | PK | 归一化小写单词 |
| translation | TEXT | NOT NULL | 中文释义 |
| phonetic_uk | TEXT | NOT NULL DEFAULT '' | 英式音标 |
| phonetic_us | TEXT | NOT NULL DEFAULT '' | 美式音标 |
| source | TEXT | NOT NULL | `youdao` / `mymemory` |
| updated_at | TEXT | NOT NULL | |


### knowledge_imports（v0.5.0）

管理员导入的英语资料及其分析统计。详细规则见 [design/knowledge-import.md](design/knowledge-import.md)。

| 字段 | 类型 | 约束 | 说明 |
| --- | --- | --- | --- |
| id | INTEGER | PK | |
| title | TEXT | NOT NULL | 标题（≤200 字符） |
| level | TEXT | NOT NULL | `primary` / `junior` / `senior` / `college` / `cet4` / `domain` |
| domain | TEXT | NOT NULL DEFAULT '' | 领域（如 计算机/医学） |
| description | TEXT | NOT NULL DEFAULT '' | 说明 |
| source_type | TEXT | NOT NULL | `text` / `txt` / `md` / `docx` / `pdf` |
| source_name | TEXT | NOT NULL DEFAULT '' | 上传文件名 |
| status | TEXT | NOT NULL DEFAULT 'draft' | `draft` / `published` |
| pack_code | TEXT | NOT NULL DEFAULT '' | 导入词库包代码 `knowledge-<id>` |
| raw_text | TEXT | NOT NULL DEFAULT '' | 提取的原始文本 |
| sentence_count | INTEGER | NOT NULL DEFAULT 0 | 句子总数 |
| short_count | INTEGER | NOT NULL DEFAULT 0 | 短句数 |
| long_count | INTEGER | NOT NULL DEFAULT 0 | 长句数 |
| hard_count | INTEGER | NOT NULL DEFAULT 0 | 长难句数 |
| word_count | INTEGER | NOT NULL DEFAULT 0 | 写入词库包的单词数 |
| skipped_word_count | INTEGER | NOT NULL DEFAULT 0 | 未取到释义而跳过的单词数 |
| version | TEXT | NOT NULL DEFAULT '' | 内容版本（导入时间戳） |
| created_by | INTEGER | NOT NULL DEFAULT 0 | 管理员 user id |
| created_at / updated_at | TEXT | NOT NULL | |
| published_at | TEXT | NOT NULL DEFAULT '' | 最近一次发布时间；下线时清空 |

### knowledge_sentences（v0.5.0）

| 字段 | 类型 | 约束 | 说明 |
| --- | --- | --- | --- |
| id | INTEGER | PK | |
| import_id | INTEGER | NOT NULL REFERENCES knowledge_imports(id) ON DELETE CASCADE | |
| position | INTEGER | NOT NULL | 全文句序（从 0 开始） |
| text | TEXT | NOT NULL | 英文原句 |
| translation | TEXT | NOT NULL DEFAULT '' | 译文（预留） |
| kind | TEXT | NOT NULL | `short` / `long` / `hard` |
| word_count | INTEGER | NOT NULL DEFAULT 0 | 词数 |
| grammar_json | TEXT | NOT NULL DEFAULT '[]' | `[{code,label,explanation,evidence}]` |
| words_json | TEXT | NOT NULL DEFAULT '[]' | 内容词 lemma |
| created_at | TEXT | NOT NULL | |
| | | INDEX(import_id, kind, position) | |

### knowledge_words（v0.5.0）

| 字段 | 类型 | 约束 | 说明 |
| --- | --- | --- | --- |
| id | INTEGER | PK | |
| import_id | INTEGER | NOT NULL REFERENCES knowledge_imports(id) ON DELETE CASCADE | |
| word_id | INTEGER | NOT NULL | 导入词库包内的 `words.id` |
| headword | TEXT | NOT NULL | |
| frequency | INTEGER | NOT NULL DEFAULT 0 | 全文出现次数 |
| first_sentence | TEXT | NOT NULL DEFAULT '' | 首次出现的句子 |
| created_at | TEXT | NOT NULL | |
| | | INDEX(import_id, frequency DESC) | |
