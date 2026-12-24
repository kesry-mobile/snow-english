# Android 端设计（android/）

## 1. 目标与约束

- 原生 Kotlin + Jetpack Compose + Material 3，**不使用 WebView**。
- 离线优先：内容与学习进度本地持久化，联网后自动同步。
- 最低 Android 8.0（API 26），targetSdk 35。
- 构建在 GitHub Actions 完成。

## 2. 技术栈与版本（锁定）

| 项 | 版本 |
| --- | --- |
| Gradle | 8.11.1（Wrapper） |
| Android Gradle Plugin | 8.7.3 |
| Kotlin | 2.0.21 |
| KSP | 2.0.21-1.0.28 |
| Compose Compiler | `org.jetbrains.kotlin.plugin.compose` 2.0.21 |
| Compose BOM | 2024.12.01 |
| compileSdk / targetSdk / minSdk | 35 / 35 / 26 |
| JDK | 17 |
| Room | 2.6.1 |
| Retrofit | 2.11.0 + `converter-kotlinx-serialization` |
| OkHttp | 4.12.0 |
| kotlinx.serialization | 1.7.3 |
| DataStore | 1.1.1 |
| WorkManager | 2.10.0 |
| Navigation Compose | 2.8.5 |
| Lifecycle | 2.8.7 |
| Activity Compose | 1.9.3 |
| Core KTX | 1.15.0 |
| JUnit | 4.13.2 |

- 包名：`com.kesry.snowenglish`；应用名：`雪英语`。
- 版本：`android/VERSION` → Gradle 读取为 `versionName`；`versionCode = major*10000 + minor*100 + patch`。
- 默认服务器地址：`BuildConfig.API_BASE_URL`，由 Gradle 属性 `apiBaseUrl` 提供，默认 `https://api.snow-english.example`；用户可在设置页覆盖。
- 服务器地址支持 IPv4、域名与 IPv6 字面量：IPv6 需使用方括号形式，如 `http://[2001:db8::1]:18080`（自动追加 `/api/v1`）。

## 3. 目录结构

```
android/
├── VERSION
├── settings.gradle.kts
├── build.gradle.kts
├── gradle.properties
├── gradlew / gradlew.bat / gradle/wrapper/
└── app/
    ├── build.gradle.kts
    ├── proguard-rules.pro
    └── src/
        ├── main/
        │   ├── AndroidManifest.xml
        │   ├── java/com/kesry/snowenglish/
        │   │   ├── SnowApp.kt
        │   │   ├── MainActivity.kt
        │   │   ├── di/AppContainer.kt
        │   │   ├── data/
        │   │   │   ├── local/ (AppDatabase, WordEntity, GrammarEntity, PackEntity, ProgressEntity, WordbookEntity, PendingEntity, DAO)
        │   │   │   ├── remote/ (ApiService, DTOs, AuthInterceptor, ApiClient)
        │   │   │   ├── prefs/ (UserPrefs via DataStore)
        │   │   │   └── repo/ (ContentRepository, AuthRepository, StudyRepository, WordbookRepository, StatsRepository)
        │   │   ├── domain/
        │   │   │   ├── model/ (Word, GrammarPoint, PackInfo, StudyProgress, WordbookItem, DailyStats)
        │   │   │   └── srs/ (SrsScheduler, SrsState)
        │   │   ├── sync/ (SyncWorker, SyncScheduler)
        │   │   ├── ui/
        │   │   │   ├── theme/
        │   │   │   ├── nav/ (AppNav)
        │   │   │   ├── components/
        │   │   │   ├── login/  home/  packs/  study/  quiz/  grammar/  wordbook/  stats/  settings/
        │   │   │   └── AppViewModel 等
        │   │   └── util/ (TtsManager, DateUtils, Result)
        │   └── res/ (values/strings.xml, themes, mipmap icons, xml/network_security_config.xml)
        └── test/java/com/kesry/snowenglish/ (SrsSchedulerTest, SyncQueueTest, DateUtilsTest, QuizPolicyTest)
```

## 4. 页面与导航

```
Login (含服务器地址配置)  ──登录成功──▶  Main (底部导航)
Main tabs:
  首页 Home       ──▶ StudySession (单词学习/复习) ──▶ SessionResult
                  ──▶ QuizMode (选择/默写/填写/综合/听力) ──▶ Quiz
                  ──▶ KnowledgeList ──▶ KnowledgeDetail
                  ──▶ GrammarList ──▶ GrammarDetail
                  ──▶ Packs (词库下载/选择)
  单词本 Wordbook  ──▶ WordDetail (可选)
  统计 Stats
  我的 Settings   ──▶ 服务器地址 / 每日目标 / TTS / 同步 / 关于
```

### 4.1 首页

- 顶部：问候、日期、连续打卡天数。
- 今日目标进度：`(learned+reviewed)/dailyGoal` 进度条。
- 今日任务卡片：待复习数、待新学数。
- 主按钮："开始复习"（有到期词时）/ "开始学习"。
- 快捷入口：学习、复习、语法、单词本、做题、资料。

### 4.2 学习会话

- 队列：到期复习词（`dueAt <= now`）优先，其次新词（`state = new`），直到达到每日目标。
- 卡片正面：单词、音标、发音按钮（TTS）、"显示释义"。
- 卡片背面：词性、中文释义、例句（英/中）、短语。
- 自评按钮：忘记 / 模糊 / 记得 → `SrsScheduler.review(state, rating, now)`。
- 忘记的词在本轮末尾重新出现（最多 2 次）。
- 每学一个词：更新 `word_progress`，写 `pending_progress`，累计当日统计。
- 会话结束：显示新学/复习/正确/错误/用时；自动生成/更新当日打卡并加入 `pending_checkin`。

### 4.3 做题

- 入口：首页快捷入口「做题」；先选题型，再开始答题。
- 题型：
  - 选择：看词选义 / 看义选词（4 选 1，干扰项来自同批候选词）。
  - 默写：给中文释义，输入英文单词。
  - 填写：从单词释义例句或本地例句缓存中取含目标词的句子，整词挖空为 `______`，输入单词补全；无例句时该题回退为默写并提示。
  - 听力：TTS 朗读单词后选择释义。
  - 综合：选择 + 默写 + 填写混合出题。
- 出题：优先已学词（不足 4 个回退全词库），候选 20 个词，每套最多 10 题；同一套题不重复单词。
- 判定：忽略大小写、首尾空白与首尾标点；空输入不算正确（`QuizPolicy`）。
- 结果：正确率、错题回顾、再来一次 / 换一种题型；答错计入当日统计，错词在复习时优先出现。

### 4.4 语法

- 列表按等级分组（小学/初中/高中/CET-4）。
- 详情：标题、摘要、段落（heading + body）、例句（英/中）、提示。
- 纯 Compose 文本渲染，不使用 WebView / HTML。

### 4.5 单词本

- 展示服务端同步来的单词（扩展采集），按状态过滤（新词/学习中/已掌握）。
- 操作：标记已掌握、加入学习（写入 `word_progress` 为 `new`）。
- 离线可查看缓存。

### 4.6 统计

- 连续打卡、最长连续、累计学习词数、已掌握数。
- 近 7 天柱状图（Compose Canvas 绘制）。
- 日历热力图（可选 P1）。

### 4.8 知识资料（v0.9.0）

- 入口：首页快捷入口「资料」→ `KnowledgeList`；详情 `KnowledgeDetail`。
- 列表：`GET /knowledge` 返回管理员已发布的导入（标题、级别/领域、说明、短/长/难句数、词数、词库包状态）；卡片提供「下载单词」（复用 `downloadPack(packCode)`，缓存到 Room 后可离线学习）与「查看句子」。
- 详情：`GET /knowledge/{id}/sentences?kind=`，筛选 全部 / 短句 / 长句 / 长难句，分页加载；每句展示英文、语法标签、内容词。
- 知识列表与句子为在线数据（需网络）；已下载单词仍可离线学习、复习与做题。
- 级别标签：`college` → 大学、`domain` → 专业领域。

### 4.7 设置

- 服务器地址（保存后重启同步）、每日目标（5–500）、TTS 语速（0.5–1.5）。
- 立即同步、退出登录、关于（版本号、构建信息）。

## 5. SRS 调度（`SrsScheduler`）

```kotlin
enum class Rating { AGAIN, HARD, GOOD }
enum class CardState { NEW, LEARNING, REVIEW, RELEARNING, MASTERED }

data class SrsState(
  val state: CardState = CardState.NEW,
  val ease: Double = 2.5,
  val intervalDays: Double = 0.0,
  val repetitions: Int = 0,
  val lapses: Int = 0,
  val dueAt: Long = 0L,
  val lastReviewedAt: Long = 0L,
)
```

规则（`now` 为 UTC 毫秒）：

| 评分 | 处理 |
| --- | --- |
| AGAIN | `lapses++`；`ease = max(1.3, ease - 0.2)`；`repetitions = 0`；`intervalDays = 0`；`state = LEARNING`（若原为 REVIEW/MASTERED 则 RELEARNING）；`dueAt = now + 10 分钟` |
| HARD | `ease = max(1.3, ease - 0.15)`；`intervalDays = max(1.0, intervalDays * 1.2)`；`repetitions++`；`dueAt = now + intervalDays 天`；`state = LEARNING`（若 repetitions < 2）否则 REVIEW |
| GOOD | 若 `repetitions == 0` → `intervalDays = 1`；若 `repetitions == 1` → `intervalDays = 3`；否则 `intervalDays = min(365, intervalDays * ease)`；`repetitions++`；`dueAt = now + intervalDays 天`；`state = REVIEW`（若原为 LEARNING 且 repetitions ≥ 2） |
| 掌握 | 当 `state == REVIEW` 且 `intervalDays >= 21` 且 `repetitions >= 4` → `MASTERED` |

- `dueAt` 计算使用 `intervalDays` 取整到天；LEARNING 状态用 10 分钟间隔。
- 单元测试覆盖上述分支与边界（ease 下限、间隔上限、掌握判定）。

## 6. 数据与同步

### 6.1 Room 表（本地）

- `packs(code PK, name, description, level, wordCount, version, updatedAt)`
- `words(id PK, packCode, headword, phoneticUk, phoneticUs, partOfSpeech, definitionsJson, phrasesJson, tagsJson, difficulty, version, updatedAt)`
- `grammar(id PK, level, title, summary, sectionsJson, examplesJson, tipsJson, updatedAt)`
- `progress(wordId PK, state, ease, intervalDays, repetitions, lapses, dueAt, lastReviewedAt, updatedAt, dirty)`
- `wordbook(id PK, clientId, word, translation, phonetic, context, sourceUrl, source, status, createdAt, updatedAt)`
- `daily_stats(date PK, learned, reviewed, correct, wrong, durationSec, goalMet)`
- `pending_sync(id PK autoincrement, type, payloadJson, createdAt, attempts)`
- `meta(key PK, value)`（contentVersion、grammarVersion、lastSyncAt 等）

### 6.2 同步策略

- 登录后：`GET /content/manifest` → 版本变化则分页拉取 `/packs/{code}/words` 与 `/grammar`，写入 Room。
- 上传：`SyncWorker` 读取 `pending_sync`：
  - `progress` → 批量 `POST /progress/sync`（≤500）
  - `checkin` → `POST /checkins`
  - 成功后删除队列项；失败按指数退避重试（WorkManager `BackoffPolicy.EXPONENTIAL`，初始 30s）。
- 拉取：`GET /wordbook` 增量更新本地单词本；`GET /stats/summary` 更新统计。
- 触发：App 启动、手动"立即同步"、WorkManager 周期任务（每 6 小时，需网络）。
- 冲突：以服务端 `updatedAt` 为准；本地 `dirty=true` 的进度优先上传。

## 7. 网络与安全

- `AuthInterceptor` 为请求附加 `Authorization: Bearer <token>`；401 时清 token 并回到登录页。
- 服务器地址允许 `http://`（局域网/调试）与 `https://`；`network_security_config.xml` 允许明文（仅调试与自托管场景）。
- token 存于 DataStore（私有目录）。

## 8. 构建配置

- `android/VERSION` 读取为版本号。
- `android/gradle.properties`：`org.gradle.jvmargs=-Xmx2g -Dfile.encoding=UTF-8`、`android.useAndroidX=true`、`kotlin.code.style=official`。
- `app/build.gradle.kts`：
  - `buildConfigField("String", "API_BASE_URL", "\"${project.findProperty("apiBaseUrl") ?: "https://api.snow-english.example"}\"")`
  - `buildFeatures { compose = true; buildConfig = true }`
  - 签名：若环境变量 `ANDROID_KEYSTORE_PATH`、`ANDROID_KEYSTORE_PASSWORD`、`ANDROID_KEY_ALIAS`、`ANDROID_KEY_PASSWORD` 均提供，则 release 使用固定 keystore 签名；否则 release 回退 debug 签名（本地可构建）。
- 依赖仓库：`google()`、`mavenCentral()`。
- 单元测试：`./gradlew testDebugUnitTest`；构建：`./gradlew assembleDebug`。

## 8.1 检查更新（v0.1.2+）

- 数据源：GitHub Releases API `https://api.github.com/repos/kesry-mobile/snow-english/releases?per_page=30`，筛选 `android-v*` 稳定版，按 semver 取最新；取 `.apk` 资源与 `html_url`。
- 比较 `BuildConfig.VERSION_NAME`：有新版本时在“设置 → 关于”显示最新版本、更新说明与“下载更新”按钮；按钮用 `Intent.ACTION_VIEW` 打开 APK 下载地址，由系统浏览器下载后安装。
- 失败（网络错误、限流 403/429、无发布）在页面显示可读提示，不影响其他功能。
- 更新保留数据的前提：同包名 + 同签名。CI 需配置固定签名 Secrets（见 `docs/ci-cd.md`），否则 debug 签名每次不同，只能卸载重装。

## 9. CI（android.yml）

1. 读取 `android/VERSION`，校验标签（`android-v*` 时）。
2. `actions/setup-java@v4`（temurin 17）+ `gradle/actions/setup-gradle@v4`。
3. `android-actions/setup-android@v3`（可选，确保 SDK 平台）。
4. 配置了签名 Secrets 时解码 keystore 并 `./gradlew assembleRelease`；否则 `./gradlew assembleDebug`。
5. 上传 APK，重命名为 `snow-english-android-<version>-release.apk` 或 `-debug.apk`。
6. 标签时创建 Release 并附加 APK。

## 10. 验收自检

- [ ] `grep -ri webview android/app/src` 无业务使用。
- [ ] 单元测试覆盖 SRS。
- [ ] 三端 API DTO 与 `docs/api.md` 字段一致。
- [ ] 首次启动可配置服务器地址并登录。
- [ ] 设置页可检查更新并下载最新 APK。

## 11. 学习导航、默写与 TTS（v0.4.0）

- **TTS**：`AndroidManifest.xml` 增加 `<queries><intent><action android:name="android.intent.action.TTS_SERVICE"/></intent></queries>`；`TtsManager` 在引擎初始化完成前缓存待朗读文本，初始化成功后设置 `AudioAttributes(USAGE_MEDIA, CONTENT_TYPE_SPEECH)`、优先 `Locale.US` 失败回退 `Locale.ENGLISH`，再播放缓存文本并应用语速。
- **上一个 / 下一个**：`StudyViewModel` 维护已浏览历史；"上一个"回到上一张（当前未完成卡放回队首），"下一个"跳过当前进入下一张或结束会话；跳过不计入 learned/reviewed/correct/wrong；已评价词回看时避免重复提交。
- **默写弹窗**：会话内维护 `spelledIds`；当前词未拼写时，点击"已记住"或"下一个"先弹出默写对话框（显示中文释义/词性，输入英文单词，忽略大小写）；拼写正确后记录并继续原动作，错误提示重试，取消不动作；已拼写过不再弹窗。

## 12. TTS 音色与免费在线 TTS（v0.5.0）

- **设置**：`ttsMode`（auto/system/online，默认 auto）、`ttsOnlineVoice`（youdao_us/youdao_uk/baidu）、`ttsSystemVoice`（系统 voice.name）、`ttsRate`、`ttsPitch`；DataStore 持久化，`AppContainer` 监听并应用到 `TtsManager`。
- **系统 TTS**：保留初始化竞态/音频属性/英文语言回退/待播缓存；暴露英语音色列表（名称、locale、quality、latency），可选择并应用；默认自动选择最佳英语音色。
- **在线 TTS（免费）**：
  - **Edge 神经语音（优先，v0.7.0）**：`wss://api.msedgeservices.com/tts/cognitiveservices/websocket/v1`，`Ocp-Apim-Subscription-Key` + `Sec-MS-GEC` v1 token + `Sec-MS-GEC-Version=1-143.0.3650.75`；SSML voice 来自条目（46 个英文音色：美音/英音/澳音/加音/印音/爱尔兰/新西兰/南非/新加坡/香港/肯尼亚/尼日利亚/菲律宾/坦桑尼亚，男女声可选），WebSocket 二进制帧拼接 MP3；设置页可按男/女筛选。
  - 备用：有道 `https://dict.youdao.com/dictvoice?audio=<encoded>&type=2`（美音）/`type=1`（英音）；百度 `https://fanyi.baidu.com/gettts?lan=en&text=<encoded>&spd=3&source=web`。
  - 下载/合成 MP3 到 `cacheDir/tts`，文件名 `SHA-256(provider|voice|text)`；MediaPlayer 播放，`PlaybackParams` 应用语速/音调；缓存上限约 100 文件/50MB。
- **回退**：离线、请求失败、超时、文本 >200 字符时回退系统 TTS；stop/shutdown 取消下载与播放并释放资源。
- **设置页**：模式选择、在线音色、系统音色弹窗列表、语速/音调滑杆、试听。

## 13. 知识资料（v0.9.0）

- 接口：`GET /knowledge`、`GET /knowledge/{id}/sentences`（字段见 docs/api.md §7.5）。
- 数据：列表与句子不落 Room；单词通过导入词库包 `knowledge-<id>` 走既有词库下载流程缓存。
- 入口：首页快捷入口「资料」；导航路由 `knowledge`、`knowledge/{id}`。
- 离线：知识列表/句子需网络，失败时显示可重试错误；已下载单词可离线使用。
