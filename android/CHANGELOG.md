# Changelog — Android

All notable changes to the Snow English Android app are documented here.
Format based on [Keep a Changelog](https://keepachangelog.com/); versioning follows [SemVer](https://semver.org/).

## [0.9.1] - 2026-12-24

### Added

- Learning progress is pulled from the server before every upload (`GET /progress`, pages of 500). After logging out, reinstalling or moving to a new phone every word used to be `new` locally, so the next review uploaded a fresh schedule that overwrote the server's state. A server row now replaces the local row only when the local row is missing or not dirty; dirty rows keep their local state and are uploaded as before, and local-only words (wordId ≤ 0) are never touched. If the request fails the pull is skipped and the sync continues. "立即同步" reports how many progress rows were restored when it pulled rows the phone did not have.
- Every API request now sends `X-Timezone-Offset` (the phone's offset from UTC in minutes, recomputed per request so daylight-saving changes are honoured). The server uses it to resolve "today" and streaks in the user's calendar day.
- "修改密码" in Settings → 账号 opens a dialog (current password, new password, confirm new password). The input is validated on the phone (all fields filled, new password 8–128 characters, both entries identical), the server's reason is shown in the dialog on failure (e.g. "当前密码不正确" for a wrong current password), and the new token returned by the server is stored so the old, now invalid, token is no longer used. The password fields are cleared after a successful change.
- Unit tests for the timezone offset, the pull decision and `GET /progress` decoding, the account-owner key, the change-password validation and request body, the duration limits and the midnight timer (`TimezoneOffsetTest`, `SyncPullTest`, `AccountScopeTest`, `DurationPolicyTest`, `DateUtilsTest`).

### Fixed

- One stale queued item no longer stops every sync. When an upload is rejected with a client error that will never succeed on retry (HTTP 400 / 404 etc., but not 401 / 403 / 429) — for example a wordbook entry the admin deleted on the server, or check-in data the server refuses — that item is now dropped and the sync continues with the remaining items. Before, the same item failed on every sync, so the manifest, pack updates, wordbook refresh and statistics were never reached again and Home kept showing "有 N 项学习记录待同步".
- A word pack that can no longer be downloaded (for example an unpublished knowledge pack, HTTP 404) is skipped instead of aborting the rest of the sync.
- "已记住" can be undone. "加入学习" on a remembered word now clears the 30-day snooze both locally (wordbook entry and learning progress; the word is due again immediately) and on the server (the PATCH request sends `"snoozedUntil": null` explicitly). Before, the word stayed hidden from the study queue and the priority feed for up to 30 days.
- Registering on a server whose registration mode is `approval` now says "注册成功，请等待管理员审核后再登录" instead of "服务器返回的登录凭证为空".
- Word packs and grammar edited in the admin backend are now downloaded: the server (0.5.1) advances the pack version and `grammarVersion` on such edits, which is what this app compares against.
- A review made while that same word was being uploaded is no longer lost. The dirty flag of each uploaded row is now cleared only if the row was not modified in the meantime (`markCleanIfUnchanged`); a row that changed stays dirty, keeps its queue entry and is uploaded again in the next round. Before, the whole batch was marked clean unconditionally, so the newer state was never sent.
- Local data now belongs to an account. Logging in records the owner (`<server URL>\n<username>`) and, when a different account or a different server logs in, the previous account's unsynced progress, wordbook, daily statistics and queue are cleared first (exactly as "退出登录" does). Before, after the 30-day token expiry a different account could log in on top of the previous user's data and upload it as its own. Logging back into the same account still keeps the local data.
- Session duration is capped: a single session adds at most 4 hours and a day's total is clamped to 86400 seconds, the limit the server accepts for a check-in. Before, an absurd wall-clock difference (device clock changed, app left open overnight) made the server reject the check-in with HTTP 400.
- "Today" no longer goes stale after midnight. The Home card and the statistics dashboard recompute the current date when the data changes and again at the next local midnight (a cancellable timer in `DateUtils`), instead of keeping the date they captured when the screen opened.
- The server address accepts an uppercase scheme (`HTTP://` / `HTTPS://`); validation now matches what `ServerUrl.normalize` already accepted.
- Room only falls back to destructive migration when the app is downgraded. An upgrade without a migration now fails loudly instead of silently wiping the learning data.
- Unit tests for the poison-item rule, the `clearSnooze` queue payload and the explicit-null request body (`SyncPlannerTest`).
- Second review fixes: the "waiting for approval" message after registering is shown for registration (it had been wired into login instead); a late 401 for a token that was just replaced by a password change no longer clears the new login; clearing local account data runs in one Room transaction and an in-flight progress pull stops when the account changes; progress is pulled at most every 15 minutes instead of on every sync; the midnight ticker re-reads the time zone and wakes in short slices so "today" also refreshes after deep sleep.

### Changed

- Version bumped to 0.9.1 (versionCode 901).

## [0.9.0] - 2026-12-24

### Added

- 知识资料（v0.9.0，见 docs/design/knowledge-import.md 第 8 节）：首页快捷入口新增「资料」（替换快捷入口中的「统计」，底部统计 tab 保留），进入知识资料列表页。
- `KnowledgeScreen`：在线加载已发布资料，卡片显示标题、级别/领域标签、说明、总句数（短/长/难分布）与词数，并根据本地词库包状态显示「未下载 / 已下载可离线学习 / 有新版本可更新」；「下载单词」复用 `ContentRepository.downloadPack(packCode)` 缓存到 Room（首次无当前学习包时自动设为当前包），「查看句子」进入详情；支持刷新与加载更多。
- `KnowledgeDetailScreen`：全部 / 短句 / 长句 / 长难句 筛选，调用 `GET /knowledge/{id}/sentences` 分页加载（「加载更多」），每句显示英文、译文（如有）、分类与词数、语法标签（label + code）与内容词；含加载、空态与错误重试状态。
- `ApiService` 新增 `GET knowledge?level=&limit=&cursor=` 与 `GET knowledge/{id}/sentences?kind=&limit=&cursor=`，新增 `KnowledgeImportDto`、`KnowledgeSentenceDto`、`KnowledgeListResponse`、`KnowledgeSentencesResponse`（语法复用 `ExampleGrammarDto`）。
- `KnowledgeRepository`（在线接口，不落 Room）并挂到 `AppContainer`；`KnowledgeFormat` 纯逻辑（级别标签、句数统计、下载状态、空态文案）。
- 级别标签 `levelLabel` 新增 `college` → 大学、`domain` → 专业领域（`primary`/`junior`/`senior`/`cet4` 保留）；逻辑移至 `KnowledgeFormat` 以便单测，`ui.components.levelLabel` 保持原签名。
- 导航新增 `knowledge` 与 `knowledge/{id}?title=` 路由；`HomeScreen` 新增 `onOpenKnowledge` 回调（由 `AppNav` 传入）。
- 单元测试 `KnowledgeFormatTest`（级别/领域、句数统计、下载状态、空态文案）与 `KnowledgeDtoTest`（列表/句子 JSON 示例解析与缺省字段容错）。

### Changed

- 知识资料列表与句子为在线接口（需网络）；已下载的单词通过既有词库、学习、复习与做题流程离线使用，不修改 Room schema。
- 版本号提升到 0.9.0（versionCode 900）。

## [0.8.0] - 2026-12-23

### Added

- 做题模式选择（v0.8.0）：首页「做题」入口先进入题型选择页，可选 选择 / 默写 / 填写 / 综合 / 听力；综合模式混合选择、默写与填写三种题型。
- 填写（例句填空，v0.8.0）：从单词释义例句或本地 `/examples` 缓存中取包含目标词的句子，按整词边界挖空为 `______`，用户输入单词补全；无可用例句时该题自动回退为默写并在页面上提示。
- 做题逻辑抽到 `domain/quiz`：`QuizPolicy`（答案归一化、整词挖空、判定）与 `QuizBuilder`（按模式出题，每套最多 10 题，已学词优先，不足回退全词库），纯 Kotlin 便于单元测试。
- 答案判定忽略大小写、首尾空白与首尾标点（保留词内连字符/撇号），空输入不算正确；默写与填空共用同一判定。
- 结果页新增「错题回顾」，逐条显示题目提示与正确答案，并提供「再来一次」「换一种题型」。
- `QuizPolicyTest` 覆盖挖空/判定/各模式出题/例句回退/题量上限。

### Changed

- 首页快捷入口「测验」更名为「做题」，测验页标题随题型显示。
- 版本号提升到 0.8.0（versionCode 800）。

## [0.7.0] - 2026-12-23

### Added

- Full Edge English voice library (v0.7.0): the online TTS voice list now exposes all 46 English Microsoft Edge neural voices (the 44 community edge-tts voices plus the existing Jenny/Guy/Sonia/Ryan), e.g. Ava, Ana, Aria, Andrew, Brian, Christopher, Emma, Eric, Michelle, Roger, Steffan, Hollie, Oliver, plus en-AU / en-CA / en-IN / en-IE / en-NZ / en-ZA / en-SG / en-HK / en-KE / en-NG / en-PH / en-TZ variants. `OnlineVoice` gains a `gender` field and 42 new entries whose `wire` is the Edge ShortName; the four original wires (`edge_us_female`, …) are kept so saved settings stay valid.
- `OnlineVoice.parse` accepts either the stored wire or an Edge ShortName (case-insensitive), still falling back to Edge US female; `selectable` now returns all 46 Edge voices plus Youdao US/UK and Baidu (49 total).
- The online voice dialog gained 全部 / 男声 / 女声 filters (local state) and remains scrollable; each row shows the neural voice name and locale.
- Unit tests for the 49-item list, wire/ShortName uniqueness, gender coverage (23 male / 23 female Edge voices), ShortName parsing, Ava SSML and the existing token/URL/frame tests.

### Changed

- Version bumped to 0.7.0 (versionCode 700).

## [0.6.0] - 2026-12-23

### Added

- Male / female online voices (v0.6.0): `OnlineVoice` gains four Microsoft Edge neural voices — `edge_us_male` (en-US-GuyNeural), `edge_us_female` (en-US-JennyNeural), `edge_gb_male` (en-GB-RyanNeural) and `edge_gb_female` (en-GB-SoniaNeural) — with `edge_us_female` as the new default; the Youdao (US/UK) and Baidu sources remain selectable.
- Edge TTS synthesis (v0.6.0): Edge voices are synthesised over an OkHttp WebSocket (`wss://api.msedgeservices.com/tts/cognitiveservices/websocket/v1`) with the v1 `Sec-MS-GEC` token (Windows file time rounded down to a 300-second window, ×10,000,000, TRUSTED_CLIENT_TOKEN, SHA-256 uppercase); the client sends `speech.config` (`audio-24khz-48kbitrate-mono-mp3`) and an SSML request frame, assembles MP3 from binary `Path:audio` frames, stops on `Path:turn.end`, times out after 15 s and falls back to the system engine on any failure. Downloaded audio reuses the existing cache, `MediaPlayer` and `PlaybackParams` path.
- Pure `TtsOnline` helpers for the Edge URL, token, SSML/XML escaping, speech-config/SSML frames and binary frame parsing, covered by unit tests (fixed token vectors, URL, SSML, voice mapping, frame parsing, cache keys).
- Settings page: online voice is now chosen from a readable list dialog (Edge US male/female, Edge GB male/female, Youdao US/UK, Baidu) with the neural voice name shown; rate/pitch sliders, system voice picker and preview are unchanged.

### Changed

- Default online voice is now Edge US female (`edge_us_female`); existing saved preferences keep their value.
- Version bumped to 0.6.0 (versionCode 600).

## [0.5.0] - 2026-12-23

### Added

- Adjustable TTS voice (v0.5.0): new settings `ttsMode` (auto/system/online, default auto = online first with system fallback), `ttsOnlineVoice` (youdao_us / youdao_uk / baidu, default youdao_us), `ttsSystemVoice` (system `voice.name`, empty = best English voice) and `ttsPitch` (0.5–2.0, default 1.0) persisted in DataStore; `ttsRate` is kept. `AppContainer` collects the preferences and applies mode, voices, rate and pitch to `TtsManager`.
- Free online TTS (v0.5.0): `TtsManager` downloads MP3 audio from the Youdao (`https://dict.youdao.com/dictvoice?audio=…&type=2|1`) and Baidu (`https://fanyi.baidu.com/gettts?lan=en&text=…&spd=3&source=web`) endpoints with OkHttp into `cacheDir/tts`, using `SHA-256(provider|voice|text)` as the file name, and plays it with `MediaPlayer`; `PlaybackParams` applies rate/pitch (ignored when unsupported); `AudioAttributes(USAGE_MEDIA, CONTENT_TYPE_SPEECH)`; the cache is pruned from oldest to newest at 100 files / 50 MB. Offline, timeout, HTTP errors, non-audio responses, playback errors and texts longer than 200 characters fall back to the system engine in both auto and online modes so playback is never silent.
- Selectable English system voices (v0.5.0): `TtsManager.availableSystemVoices()` exposes `name`, locale, quality and latency; the selected `tts.voice` is applied and an explicit voice takes precedence over automatic selection, which picks the highest-quality / lowest-latency English voice. The settings page can refresh the list and pick a voice from a dialog.
- Settings page TTS card (v0.5.0): mode chips (auto/system/online), online voice chips (Youdao US/UK, Baidu), system voice dialog (name, locale, quality, latency), rate slider, new pitch slider, preview button and the hint "免费在线 TTS，失败自动回退系统".
- Pure logic `TtsOnline` with unit tests (`TtsOnlineTest`) for URL construction/encoding, SHA-256 cache keys, cache eviction and online/system fallback; `TtsPolicyTest` is extended with system voice selection and quality/latency labels.

### Changed

- Version bumped to 0.5.0 (versionCode 500).

## [0.4.0] - 2026-12-22

### Added

- Study navigation (v0.4.0): new "上一个" / "下一个" buttons on the study card. `StudyViewModel` keeps a browsing history; "上一个" returns to the previous card (the current unfinished card is put back at the head of the queue) and "下一个" skips the current card and advances (finishing the session and saving the duration when the queue is empty). Skips do not count as learned/reviewed/correct/wrong. Revisiting an already-rated word disables rating and "已记住" and shows a hint, so nothing is submitted or counted twice; relearn cards that reappear can be rated again.
- Spelling check dialog (v0.4.0): per-session `spelledIds`; when the current word has not been spelled this session, "已记住" and "下一个" first open a dictation dialog showing the Chinese meaning and part of speech and asking for the English word (case-insensitive). A correct spelling records the word and performs the original action ("已记住" keeps the 30-day snooze; "下一个" skips ahead), a wrong spelling shows a retry hint, and cancel does nothing. Words already spelled this session are not asked again.
- Unit tests for the navigation/history logic (`StudyNavigator`), the dictation policy (`SpellingPolicy`) and pure TTS policy (`TtsPolicy`).

### Fixed

- TTS silence (v0.4.0): added `<queries><intent><action android:name="android.intent.action.TTS_SERVICE"/></intent></queries>` to `AndroidManifest.xml` for Android 11+ package visibility. Rewrote `TtsManager`: requests made before the engine initialization callback are cached (`pendingText`) and spoken automatically once ready; sets `AudioAttributes(USAGE_MEDIA, CONTENT_TYPE_SPEECH)`; tries `Locale.US` and falls back to `Locale.ENGLISH` while checking the `setLanguage` result; applies speech rate and pitch; logs initialization, language and `speak` failures instead of silently dropping them; `shutdown` cleans up the engine and pending text. Study, quiz and settings pronunciation calls all use this manager.

### Changed

- Version bumped to 0.4.0 (versionCode 400).

## [0.3.0] - 2026-12-22

### Added

- Priority push (v0.3.0): study sessions call `GET /api/v1/priority?limit=20` and build the queue as due reviews → priority words (high occurrence count; mastered, snoozed and not-yet-due review words are filtered server-side) → new words. Priority words map to a local library word when available, otherwise to a local wordbook card with a negative id.
- Home: new "High-frequency sentences" card showing the top 3 `priority.sentences` (English text, Chinese translation, occurrence count); collapsible.
- "More examples" on the study card now shows the occurrence count ("出现 N 次"); examples are ordered by occurrence count (server-side ordering is preserved in the cache).
- "Remembered" action (30-day snooze) on the study card and on wordbook entries: progress becomes `review` with `dueAt`/`snoozedUntil` = now + 30 days (pending progress sync), the wordbook entry becomes `learning` with `snoozedUntil` (pending PATCH), the card is removed from the current session and a "已记住，30 天内不再推送" notice is shown.
- Room: `progress` and `wordbook` gain a `snoozedUntil` column, `sentence_examples` gains `occurrences`; database version 3 with a non-destructive 2 → 3 migration (ALTER TABLE only).
- Progress sync and wordbook PATCH payloads carry optional `snoozedUntil`; wordbook entries parse `frequency` and `snoozedUntil`.
- Unit tests for the priority feed DTO/cache, queue ordering, snooze policy, pending payloads and migration SQL.

### Changed

- Version bumped to 0.3.0 (versionCode 300).

## [0.2.0] - 2026-12-22

### Added

- Study card back now shows "More examples" (up to 3): sentences saved from the browser extension that contain the word, fetched from `GET /api/v1/examples?word=<headword>&limit=3`, with the English sentence, Chinese translation and grammar tags.
- New Room table `sentence_examples` (primary key `word` + `sentenceId`) caches examples per word: cached examples are shown immediately, refreshed from the network when online, and used as fallback when offline or when the request fails. Database version 2 with a non-destructive 1 → 2 migration.
- Unit tests for the examples DTO parsing, cache mapping and merge/fallback logic.

### Changed

- Version bumped to 0.2.0 (versionCode 200).

## [0.1.2] - 2026-12-22

### Added

- Settings → About: "Check for updates" queries GitHub Releases (`android-v*` stable releases, highest semver), compares against the installed version and shows checking / up to date / update available / failure states.
- When a newer version is available, shows "Download update" (opens the release APK URL in the browser) and "View release page"; handles releases without an APK asset, network errors and GitHub API rate limits (HTTP 403/429).
- Unit tests for semver comparison, GitHub release parsing/filtering and update-check error handling.

### Changed

- Version bumped to 0.1.2 (versionCode 102).

## [0.1.1] - 2026-12-22

### Fixed

- Server URL validation now accepts IPv6 literal hosts (e.g. `http://[2001:db8::1]:18080`), including with `/api/v1` suffix; input hints updated.

## [0.1.0] - 2026-12-22

### Added

- Kotlin + Jetpack Compose + Material 3 app (no WebView), package `com.kesry.snowenglish`, minSdk 26 / targetSdk 35.
- Login/register with configurable server URL (DataStore), 401 handling and logout.
- Home dashboard: today's new/review counts, daily goal progress, streak, quick entries.
- Word packs: browse manifest, download/update to Room, choose current pack.
- Study & review sessions: word card with phonetics, TTS pronunciation, definitions, examples, phrases; self-rating (Again/Hard/Good) driving an SRS scheduler; forgotten words requeued; session summary.
- Quiz modes: word→meaning, meaning→word, spelling, listening (TTS).
- Grammar learning: grouped list and native Compose detail rendering.
- Wordbook synced from the server (extension-collected words) with status filtering and "learn this word".
- Statistics: streak, longest streak, total learned, mastered, today's data and 7-day bar chart.
- Offline-first: Room cache, pending sync queue, WorkManager periodic sync with exponential backoff, incremental content sync.
- Settings: server URL, daily goal, TTS speed, sync now, logout, about.
- Unit tests for SRS scheduling, stats/goal calculation, sync planning, DTOs, date/version/URL utilities.
- GitHub Actions workflow building debug APK, uploading artifact and creating releases on `android-v*` tags.
