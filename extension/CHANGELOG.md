# Changelog — Browser Extension

All notable changes to the Snow English Chrome extension are documented here.
Format based on [Keep a Changelog](https://keepachangelog.com/); versioning follows [SemVer](https://semver.org/).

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
