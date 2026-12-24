// Package store implements SQLite persistence for the Snow English server.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/kesry-mobile/snow-english/server/internal/model"
	_ "modernc.org/sqlite" // registers the pure-Go "sqlite" driver
)

// Sentinel errors returned by store methods.
var (
	// ErrNotFound is returned when a requested row does not exist (or is not
	// owned by the requesting user).
	ErrNotFound = errors.New("not found")
	// ErrUsernameTaken is returned when a username is already registered.
	ErrUsernameTaken = errors.New("username taken")
	// ErrConflict is returned when a content key (pack+headword or level+title)
	// already exists.
	ErrConflict = errors.New("conflict")
)

// Store wraps the SQLite connection pool.
type Store struct {
	db *sql.DB
}

// Open opens (creating if needed) the SQLite database at path, applies the
// connection pragmas (WAL, foreign keys, busy timeout) and runs migrations.
func Open(path string) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("empty database path")
	}
	dsn := path
	if !strings.HasPrefix(dsn, "file:") {
		dsn = "file:" + dsn
	}
	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	dsn += sep + "_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)"

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	// SQLite allows a single writer; serializing all access on one connection
	// avoids SQLITE_BUSY write-lock contention. Reads share the connection,
	// which is sufficient for the personal-scale workload.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)

	if err := db.PingContext(context.Background()); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}
	s := &Store{db: db}
	if err := s.migrate(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := s.backfillSentenceTextHashes(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the underlying database.
func (s *Store) Close() error { return s.db.Close() }

// DB exposes the underlying *sql.DB (used by tests and maintenance tasks).
func (s *Store) DB() *sql.DB { return s.db }

var schemaStatements = []string{
	`CREATE TABLE IF NOT EXISTS users (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		username TEXT NOT NULL UNIQUE,
		password_hash TEXT NOT NULL,
		display_name TEXT NOT NULL,
		role TEXT NOT NULL DEFAULT 'user',
		status TEXT NOT NULL DEFAULT 'active',
		daily_goal INTEGER NOT NULL DEFAULT 20,
		token_version INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS word_packs (
		code TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		description TEXT NOT NULL,
		level TEXT NOT NULL,
		version TEXT NOT NULL,
		sort_order INTEGER NOT NULL DEFAULT 0,
		visible INTEGER NOT NULL DEFAULT 1,
		updated_at TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS words (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		pack_code TEXT NOT NULL REFERENCES word_packs(code),
		headword TEXT NOT NULL,
		phonetic_uk TEXT NOT NULL DEFAULT '',
		phonetic_us TEXT NOT NULL DEFAULT '',
		part_of_speech TEXT NOT NULL DEFAULT '',
		definitions_json TEXT NOT NULL,
		phrases_json TEXT NOT NULL DEFAULT '[]',
		tags_json TEXT NOT NULL DEFAULT '[]',
		difficulty INTEGER NOT NULL DEFAULT 1,
		audio_url TEXT NOT NULL DEFAULT '',
		version TEXT NOT NULL,
		source TEXT NOT NULL DEFAULT 'seed',
		deleted INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		UNIQUE(pack_code, headword)
	)`,
	`CREATE INDEX IF NOT EXISTS idx_words_pack_id ON words(pack_code, id)`,
	`CREATE TABLE IF NOT EXISTS grammar_points (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		level TEXT NOT NULL,
		title TEXT NOT NULL,
		summary TEXT NOT NULL,
		sections_json TEXT NOT NULL,
		examples_json TEXT NOT NULL,
		tips_json TEXT NOT NULL DEFAULT '[]',
		sort_order INTEGER NOT NULL DEFAULT 0,
		version TEXT NOT NULL,
		source TEXT NOT NULL DEFAULT 'seed',
		deleted INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		UNIQUE(level, title)
	)`,
	`CREATE TABLE IF NOT EXISTS wordbook (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id INTEGER NOT NULL REFERENCES users(id),
		client_id TEXT NOT NULL,
		word TEXT NOT NULL,
		translation TEXT NOT NULL DEFAULT '',
		phonetic TEXT NOT NULL DEFAULT '',
		context TEXT NOT NULL DEFAULT '',
		source_url TEXT NOT NULL DEFAULT '',
		source TEXT NOT NULL DEFAULT 'extension',
		status TEXT NOT NULL DEFAULT 'new',
		snoozed_until TEXT,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		UNIQUE(user_id, client_id)
	)`,
	`CREATE INDEX IF NOT EXISTS idx_wordbook_user_updated ON wordbook(user_id, updated_at)`,
	`CREATE TABLE IF NOT EXISTS word_progress (
		user_id INTEGER NOT NULL REFERENCES users(id),
		word_id INTEGER NOT NULL,
		state TEXT NOT NULL,
		due_at TEXT NOT NULL,
		interval_days REAL NOT NULL DEFAULT 0,
		ease REAL NOT NULL DEFAULT 2.5,
		repetitions INTEGER NOT NULL DEFAULT 0,
		lapses INTEGER NOT NULL DEFAULT 0,
		last_reviewed_at TEXT,
		snoozed_until TEXT,
		updated_at TEXT NOT NULL,
		PRIMARY KEY (user_id, word_id)
	)`,
	`CREATE INDEX IF NOT EXISTS idx_progress_user_due ON word_progress(user_id, due_at)`,
	`CREATE TABLE IF NOT EXISTS checkins (
		user_id INTEGER NOT NULL REFERENCES users(id),
		date TEXT NOT NULL,
		learned_count INTEGER NOT NULL DEFAULT 0,
		reviewed_count INTEGER NOT NULL DEFAULT 0,
		correct_count INTEGER NOT NULL DEFAULT 0,
		wrong_count INTEGER NOT NULL DEFAULT 0,
		duration_sec INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		PRIMARY KEY (user_id, date)
	)`,
	`CREATE TABLE IF NOT EXISTS content_meta (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL,
		updated_at TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS app_settings (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL,
		updated_at TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS word_translations (
		word TEXT PRIMARY KEY,
		translation TEXT NOT NULL,
		phonetic_uk TEXT NOT NULL DEFAULT '',
		phonetic_us TEXT NOT NULL DEFAULT '',
		source TEXT NOT NULL,
		updated_at TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS passages (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id INTEGER NOT NULL REFERENCES users(id),
		client_id TEXT NOT NULL,
		kind TEXT NOT NULL,
		title TEXT NOT NULL DEFAULT '',
		source_url TEXT NOT NULL DEFAULT '',
		translation TEXT NOT NULL DEFAULT '',
		sentence_count INTEGER NOT NULL DEFAULT 0,
		word_count INTEGER NOT NULL DEFAULT 0,
		grammar_count INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		UNIQUE(user_id, client_id)
	)`,
	`CREATE INDEX IF NOT EXISTS idx_passages_user_updated ON passages(user_id, updated_at, id)`,
	`CREATE TABLE IF NOT EXISTS sentences (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		passage_id INTEGER NOT NULL REFERENCES passages(id) ON DELETE CASCADE,
		user_id INTEGER NOT NULL REFERENCES users(id),
		position INTEGER NOT NULL,
		text TEXT NOT NULL,
		translation TEXT NOT NULL DEFAULT '',
		grammar_json TEXT NOT NULL DEFAULT '[]',
		words_json TEXT NOT NULL DEFAULT '[]',
		matched_word_ids_json TEXT NOT NULL DEFAULT '[]',
		text_hash TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS idx_sentences_passage ON sentences(passage_id)`,
	`CREATE INDEX IF NOT EXISTS idx_sentences_user ON sentences(user_id)`,
	`CREATE TABLE IF NOT EXISTS sentence_words (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		sentence_id INTEGER NOT NULL REFERENCES sentences(id) ON DELETE CASCADE,
		user_id INTEGER NOT NULL REFERENCES users(id),
		word TEXT NOT NULL,
		created_at TEXT NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS idx_sentence_words_user_word ON sentence_words(user_id, word)`,
	`CREATE INDEX IF NOT EXISTS idx_sentence_words_sentence ON sentence_words(sentence_id)`,
	`CREATE TABLE IF NOT EXISTS schema_migrations (
		version INTEGER PRIMARY KEY,
		applied_at TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS knowledge_imports (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		title TEXT NOT NULL,
		level TEXT NOT NULL,
		domain TEXT NOT NULL DEFAULT '',
		description TEXT NOT NULL DEFAULT '',
		source_type TEXT NOT NULL,
		source_name TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL DEFAULT 'draft',
		pack_code TEXT NOT NULL DEFAULT '',
		raw_text TEXT NOT NULL DEFAULT '',
		sentence_count INTEGER NOT NULL DEFAULT 0,
		short_count INTEGER NOT NULL DEFAULT 0,
		long_count INTEGER NOT NULL DEFAULT 0,
		hard_count INTEGER NOT NULL DEFAULT 0,
		word_count INTEGER NOT NULL DEFAULT 0,
		skipped_word_count INTEGER NOT NULL DEFAULT 0,
		version TEXT NOT NULL DEFAULT '',
		created_by INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		published_at TEXT NOT NULL DEFAULT ''
	)`,
	`CREATE INDEX IF NOT EXISTS idx_knowledge_imports_status ON knowledge_imports(status, id)`,
	`CREATE TABLE IF NOT EXISTS knowledge_sentences (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		import_id INTEGER NOT NULL REFERENCES knowledge_imports(id) ON DELETE CASCADE,
		position INTEGER NOT NULL,
		text TEXT NOT NULL,
		translation TEXT NOT NULL DEFAULT '',
		kind TEXT NOT NULL,
		word_count INTEGER NOT NULL DEFAULT 0,
		grammar_json TEXT NOT NULL DEFAULT '[]',
		words_json TEXT NOT NULL DEFAULT '[]',
		created_at TEXT NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS idx_knowledge_sentences_import ON knowledge_sentences(import_id, kind, position)`,
	`CREATE TABLE IF NOT EXISTS knowledge_words (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		import_id INTEGER NOT NULL REFERENCES knowledge_imports(id) ON DELETE CASCADE,
		word_id INTEGER NOT NULL,
		headword TEXT NOT NULL,
		frequency INTEGER NOT NULL DEFAULT 0,
		first_sentence TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS idx_knowledge_words_import ON knowledge_words(import_id, frequency DESC, id)`,
}

func (s *Store) migrate(ctx context.Context) error {
	for _, stmt := range schemaStatements {
		if _, err := s.db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}
	// Columns added in later versions for databases created by older schema
	// versions. CREATE TABLE IF NOT EXISTS above already includes them for new
	// databases; these ALTER statements bring existing databases up to date.
	columns := []struct {
		table  string
		column string
		ddl    string
	}{
		{"users", "role", `ALTER TABLE users ADD COLUMN role TEXT NOT NULL DEFAULT 'user'`},
		{"users", "status", `ALTER TABLE users ADD COLUMN status TEXT NOT NULL DEFAULT 'active'`},
		{"users", "token_version", `ALTER TABLE users ADD COLUMN token_version INTEGER NOT NULL DEFAULT 0`},
		{"words", "source", `ALTER TABLE words ADD COLUMN source TEXT NOT NULL DEFAULT 'seed'`},
		{"words", "deleted", `ALTER TABLE words ADD COLUMN deleted INTEGER NOT NULL DEFAULT 0`},
		{"grammar_points", "source", `ALTER TABLE grammar_points ADD COLUMN source TEXT NOT NULL DEFAULT 'seed'`},
		{"grammar_points", "deleted", `ALTER TABLE grammar_points ADD COLUMN deleted INTEGER NOT NULL DEFAULT 0`},
		{"sentences", "text_hash", `ALTER TABLE sentences ADD COLUMN text_hash TEXT NOT NULL DEFAULT ''`},
		{"word_progress", "snoozed_until", `ALTER TABLE word_progress ADD COLUMN snoozed_until TEXT`},
		{"wordbook", "snoozed_until", `ALTER TABLE wordbook ADD COLUMN snoozed_until TEXT`},
		{"word_packs", "visible", `ALTER TABLE word_packs ADD COLUMN visible INTEGER NOT NULL DEFAULT 1`},
	}
	for _, c := range columns {
		exists, err := s.columnExists(ctx, c.table, c.column)
		if err != nil {
			return fmt.Errorf("migrate inspect %s.%s: %w", c.table, c.column, err)
		}
		if exists {
			continue
		}
		if _, err := s.db.ExecContext(ctx, c.ddl); err != nil {
			return fmt.Errorf("migrate add %s.%s: %w", c.table, c.column, err)
		}
	}
	// The text_hash index is created after the ALTER above so it also works on
	// databases created before the column existed.
	if _, err := s.db.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS idx_sentences_user_text_hash ON sentences(user_id, text_hash)`); err != nil {
		return fmt.Errorf("migrate create text_hash index: %w", err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	for _, version := range []int{1, 2, 3, 4, 5, 6} {
		if _, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO schema_migrations(version, applied_at) VALUES(?, ?)`, version, now); err != nil {
			return fmt.Errorf("record migration %d: %w", version, err)
		}
	}
	return nil
}

// backfillSentenceTextHashes fills sentences.text_hash for rows created before
// the column existed. It is idempotent: rows that already have a hash are left
// untouched.
func (s *Store) backfillSentenceTextHashes(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `SELECT id, text FROM sentences WHERE text_hash = ''`)
	if err != nil {
		return fmt.Errorf("select sentences without text_hash: %w", err)
	}
	type pending struct {
		id   int64
		hash string
	}
	var updates []pending
	for rows.Next() {
		var (
			id   int64
			text string
		)
		if err := rows.Scan(&id, &text); err != nil {
			_ = rows.Close()
			return fmt.Errorf("scan sentence without text_hash: %w", err)
		}
		updates = append(updates, pending{id: id, hash: model.TextHash(text)})
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return fmt.Errorf("iterate sentences without text_hash: %w", err)
	}
	_ = rows.Close()
	if len(updates) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin text_hash backfill: %w", err)
	}
	stmt, err := tx.PrepareContext(ctx, `UPDATE sentences SET text_hash = ? WHERE id = ?`)
	if err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("prepare text_hash backfill: %w", err)
	}
	for _, u := range updates {
		if _, err := stmt.ExecContext(ctx, u.hash, u.id); err != nil {
			_ = stmt.Close()
			_ = tx.Rollback()
			return fmt.Errorf("backfill text_hash for sentence %d: %w", u.id, err)
		}
	}
	_ = stmt.Close()
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit text_hash backfill: %w", err)
	}
	return nil
}

// columnExists reports whether table already has the named column. It reads
// PRAGMA table_info and fully drains the rows before returning so the single
// connection is free for the following ALTER statement.
func (s *Store) columnExists(ctx context.Context, table, column string) (bool, error) {
	rows, err := s.db.QueryContext(ctx, `PRAGMA table_info(`+table+`)`)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	found := false
	for rows.Next() {
		var (
			cid     int
			name    string
			ctype   string
			notnull int
			dflt    sql.NullString
			pk      int
		)
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return false, err
		}
		if name == column {
			found = true
		}
	}
	if err := rows.Err(); err != nil {
		return false, err
	}
	return found, nil
}

// isUniqueViolation reports whether err is a SQLite UNIQUE/PRIMARY KEY
// constraint failure.
func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "UNIQUE constraint failed") || strings.Contains(msg, "constraint failed")
}
