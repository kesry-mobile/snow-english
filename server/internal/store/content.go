package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/kesry-mobile/snow-english/server/internal/model"
)

const wordColumns = `id, pack_code, headword, COALESCE(phonetic_uk, ''), COALESCE(phonetic_us, ''), COALESCE(part_of_speech, ''), definitions_json, phrases_json, tags_json, difficulty, COALESCE(audio_url, ''), version, updated_at, COALESCE(source, 'seed'), COALESCE(deleted, 0)`

const packColumns = `code, name, description, level, version, sort_order, updated_at, COALESCE(visible, 1)`

func encodeJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil || string(b) == "null" {
		return "[]"
	}
	return string(b)
}

func decodeJSON[T any](raw string, fallback T) T {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "null" {
		return fallback
	}
	var v T
	if err := json.Unmarshal([]byte(trimmed), &v); err != nil {
		return fallback
	}
	return v
}

func nonNilSlice[T any](in []T) []T {
	if in == nil {
		return []T{}
	}
	return in
}

func scanWord(sc interface{ Scan(...any) error }) (model.Word, error) {
	var (
		w                      model.Word
		defs, phrases, tagsRaw string
		deleted                int
	)
	err := sc.Scan(&w.ID, &w.PackCode, &w.Headword, &w.PhoneticUk, &w.PhoneticUs, &w.PartOfSpeech,
		&defs, &phrases, &tagsRaw, &w.Difficulty, &w.AudioURL, &w.Version, &w.UpdatedAt, &w.Source, &deleted)
	if err != nil {
		return model.Word{}, err
	}
	w.Deleted = deleted != 0
	w.Definitions = decodeJSON(defs, []model.Definition{})
	w.Phrases = decodeJSON(phrases, []model.Phrase{})
	w.Tags = decodeJSON(tagsRaw, []string{})
	return w, nil
}

// ListPacks returns the publicly visible word packs (visible = 1) ordered by
// sort_order with their word counts. Imported knowledge packs stay hidden until
// they are published.
func (s *Store) ListPacks(ctx context.Context) ([]model.WordPack, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT p.code, p.name, p.description, p.level, p.version, p.sort_order, p.updated_at, COALESCE(p.visible, 1),
			(SELECT COUNT(*) FROM words w WHERE w.pack_code = p.code AND w.deleted = 0)
		FROM word_packs p WHERE COALESCE(p.visible, 1) = 1 ORDER BY p.sort_order ASC, p.code ASC`)
	if err != nil {
		return nil, fmt.Errorf("list packs: %w", err)
	}
	defer rows.Close()
	packs := []model.WordPack{}
	for rows.Next() {
		var p model.WordPack
		if err := rows.Scan(&p.Code, &p.Name, &p.Description, &p.Level, &p.Version, &p.SortOrder, &p.UpdatedAt, &p.Visible, &p.WordCount); err != nil {
			return nil, fmt.Errorf("scan pack: %w", err)
		}
		packs = append(packs, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate packs: %w", err)
	}
	return packs, nil
}

// GetPack returns a single pack, including hidden (visible = 0) packs. Callers
// exposing packs publicly must check Visible.
func (s *Store) GetPack(ctx context.Context, code string) (model.WordPack, error) {
	var p model.WordPack
	err := s.db.QueryRowContext(ctx,
		`SELECT `+packColumns+` FROM word_packs WHERE code = ?`, code).
		Scan(&p.Code, &p.Name, &p.Description, &p.Level, &p.Version, &p.SortOrder, &p.UpdatedAt, &p.Visible)
	if errors.Is(err, sql.ErrNoRows) {
		return model.WordPack{}, ErrNotFound
	}
	if err != nil {
		return model.WordPack{}, fmt.Errorf("select pack: %w", err)
	}
	return p, nil
}

// PackExists reports whether a pack with the given code exists.
func (s *Store) PackExists(ctx context.Context, code string) (bool, error) {
	var one int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM word_packs WHERE code = ?`, code).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check pack: %w", err)
	}
	return true, nil
}

// UpsertPack inserts or updates a seed pack. Seed packs are always visible
// (visible = 1); an existing hidden pack with the same code is made visible
// again. Used by the seed importer.
func (s *Store) UpsertPack(ctx context.Context, p model.WordPack) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO word_packs(code, name, description, level, version, sort_order, visible, updated_at)
		VALUES(?, ?, ?, ?, ?, ?, 1, ?)
		ON CONFLICT(code) DO UPDATE SET
			name = excluded.name,
			description = excluded.description,
			level = excluded.level,
			version = excluded.version,
			sort_order = excluded.sort_order,
			visible = 1,
			updated_at = excluded.updated_at`,
		p.Code, p.Name, p.Description, p.Level, p.Version, p.SortOrder, p.UpdatedAt)
	if err != nil {
		return fmt.Errorf("upsert pack %s: %w", p.Code, err)
	}
	return nil
}

// UpsertWord inserts a seed word or updates it when (pack_code, headword)
// already exists. created_at is preserved on update. Rows created or edited in
// the admin UI (source = 'admin') are never overwritten, and soft-deleted seed
// rows (deleted = 1) are not restored.
func (s *Store) UpsertWord(ctx context.Context, w model.Word) error {
	updatedAt := w.UpdatedAt
	if updatedAt == "" {
		updatedAt = model.Now()
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO words(pack_code, headword, phonetic_uk, phonetic_us, part_of_speech, definitions_json, phrases_json, tags_json, difficulty, audio_url, version, source, deleted, created_at, updated_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'seed', 0, ?, ?)
		ON CONFLICT(pack_code, headword) DO UPDATE SET
			phonetic_uk = excluded.phonetic_uk,
			phonetic_us = excluded.phonetic_us,
			part_of_speech = excluded.part_of_speech,
			definitions_json = excluded.definitions_json,
			phrases_json = excluded.phrases_json,
			tags_json = excluded.tags_json,
			difficulty = excluded.difficulty,
			audio_url = excluded.audio_url,
			version = excluded.version,
			updated_at = excluded.updated_at
		WHERE source <> 'admin' AND deleted = 0`,
		w.PackCode, w.Headword, w.PhoneticUk, w.PhoneticUs, w.PartOfSpeech,
		encodeJSON(nonNilSlice(w.Definitions)), encodeJSON(nonNilSlice(w.Phrases)), encodeJSON(nonNilSlice(w.Tags)),
		clampDifficulty(w.Difficulty), w.AudioURL, w.Version, updatedAt, updatedAt)
	if err != nil {
		return fmt.Errorf("upsert word %s/%s: %w", w.PackCode, w.Headword, err)
	}
	return nil
}

func clampDifficulty(d int) int {
	if d < 1 {
		return 1
	}
	if d > 5 {
		return 5
	}
	return d
}

// ListWords returns visible (not soft-deleted) words of a pack ordered by id,
// optionally filtered to updated_at > since and id > afterID. It returns the
// page and whether more rows exist.
func (s *Store) ListWords(ctx context.Context, packCode string, since *string, afterID int64, limit int) ([]model.Word, bool, error) {
	q := `SELECT ` + wordColumns + ` FROM words WHERE pack_code = ? AND deleted = 0`
	args := []any{packCode}
	if since != nil {
		q += ` AND updated_at > ?`
		args = append(args, *since)
	}
	if afterID > 0 {
		q += ` AND id > ?`
		args = append(args, afterID)
	}
	q += ` ORDER BY id ASC LIMIT ?`
	args = append(args, limit+1)

	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, false, fmt.Errorf("list words: %w", err)
	}
	defer rows.Close()
	words := []model.Word{}
	for rows.Next() {
		w, err := scanWord(rows)
		if err != nil {
			return nil, false, fmt.Errorf("scan word: %w", err)
		}
		words = append(words, w)
	}
	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("iterate words: %w", err)
	}
	hasMore := false
	if len(words) > limit {
		hasMore = true
		words = words[:limit]
	}
	return words, hasMore, nil
}

// WordsByPack returns every word of a pack keyed by headword, including
// soft-deleted and admin-managed rows. Used by the seed importer to detect
// unchanged rows and to leave admin/deleted rows alone.
func (s *Store) WordsByPack(ctx context.Context, packCode string) (map[string]model.Word, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+wordColumns+` FROM words WHERE pack_code = ? ORDER BY id ASC`, packCode)
	if err != nil {
		return nil, fmt.Errorf("load words: %w", err)
	}
	defer rows.Close()
	out := map[string]model.Word{}
	for rows.Next() {
		w, err := scanWord(rows)
		if err != nil {
			return nil, fmt.Errorf("scan word: %w", err)
		}
		out[w.Headword] = w
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate words: %w", err)
	}
	return out, nil
}

// visiblePackFilter restricts a words query to rows whose pack is visible:
// it keeps words of published packs and drops words of hidden packs (draft
// knowledge imports) as well as words whose pack row no longer exists.
const visiblePackFilter = ` AND pack_code IN (SELECT code FROM word_packs WHERE COALESCE(visible, 1) = 1)`

// GetWord returns a visible (not soft-deleted) word by id. Words of hidden
// packs (unpublished knowledge imports) are not returned, matching
// GET /packs/{code}/words; the admin UI reads them with GetAdminWord.
func (s *Store) GetWord(ctx context.Context, id int64) (model.Word, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+wordColumns+` FROM words WHERE id = ? AND deleted = 0`+visiblePackFilter, id)
	w, err := scanWord(row)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Word{}, ErrNotFound
	}
	if err != nil {
		return model.Word{}, fmt.Errorf("select word: %w", err)
	}
	return w, nil
}

// CountWords returns the number of visible (not soft-deleted) words.
func (s *Store) CountWords(ctx context.Context) (int, error) {
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM words WHERE deleted = 0`).Scan(&n); err != nil {
		return 0, fmt.Errorf("count words: %w", err)
	}
	return n, nil
}

const grammarDetailColumns = `id, level, title, summary, sections_json, examples_json, tips_json, sort_order, version, updated_at, COALESCE(source, 'seed'), COALESCE(deleted, 0)`

func scanGrammarPoint(sc interface{ Scan(...any) error }) (model.GrammarPoint, error) {
	var (
		g                        model.GrammarPoint
		sections, examples, tips string
		deleted                  int
	)
	err := sc.Scan(&g.ID, &g.Level, &g.Title, &g.Summary, &sections, &examples, &tips, &g.SortOrder, &g.Version, &g.UpdatedAt, &g.Source, &deleted)
	if err != nil {
		return model.GrammarPoint{}, err
	}
	g.Deleted = deleted != 0
	g.Sections = decodeJSON(sections, []model.GrammarSection{})
	g.Examples = decodeJSON(examples, []model.GrammarExample{})
	g.Tips = decodeJSON(tips, []string{})
	return g, nil
}

// UpsertGrammarPoint inserts a seed grammar point or updates it when
// (level, title) already exists. created_at is preserved on update. Admin
// rows (source = 'admin') are never overwritten and soft-deleted seed rows
// (deleted = 1) are not restored.
func (s *Store) UpsertGrammarPoint(ctx context.Context, g model.GrammarPoint) error {
	updatedAt := g.UpdatedAt
	if updatedAt == "" {
		updatedAt = model.Now()
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO grammar_points(level, title, summary, sections_json, examples_json, tips_json, sort_order, version, source, deleted, created_at, updated_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, 'seed', 0, ?, ?)
		ON CONFLICT(level, title) DO UPDATE SET
			summary = excluded.summary,
			sections_json = excluded.sections_json,
			examples_json = excluded.examples_json,
			tips_json = excluded.tips_json,
			sort_order = excluded.sort_order,
			version = excluded.version,
			updated_at = excluded.updated_at
		WHERE source <> 'admin' AND deleted = 0`,
		g.Level, g.Title, g.Summary, encodeJSON(nonNilSlice(g.Sections)), encodeJSON(nonNilSlice(g.Examples)),
		encodeJSON(nonNilSlice(g.Tips)), g.SortOrder, g.Version, updatedAt, updatedAt)
	if err != nil {
		return fmt.Errorf("upsert grammar %s/%s: %w", g.Level, g.Title, err)
	}
	return nil
}

// ListGrammar returns visible (not soft-deleted) grammar summaries ordered by
// id, optionally filtered by level, updated_at > since and id > afterID.
func (s *Store) ListGrammar(ctx context.Context, level string, since *string, afterID int64, limit int) ([]model.GrammarSummary, bool, error) {
	q := `SELECT id, level, title, summary, updated_at FROM grammar_points WHERE deleted = 0`
	args := []any{}
	if level != "" {
		q += ` AND level = ?`
		args = append(args, level)
	}
	if since != nil {
		q += ` AND updated_at > ?`
		args = append(args, *since)
	}
	if afterID > 0 {
		q += ` AND id > ?`
		args = append(args, afterID)
	}
	q += ` ORDER BY id ASC LIMIT ?`
	args = append(args, limit+1)

	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, false, fmt.Errorf("list grammar: %w", err)
	}
	defer rows.Close()
	items := []model.GrammarSummary{}
	for rows.Next() {
		var g model.GrammarSummary
		if err := rows.Scan(&g.ID, &g.Level, &g.Title, &g.Summary, &g.UpdatedAt); err != nil {
			return nil, false, fmt.Errorf("scan grammar: %w", err)
		}
		items = append(items, g)
	}
	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("iterate grammar: %w", err)
	}
	hasMore := false
	if len(items) > limit {
		hasMore = true
		items = items[:limit]
	}
	return items, hasMore, nil
}

// GetGrammar returns a visible (not soft-deleted) grammar point by id.
func (s *Store) GetGrammar(ctx context.Context, id int64) (model.GrammarPoint, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+grammarDetailColumns+` FROM grammar_points WHERE id = ? AND deleted = 0`, id)
	g, err := scanGrammarPoint(row)
	if errors.Is(err, sql.ErrNoRows) {
		return model.GrammarPoint{}, ErrNotFound
	}
	if err != nil {
		return model.GrammarPoint{}, fmt.Errorf("select grammar: %w", err)
	}
	return g, nil
}

// AllGrammar returns every grammar point keyed by "level\x00title", including
// soft-deleted and admin-managed rows. Used by the seed importer.
func (s *Store) AllGrammar(ctx context.Context) (map[string]model.GrammarPoint, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+grammarDetailColumns+` FROM grammar_points ORDER BY id ASC`)
	if err != nil {
		return nil, fmt.Errorf("load grammar: %w", err)
	}
	defer rows.Close()
	out := map[string]model.GrammarPoint{}
	for rows.Next() {
		g, err := scanGrammarPoint(rows)
		if err != nil {
			return nil, fmt.Errorf("scan grammar: %w", err)
		}
		out[g.Level+"\x00"+g.Title] = g
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate grammar: %w", err)
	}
	return out, nil
}

// CountGrammar returns the number of visible (not soft-deleted) grammar points.
func (s *Store) CountGrammar(ctx context.Context) (int, error) {
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM grammar_points WHERE deleted = 0`).Scan(&n); err != nil {
		return 0, fmt.Errorf("count grammar: %w", err)
	}
	return n, nil
}

// GetContentMeta returns a content_meta value, or ErrNotFound.
func (s *Store) GetContentMeta(ctx context.Context, key string) (string, error) {
	var value string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM content_meta WHERE key = ?`, key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("select content meta: %w", err)
	}
	return value, nil
}

// SetContentMeta writes a content_meta value only when it differs from the
// stored one, so repeated seed runs leave updated_at untouched.
func (s *Store) SetContentMeta(ctx context.Context, key, value, updatedAt string) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO content_meta(key, value, updated_at) VALUES(?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at
		WHERE content_meta.value <> excluded.value`,
		key, value, updatedAt)
	if err != nil {
		return fmt.Errorf("set content meta %s: %w", key, err)
	}
	return nil
}

// nextContentVersion returns the version to store after a content change: it
// is now, or one second past current when current is a timestamp that is not
// older than now. Clients compare versions to decide whether to download a
// pack again, so two edits within the same second must still produce different
// values. A current version that is not a timestamp (the embedded content
// version) is simply replaced.
func nextContentVersion(current, now string) string {
	if now == "" {
		now = model.Now()
	}
	if t, err := model.ParseTime(current); err == nil {
		if n, err := model.ParseTime(now); err == nil && !n.After(t) {
			return model.FormatTime(t.Add(time.Second))
		}
	}
	return now
}

// TouchPackVersion gives the pack with the given code a new version (see
// nextContentVersion) and refreshes its updated_at, so clients that already
// downloaded the pack fetch the changed words. A pack that does not exist is
// ignored.
func (s *Store) TouchPackVersion(ctx context.Context, code, now string) error {
	if now == "" {
		now = model.Now()
	}
	var current string
	err := s.db.QueryRowContext(ctx, `SELECT COALESCE(version, '') FROM word_packs WHERE code = ?`, code).Scan(&current)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("select pack version %s: %w", code, err)
	}
	if _, err := s.db.ExecContext(ctx,
		`UPDATE word_packs SET version = ?, updated_at = ? WHERE code = ?`,
		nextContentVersion(current, now), now, code); err != nil {
		return fmt.Errorf("touch pack version %s: %w", code, err)
	}
	return nil
}

// TouchGrammarVersion gives the grammar set a new content_meta.grammar_version
// (see nextContentVersion) so clients fetch the changed grammar points.
func (s *Store) TouchGrammarVersion(ctx context.Context, now string) error {
	if now == "" {
		now = model.Now()
	}
	current, err := s.GetContentMeta(ctx, "grammar_version")
	if err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	return s.SetContentMeta(ctx, "grammar_version", nextContentVersion(current, now), now)
}

// TouchPacksWithAdminChanges advances the version of every pack that holds
// admin-managed or admin-deleted words. It returns how many packs it touched.
func (s *Store) TouchPacksWithAdminChanges(ctx context.Context, now string) (int, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT DISTINCT pack_code FROM words WHERE COALESCE(source, 'seed') = 'admin' OR COALESCE(deleted, 0) = 1`)
	if err != nil {
		return 0, fmt.Errorf("list packs with admin changes: %w", err)
	}
	var codes []string
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			_ = rows.Close()
			return 0, fmt.Errorf("scan pack with admin changes: %w", err)
		}
		codes = append(codes, code)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return 0, fmt.Errorf("iterate packs with admin changes: %w", err)
	}
	// Release the connection before the updates below (the pool has one).
	_ = rows.Close()
	touched := 0
	for _, code := range codes {
		if err := s.TouchPackVersion(ctx, code, now); err != nil {
			return touched, err
		}
		touched++
	}
	return touched, nil
}

// HasAdminGrammarChanges reports whether any grammar point is admin-managed or
// soft-deleted.
func (s *Store) HasAdminGrammarChanges(ctx context.Context) (bool, error) {
	var n int
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM grammar_points WHERE COALESCE(source, 'seed') = 'admin' OR COALESCE(deleted, 0) = 1`).
		Scan(&n); err != nil {
		return false, fmt.Errorf("count admin grammar changes: %w", err)
	}
	return n > 0, nil
}
