# Changelog — Android

All notable changes to the Snow English Android app are documented here.
Format based on [Keep a Changelog](https://keepachangelog.com/); versioning follows [SemVer](https://semver.org/).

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
