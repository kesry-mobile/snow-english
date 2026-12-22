# Changelog — Server

All notable changes to the Snow English server are documented here.
Format based on [Keep a Changelog](https://keepachangelog.com/); versioning follows [SemVer](https://semver.org/).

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
