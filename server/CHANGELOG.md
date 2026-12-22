# Changelog — Server

All notable changes to the Snow English server are documented here.
Format based on [Keep a Changelog](https://keepachangelog.com/); versioning follows [SemVer](https://semver.org/).

## [0.2.0] - 2026-12-22

### Added

- Offline sentence/article analysis (`internal/analyze`): sentence splitting with abbreviation, decimal, initial and quote handling; word extraction with stopwords, contraction/possessive handling and irregular/regular lemmatization; 17 rule-based grammar detectors (tenses, passive voice, modals, clauses, infinitive, gerund, comparatives, there-be, question, exclamation).
- New endpoints:
  - `POST /api/v1/passages/sync` — batch sync (≤ 20 items) of saved sentences/articles; accepts `segments` or `text` + `translation`; idempotent on `(user_id, client_id)`; returns per-sentence analysis (`grammar`, `words`, `matchedWordIds`).
  - `GET /api/v1/passages` — list saved passages (newest first, `kind` filter, cursor pagination, preview).
  - `GET /api/v1/passages/{id}` — full analysis of one passage.
  - `GET /api/v1/examples?word=&limit=` — saved example sentences containing a word (case-insensitive, lemmatized match, newest first).
- New SQLite tables `passages`, `sentences`, `sentence_words` with indexes (schema migration version 2).
- Optional automatic wordbook collection (`collectWords`, default `true`): up to 100 unique content words per passage, skipping words already saved (case-insensitive), inserted with `client_id = "auto:<lemma>"`, `source = "extension"`, the first containing sentence as `context` and the dictionary definition as `translation` when matched.
- Unit tests for the analysis package; store and HTTP integration tests for passages, examples and auto-collection.

### Changed

- `server/VERSION` bumped to `0.2.0`.
- Test helper version constant updated to `0.2.0`.

## [0.1.0] - 2026-12-22

### Added

- JWT authentication (register/login/me) with bcrypt password hashing and rate limiting.
- Content distribution: word packs (primary, junior, senior, CET-4, phrases) and grammar points with cursor pagination and `since` incremental sync.
- Wordbook sync API (`POST /api/v1/wordbook/sync`) with idempotency on `(user_id, client_id)`, list and status update.
- Learning progress sync (`POST /api/v1/progress/sync`) with upsert semantics.
- Daily check-in and statistics (`/checkins`, `/stats/summary`) including streaks and last-7-days.
- Embedded seed content: 50 primary, 52 junior, 52 senior, 100 CET-4 words, 58 phrases, 28 grammar points.
- Static single binary (`CGO_ENABLED=0`), SQLite (pure Go driver) with WAL, multi-stage Docker image (scratch, non-root) for amd64/arm64.
- Health and version endpoints; CORS, request size limit, structured logs, graceful shutdown.
- Unit and integration tests; GitHub Actions workflow with GHCR publish and optional Docker Hub publish.
