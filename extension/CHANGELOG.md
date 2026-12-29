# Changelog — Browser Extension

All notable changes to the Snow English Chrome extension are documented here.
Format based on [Keep a Changelog](https://keepachangelog.com/); versioning follows [SemVer](https://semver.org/).

## [0.4.3] - 2026-12-29

### Fixed

- Full-page translation no longer breaks page styles (reported on GitHub, where translated blue blocks were inserted into the action row and the sidebar):
  - Visually hidden text is no longer extracted for translation: screen-reader-only text (`sr-only`, 1×1 px), `display:none`, `visibility:hidden`, `opacity:0`, negative `text-indent` clipping, `hidden` and `aria-hidden` descendants are skipped. Icon buttons and tooltip wrappers whose only text is hidden are no longer translated into visible blocks.
  - Translation blocks are appended inside the translated element instead of being inserted as siblings, so they never become new flex/grid items that wrap or shift a row. Elements that are themselves layout containers (`flex`, `grid`, `inline`, `contents`, …) and short text inside horizontal flex rows (nav bars, button rows) are skipped.
  - The translation nodes use a custom `<snow-trans>` tag, so page rules targeting `div` / `span` do not restyle them; font size is based on the surrounding text (so translations inside headings stay body-sized) and style resets (font style/weight, letter spacing, text transform, decoration) are applied.
  - Translation-only mode falls back to bilingual for blocks containing links, buttons, media or styled inline elements, so links and their styling stay visible and clickable.
  - Elements inside links, summaries, labels and `aria-hidden` regions are not translated on their own.
- Version bumped to 0.4.3.

## [0.4.2] - 2026-12-24

### Fixed

- One invalid queued item can no longer block the whole sync queue. The server rejects an entire batch with HTTP 400 when a single entry is invalid (or when a batch of long articles exceeds the request size limit), and the extension used to resend that same batch forever. A rejected batch is now retried item by item: confirmed items sync normally, items the server rejects on their own are dropped with a console warning, and other errors (401, 5xx, network) still stop and keep the remaining items for the next sync. This applies to both the word queue and the sentence/article queue.
- `sourceUrl` of saved words is capped at 2048 UTF-8 bytes (the server limit), so a very long page URL can no longer make every later sync fail.
- Sentence/article auto-save skips text without any letter or digit (the server cannot analyse it) and keeps the total translation within the server's 20,000-character limit.
- Registration on a server whose registration mode is `approval` now shows "账号已创建，等待管理员审核" instead of the misleading "服务端响应格式异常".
- The About text no longer claims that page content is never uploaded: it now states that saved words and translated sentences/articles are stored on the configured self-hosted server (or kept locally until one is configured).
- Version bumped to 0.4.2 (`manifest.json` / `package.json` / options and popup version labels).

### Added

- "修改密码" in the options page account section (visible when logged in): calls `POST /auth/change-password` and stores the new token the server returns (the old token stops working immediately). A wrong current password shows the server's message.

### Fixed (continued)

- Full-page translation skips visually hidden elements (screen-reader-only text, image-replacement headings, `visibility: hidden`, `opacity: 0`, `aria-hidden="true"`), so their translations are no longer inserted as visible text.
- Translation-only mode keeps the original child nodes in a hidden wrapper inside the element instead of serialising them to HTML; "恢复原文" moves them back, so event listeners registered by page scripts survive (state left by older versions is still restored the old way).
- Every provider request has a 15-second timeout; a hanging provider now falls through to the next one instead of leaving the card on "翻译中…". Caller cancellation still aborts without fallback.
- Circuit breaker for the Bing provider: after 3 consecutive failures (within 30 s) Bing is skipped for 60 s, then one probe is allowed; caller cancellations do not count, timeouts do. Prevents bursts of failing requests on large pages.
- Queued words and sentences/articles record the account that saved them; after switching account or server, items of another account stay in the local queue and are not uploaded to the new one. Unowned items (saved while logged out or by older versions) are still claimed by the account that logs in.
- When a full passage queue forces dropping older unsynced content, a toast now says so instead of only reporting "已暂存".
- The Shadow DOM is closed, so page scripts cannot reach the translate trigger; translation blocks whose original paragraph was removed by the page are cleaned up automatically.
- Removed the unused `activeTab` permission.
- Second review fixes: pending words and passages are de-duplicated per account, so a word saved again under another account is queued instead of being dropped as a duplicate; the hidden-element check only looks at the element itself, so scroll-reveal content (ancestor `opacity: 0`) is still translated; a queued item is only dropped when the 400 response carries the server's JSON error envelope — a proxy or WAF rejecting every request no longer empties the queue.

## [0.4.1] - 2026-12-24

### Fixed

- 整页/段落翻译不再使用单词词典模式：新增 `mode: 'text'` 翻译请求，整页翻译的每个块都按句子/短语翻译（必应 → Chrome → MyMemory），即使块内容只有一个英文单词（如 Overview、Features）也不会返回 `n. 概观；总的看法…` 这类带词性的词典释义。
- 即使设置里显式选择「百度词典」，整页翻译也会改用句子翻译链，避免整页出现词性/多义项；划词翻译和快速翻译仍保留单词词典模式。
- 整页翻译的缓存按实际 provider 存储，旧的词典结果不会命中新的句子翻译；`autoProviderOrder` 支持 `text` 模式并新增单元测试。

### Changed

- 版本提升到 0.4.1（`manifest.json` / `package.json` / 设置页与弹窗版本号）。

## [0.4.0] - 2026-12-24

### Added

- 整页翻译新增「仅译文（保留译文）」显示方式：用译文替换段落原文，只保留译文；原文 HTML 存入 `data-snow-orig-html`，点「恢复原文」可完整还原（v0.4.0）。
- 弹窗整页面板新增「双语对照 / 仅译文」切换（保存到设置 `pageDisplay`），已翻译或翻译中的页面切换时自动恢复并重译；设置页同步新增「整页译文显示方式」下拉框。
- 含图片、媒体或表单控件的段落自动回退为双语对照，避免替换原文时丢失图片/控件。
- `translatePage` 消息支持携带 `display` 覆盖当前设置，`PageState` / `PageProgress` 增加 `display` 字段。
- `settings.test.ts` 覆盖 `pageDisplay` 的默认值与合法性校验。

### Changed

- 弹窗/设置页文案由「整页双语翻译」改为「整页翻译」（同时支持双语对照与仅译文）。
- 强制重新翻译时先中止正在运行的翻译，再整体恢复并重译。
- 版本提升到 0.4.0（`manifest.json` / `package.json` / 设置页与弹窗版本号）。

## [0.3.4] - 2026-12-23

### Fixed

- Translation cache entries are now stored by the **actual provider** instead of an `auto` key. The old `auto` cache could keep returning a Chrome fallback result (“组态”/“和”) even after site permissions were granted, so the auto chain never retried Baidu/Bing.
- Auto mode only trusts the current preferred provider's cache (word: `baiduDict`, sentence: `bing`). If the preferred cache is missing, it requests the preferred provider first; only after that fails does it use fallback provider caches/requests. Explicit provider selection uses that provider's cache.
- Cache hits now return the actual provider (e.g. “百度词典 · 缓存”), and the cache key always belongs to that provider.
- Translation cache keys bumped to `v5`; all older `v1`–`v4` entries (including the stale `auto` “组态”/“和” results) are ignored and cleaned on install/startup.

### Changed

- Version bumped to `0.3.4` in `manifest.json` and `package.json` (no new permissions).

## [0.3.3] - 2026-12-22

### Added

- Baidu dictionary provider (`baiduDict`, label “百度词典”): `GET https://fanyi.baidu.com/sug?kw=<encoded>`, parsing `{errno:0,data:[{k,v}]}`; selects the entry whose `k` exactly matches the query case-insensitively (e.g. `java` → `Java`), otherwise the first entry, and returns the multi-context `v` (e.g. `configuration` → `n. 配置; 布局，构造; [化]（分子中原子的）组态，排列; [物]位形，组态`). Only used for Chinese targets; non-Chinese targets throw `UNSUPPORTED_LANGUAGE`. `errno≠0`, empty data, network errors and non-200 responses throw `ProviderError`.

### Changed

- Auto order: single English word → Chinese uses `baiduDict → bing → chrome` (skips MyMemory); sentences/phrases use `bing → chrome → mymemory` (MyMemory only as the final fallback).
- Removed the Youdao provider entirely (provider id/settings/background provider/file/tests); the extension no longer requests any Youdao domain.
- Translation cache keys bumped to `v4`; old `v3` and earlier entries are ignored and cleaned on install/startup.
- Provider auto label/options updated to “自动（单词：百度词典优先；句子：必应优先）” and the language hint updated accordingly.
- Version bumped to `0.3.3` in `manifest.json` and `package.json` (no new permissions).

## [0.3.2] - 2026-12-22

### Fixed

- Rebuilt the Bing free-translation provider to use the web translator flow: fetch `https://www.bing.com/translator` (follow redirects to e.g. `cn.bing.com`), parse `IG` / `data-iid` / `params_AbusePreventionHelper`, then POST to `{origin}/ttranslatev3?isVertical=1&&IG=<IG>&IID=<IID>` with `fromLang=auto-detect` (or the explicit source), `to`, `text`, `token` and `key`; parse `[{"translations":[{"text":"..."}]}]`.
- Bing page tokens/IG/IID are cached for about 10 minutes; failed/expired translations clear the cache, refetch the page and retry once. Existing chunking/fallback logic is preserved.
- Removed the direct Youdao dictionary provider (`dict.youdao.com` is rejected with 403 for `Origin: chrome-extension://`) and the Youdao translate → dictionary fallback; the auto word chain is now `bing → chrome` (never calls MyMemory), while sentences keep `bing → youdao → mymemory → chrome`.
- Translation cache keys bumped to `v3`; old `v2` entries (including wrong “组态”/“和” results) are ignored and cleaned on install/startup.

### Changed

- Provider auto label/options updated to “自动（单词：必应优先）”; removal of the `youdaoDict` provider from settings and provider ids.
- Version bumped to `0.3.2` in `manifest.json` and `package.json` (no new permissions).

## [0.3.1] - 2026-12-22

### Added

- Youdao dictionary source (`youdaoDict`): `GET https://dict.youdao.com/jsonapi?q=<word>`, parsing `ec.word[0].trs[].tr[].l.i[]` into definitions (e.g. `configuration` → `n. 布局，构造；配置`) and extracting `ukphone`/`usphone`.
- Auto provider order for a single English word translated into Chinese: `youdaoDict → bing → chrome`, skipping MyMemory; sentences/long text keep `bing → youdao (translate with dictionary fallback) → mymemory → chrome`.

### Changed

- Youdao translate source now falls back to the Youdao dictionary when the fanyi endpoint fails or returns an empty result.
- MyMemory results are filtered: empty/unchanged text (`source === translation`) and known MyMemory warning/error messages are rejected so the chain can fall back to another provider.
- Translation cache keys now use a `v2` version prefix; legacy `translateCache` entries (v1) are ignored and cleaned on extension install/startup, so the old wrong `configuration` → `和` cache entry is no longer used.
- Version bumped to `0.3.1` in `manifest.json` and `package.json` (no new permissions).

## [0.3.0] - 2026-12-22

### Added

- Auto-save translated content (v0.3.0):
  - selection translation success automatically saves a `kind=sentence` passage (words, phrases and sentences are all saved);
  - popup quick translation results also auto-save as a `kind=sentence` passage (with an empty `sourceUrl`);
  - full-page translation completion, or stopping with translated blocks, automatically saves the translated blocks as a `kind=article` passage;
  - deterministic auto-save `clientId`: `auto-` + first 40 hex chars of `sha256(kind|normalizedSourceUrl|normalizedText)`, so repeated translations do not create duplicate records;
  - when the server is not configured (empty or the default placeholder `https://api.snow-english.example`), the user is not logged in, or the network fails, content is only written to the local `passageQueue` and synced later by `syncNow`/alarms;
  - popup shows the page auto-save status and pending sentence/article counts.

### Changed

- Removed the manual "保存句子", "保存整篇", "加入单词本" and popup quick-save buttons; the translation card now keeps only copy / speak / close plus the auto-save status ("已自动保存" / "已暂存，稍后同步").
- Removed the obsolete "自动保存单个单词" setting (the server now collects words from saved passages); the context-menu word save remains as an optional supplement.
- `syncNow` skips network requests while the server is unconfigured, keeping local queues intact.
- Version bumped to `0.3.0` in `manifest.json` and `package.json` (no new permissions).

## [0.2.0] - 2026-12-22

### Added

- Save whole sentences and full-page articles for server-side analysis:
  - selection translation card adds a "保存句子" button (for multi-word / sentence selections) that saves `kind=sentence` with `segments`, `sourceUrl` and `collectWords=true`;
  - popup adds a "保存整篇" button after full-page translation; it collects translated blocks from the content script and saves them as `kind=article`;
  - new offline `passageQueue` in `chrome.storage.local` (idempotent `clientId`, content dedupe, batch ≤20 per sync, 401 keeps the queue, retried by the next sync/alarm);
  - `syncNow` and periodic alarms now sync both `wordQueue` and `passageQueue` via `POST /api/v1/passages/sync`;
  - popup/options show pending sentence/article counts; saving displays the server analysis summary (sentences / words / grammar points / collected words);
  - unit tests for passage payload normalization, passage queue, analysis summaries and API response parsing.

### Changed

- Version bumped to `0.2.0` in `manifest.json` and `package.json` (no new permissions).

## [0.1.1] - 2026-12-22

### Added

- Update check and update button in both the popup and the options page:
  - checks the latest stable extension release from GitHub Releases (`extension-v*` tags, SemVer comparison, `.zip` asset preferred);
  - calls `chrome.runtime.requestUpdateCheck()` for store installs and falls back to GitHub when it is unavailable, throttled or errors (e.g. unpacked extensions);
  - records the pending version from `chrome.runtime.onUpdateAvailable`;
  - "Update" reloads the extension when a store update is available, otherwise opens the release download page.
- Options page notes that updating keeps `chrome.storage.local` data (settings, login state, pending word queue) and documents the unpacked update steps (extract over the current folder, reload on `chrome://extensions`, do not remove the extension).
- Unit tests for SemVer comparison, GitHub release parsing, store update check fallback and apply-update decisions.

### Changed

- Version bumped to `0.1.1` in `manifest.json` and `package.json`.

## [0.1.0] - 2026-12-22

### Added

- Chrome Manifest V3 extension (TypeScript + esbuild + vitest).
- Selection translation: floating button near selection, translation card with copy, speak, save-to-wordbook and close; Esc/click-outside dismissal; Shadow DOM style isolation.
- Context menus: translate selection, add selection to wordbook, translate page.
- Full-page bilingual translation: block-level translation with concurrency 3, `below` and `inline` styles, progress reporting, stop, restore original, re-translate.
- Free translation providers with automatic fallback: Bing (edge auth), Youdao, MyMemory, Chrome built-in Translator API (138+, optional); result cache (500 entries, 7-day TTL).
- Wordbook queue in `chrome.storage.local` with dedup and 2000-item cap; immediate sync when logged in; periodic sync via `chrome.alarms`; manual sync; 401 handling.
- Popup: login status, server reachability, pending count, quick translate, page translation toggle/progress, sync button, settings link.
- Options page: server URL, login/register/logout, test connection, target language, provider, bilingual style, sync interval, auto-save, selection button.
- Pure-Node PNG icon generator (no external image dependencies).
- Unit tests for queue, translation fallback/cache, providers and API client.
- GitHub Actions workflow: typecheck, tests, build, zip artifact and release on `extension-v*` tags.
