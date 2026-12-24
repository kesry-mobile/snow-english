# Changelog — Server

All notable changes to the Snow English server are documented here.
Format based on [Keep a Changelog](https://keepachangelog.com/); versioning follows [SemVer](https://semver.org/).

## [0.5.1] - 2026-12-24

### Fixed

- Admin edits now reach clients that already downloaded the content. Creating, updating (also when moving the word to another pack), restoring or deleting a word in the admin UI advances the `version` of the affected word pack(s), and creating, updating, restoring or deleting a grammar point advances `grammarVersion` in `GET /content/manifest`. Android re-downloads a pack or refreshes the grammar list only when these differ from the versions it stored, so before this fix such edits never appeared on the phone. The new versions are UTC timestamps that always move forward, so two edits within the same second still produce different versions.
- The seed importer no longer resets every pack version and `grammar_version` to the embedded content version on each start. They are reset only when the embedded content version changes (recorded in `content_meta.seed_content_version`); seed rows rewritten without a version change now advance the versions of the packs they belong to.
- One-time repair when upgrading: on the first start with this release, packs that hold admin-managed or admin-deleted words and, when it holds admin changes, the grammar set receive a fresh version, so edits made before this release are finally downloaded by clients.
- Changing a password now signs the user out everywhere. Tokens carry the account's `token_version`; an admin password reset and the new self-service `POST /auth/change-password` advance it, so every token issued before the change is rejected. Tokens issued by earlier releases keep working until the account's password changes. `change-password` verifies the current password (a wrong one is `400 INVALID_CURRENT_PASSWORD`, not 401) and returns a fresh token.
- Streaks and daily statistics follow the client's calendar: the optional `X-Timezone-Offset` request header (minutes east of UTC) is used to derive "today" for `POST /checkins`, `GET /checkins`, `GET /stats/summary` and `GET /me`. A check-in made between 00:00 and 08:00 local time in UTC+8 is no longer ignored as a "future" date.
- Words of unpublished knowledge imports are no longer readable through `GET /words/{id}` and are not matched by `GET /priority`; they become visible when the import is published.
- Admin mutations of accounts are serialised, so two concurrent demotions or deletions can no longer leave the server without an active administrator.
- PDF uploads with more than 2000 pages are rejected before text extraction.
- The login/register rate limit keys IPv6 clients on their /64 prefix, so rotating interface identifiers no longer bypasses it (link-local addresses and IPv4 are keyed per address).
- The enrichment worker performs at most `SNOW_ENRICH_RATE` dictionary lookups per hour (default 600, 0 = unlimited), bounding the third-party requests that word collection can trigger.
- A startup warning (never a failure) is logged when `SNOW_JWT_SECRET` is shorter than 32 bytes or still the documented placeholder.
- Second review fixes: the admin UI returns to the login screen with a clear message when an administrator resets their own password (the old token stops working immediately); CORS allows the `X-Timezone-Offset` header; the access log keeps the full IPv6 peer address while only the rate limiter keys on the /64 prefix.
- `server/VERSION` bumped to `0.5.1`.

## [0.5.0] - 2026-12-24

### Added

- Knowledge import (v0.5.0): admins can create an import from a `.pdf`, `.docx`, `.txt`/`.md` upload (multipart, ≤10 MiB) or pasted text (≤200,000 characters) with a title, level (`primary`/`junior`/`senior`/`college`/`cet4`/`domain`), optional domain and description.
- Text extraction (`internal/importer`): plain text/Markdown cleanup, DOCX paragraph extraction via `archive/zip` + `encoding/xml`, and text-based PDF extraction via a vendored pure-Go PDF reader (`internal/pdf`, BSD-licensed, from rsc.io/pdf / dslipak/pdf); `.doc` is rejected with a clear message and image-only PDFs report that no text was extracted.
- Sentence analysis: the import is split into sentences, classified as `short` (≤8 words), `long` (9–20 words) or `hard` (>20 words, ≥3 grammar hits, or ≥14 words with a clause), and each sentence stores its word count, grammar hits and content words. Word frequencies and first-occurrence sentences are tracked per import.
- Word definitions: each extracted word reuses an existing `words` entry when available, then the `word_translations` cache, then Youdao/MyMemory lookups (4 concurrent, 45 s overall budget, cached on success); words still without a definition are skipped and counted in `skippedWordCount`.
- Import model: new `knowledge_imports`, `knowledge_sentences` and `knowledge_words` tables; each import owns a hidden word pack `knowledge-<id>` (`word_packs.visible = 0`) whose words are admin-sourced. Publishing flips the pack visible and records `publishedAt`; unpublishing hides it; deleting removes the import, its sentences, word links, pack, words and related `word_progress`.
- Admin API: `POST /admin/imports` (multipart), `GET /admin/imports`, `GET /admin/imports/{id}`, `GET /admin/imports/{id}/sentences`, `GET /admin/imports/{id}/words`, `POST /admin/imports/{id}/publish`, `POST /admin/imports/{id}/unpublish`, `DELETE /admin/imports/{id}`.
- Public API: `GET /knowledge` and `GET /knowledge/{id}/sentences` expose only published imports; words are downloaded through the existing `GET /packs/{code}/words`.
- Admin UI: new 知识导入 tab for uploading/pasting material, reviewing sentence/word analysis, and publishing/unpublishing/deleting imports.
- Unit tests for the importer, sentence classification/word frequencies, knowledge store lifecycle and admin/public handlers.

### Changed

- `word_packs` gains `visible` (default 1); public `GET /content/manifest` and `GET /packs/{code}/words` only expose visible packs, while admin endpoints still see all.
- Request body limit for `/api/v1/admin/imports` is raised to 12 MiB (other endpoints stay at 1 MiB).
- `server/VERSION` bumped to `0.5.0`.

## [0.4.0] - 2026-12-22

### Added

- First-start admin bootstrap: when no `role=admin` account exists, `SNOW_ADMIN_USERNAME` + `SNOW_ADMIN_PASSWORD` still create (or promote) that account with only the username logged; when they are not configured, a default `admin` account is created with a random 24-character URL-safe password (`crypto/rand`) and the credentials are printed once to stdout (`首次启动已创建管理员账号 username=admin password=...`). Later starts never reset the password or print it; when a non-admin account named `admin` already exists it is promoted and receives the generated password so the printed credentials work.
- Word translation enrichment: new `word_translations` cache table (schema migration version 5) and new `internal/dict` package that looks words up through the Youdao jsonapi endpoint (`ec.word[0].trs[].tr[].l.i[]` joined into the translation, `ec.word[0].ukphone` / `usphone` as phonetics) with MyMemory (`langpair=en|zh-CN`) as the fallback.
- Background enrichment worker (`internal/enrich`): de-duplicated queue, 2 concurrent lookups, graceful shutdown, injectable lookup for tests. It runs on startup (backfill of wordbook words with an empty translation), and `POST /passages/sync` enqueues the passage's words that still have an empty wordbook translation after auto-collection. Enqueueing only touches the database, so sync responses never wait for a dictionary lookup.
- Successful lookups are cached in `word_translations` and fill the empty `wordbook.translation` / `wordbook.phonetic` fields of every matching row (case-insensitive, phonetics formatted as `/.../`, UK phone preferred then US phone); non-empty fields are never overwritten. Failures are only logged and retried on the next startup or the next enqueue.
- `SNOW_ENRICH` (default `true`) enables or disables the enrichment worker.

### Changed

- `SNOW_ADMIN_USERNAME` / `SNOW_ADMIN_PASSWORD` are now optional overrides for the first-start admin; when both are unset a random-password `admin` account is created instead.
- `server/VERSION` bumped to `0.4.0`.

## [0.3.0] - 2026-12-22

### Added

- User roles and account status: `users.role` (`user` / `admin`, default `user`) and `users.status` (`active` / `pending` / `disabled`, default `active`). Login, registration and `GET /me` responses now include `role` and `status`.
- Per-request account validation: the auth middleware loads the user by JWT `user_id` and rejects unknown (401), pending (`403 ACCOUNT_PENDING`) and disabled (`403 ACCOUNT_DISABLED`) accounts immediately, invalidating existing tokens.
- Registration modes stored in the new `app_settings` table (`registration_mode`): `open` (default), `approval` (new users are `pending`; `201 {pending: true, user}`, no token) and `closed` (`403 REGISTRATION_CLOSED`). Login returns `403 ACCOUNT_PENDING` / `403 ACCOUNT_DISABLED` for non-active accounts.
- Admin bootstrap: `SNOW_ADMIN_USERNAME` + `SNOW_ADMIN_PASSWORD` create an `admin`/`active` account, or promote an existing account with that username without resetting its password (only the username is logged).
- `SNOW_REGISTRATION_MODE` (`open` / `approval` / `closed`, default `open`) seeds `app_settings.registration_mode` only when the setting does not exist yet.
- Admin API under `/api/v1/admin/*` (admin JWT required, normal users get `403 FORBIDDEN`):
  - `GET /overview`, `GET/PATCH /settings`;
  - `GET/POST /users`, `PATCH/DELETE /users/{id}` with per-user stats, password reset, last-active-admin and self protection, and transactional cascade deletion of all user data;
  - `GET /passages`, `DELETE /passages/{id}`, `GET /wordbook`, `DELETE /wordbook/{id}` for all users with `userId`/`kind`/`q` filters and cursor pagination;
  - `GET /packs`, `GET/POST /words`, `PUT/DELETE /words/{id}`, `GET/POST /grammar`, `PUT/DELETE /grammar/{id}`.
- Content management columns: `words.source` / `grammar_points.source` (`seed` / `admin`, default `seed`) and `words.deleted` / `grammar_points.deleted` (soft delete, default 0). Public content endpoints (`/packs/{code}/words`, `/words/{id}`, `/grammar`, `/grammar/{id}`, manifests and example word matching) ignore soft-deleted rows. Admin creates/edits set `source=admin`, `deleted=0` and the current content version; soft-deleted rows with the same key are restored, and deleting a word removes its `word_progress` rows.
- Seed import protection: rows with `source=admin` are never overwritten and soft-deleted seed rows are not restored by a reseed.
- Embedded admin web UI served by the server: `GET /` and `GET /admin` redirect to `/admin/`, `GET /admin/` serves the embedded `admin_assets/index.html`, and `GET /admin/assets/*` serves the embedded CSS/JS (no external CDN).
- Schema migration version 3: `app_settings` table plus the new `users`, `words` and `grammar_points` columns (existing databases are upgraded with idempotent `ALTER TABLE`).
- Repetition statistics: `sentences.text_hash` (SHA-256 of the normalized sentence text) with the `(user_id, text_hash)` index, backfilled for existing rows at startup.
- `GET /api/v1/priority?limit=` (default 20, max 50) returning the current user's most repeated `words` (with `wordId`, `wordbookId`, `translation`, `phonetic`, `partOfSpeech`, `occurrences`, `sentenceCount`, `lastSeenAt`) and `sentences` (with `occurrences`, `grammar`, `lastSeenAt`), ordered by occurrences then last seen; mastered/snoozed words and words whose progress is not due yet are excluded, sentences are not filtered.
- "Remembered" snooze support: `word_progress.snoozed_until` and `wordbook.snoozed_until` (schema migration version 4). `POST /progress/sync` and `GET /progress` accept and return `snoozedUntil`; `PATCH /wordbook/{id}` accepts an optional `snoozedUntil` (RFC3339 or `null`) and the wordbook responses include it.
- `GET /api/v1/wordbook` items now include `frequency` (number of the user's sentences containing the word) and `snoozedUntil`; `GET /api/v1/examples` items include `occurrences` and are ordered by repetition count first, then newest first.

### Changed

- CORS preflight now also allows `PUT` and `DELETE`.
- `server/VERSION` bumped to `0.3.0`.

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
