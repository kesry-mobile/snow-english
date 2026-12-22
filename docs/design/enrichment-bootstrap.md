# 首次启动管理员与单词释义补全设计（v0.4.0）

## 1. 首次启动自动创建管理员

- 启动时（迁移/种子之后）检查 `users` 表中是否存在 `role='admin'` 的用户：
  - 已存在管理员：不做任何修改（不重置密码、不新建）。
  - 不存在管理员：
    - 若环境变量 `SNOW_ADMIN_USERNAME` + `SNOW_ADMIN_PASSWORD` 同时提供：创建/提升该用户为 admin/active（沿用现有逻辑，日志只打印用户名）。
    - 否则：创建用户名 `admin`、**随机密码**（crypto/rand，24 位 URL-safe 字符）的 admin/active 用户，并把**用户名与密码输出到控制台**（stdout / systemd journal）。
- 控制台输出示例（只在首次创建时打印，后续启动不打印密码）：

```
首次启动已创建管理员账号 username=admin password=<随机密码>
```

- 密码不写入数据库以外的文件；管理员登录后可在后台修改（或重置）。
- 环境变量仍保留为可选覆盖；默认走随机密码流程。

## 2. 单词释义补全（单词本释义/音标）

### 2.1 问题

扩展保存的整句/整篇内容会被服务端自动收集单词到 `wordbook`；若单词不在内置种子词库中，`translation`（释义）与 `phonetic`（音标）为空，管理后台单词本与 Android 端显示为空。

### 2.2 方案

服务端在后台对缺少释义的词调用免费词典接口补全，并缓存结果：

- 数据源（按顺序）：
  1. 有道词典 `GET https://dict.youdao.com/jsonapi?q=<word>`：
     - 解析 `ec.word[0].trs[].tr[].l.i[]` 拼接为释义（如 `n. 有效运用；部署，调动`）；
     - `ec.word[0].ukphone` / `usphone` 作为音标。
  2. MyMemory `GET https://api.mymemory.translated.net/get?q=<word>&langpair=en|zh-CN` 兜底（仅译文，无音标）。
- 新增表 `word_translations`：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| word | TEXT PK | 归一化小写单词 |
| translation | TEXT NOT NULL | 中文释义 |
| phonetic_uk | TEXT NOT NULL DEFAULT '' | 英式音标 |
| phonetic_us | TEXT NOT NULL DEFAULT '' | 美式音标 |
| source | TEXT NOT NULL | `youdao` / `mymemory` |
| updated_at | TEXT NOT NULL | |

- 触发时机：
  - 启动时回填：查询 `wordbook` 中 `translation=''` 的不同单词，逐个检查缓存/补全；
  - 保存 passage 自动收集单词后：对本次涉及且单词本中存在空释义的词入队；
  - 处理流程：缓存命中直接使用；否则调用词典接口，成功后写 `word_translations`，并批量更新该词在 `wordbook` 中空释义/空音标的行（`LOWER(word)=word`，音标格式 `/.../`）。失败仅记录日志，下次启动/下次入队重试。
- 后台执行：独立 worker（2 个并发即可），不阻塞 `/passages/sync` 请求；去重队列；优雅关闭时停止。
- 可配置：`SNOW_ENRICH`（默认 `true`），测试中可关闭/注入 mock lookup，避免访问外网。
- 多用户隔离：`word_translations` 是全局词典缓存，不含用户内容；`wordbook` 更新按单词匹配，仅填充空字段。

## 3. 版本

- 服务端 `0.4.0`（功能调整）；扩展/Android 保持 `0.3.0`。
