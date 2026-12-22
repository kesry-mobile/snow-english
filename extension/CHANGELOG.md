# Changelog — Browser Extension

All notable changes to the Snow English Chrome extension are documented here.
Format based on [Keep a Changelog](https://keepachangelog.com/); versioning follows [SemVer](https://semver.org/).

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
