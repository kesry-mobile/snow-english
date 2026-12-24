package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/kesry-mobile/snow-english/server/internal/model"
)

// ListAdminPacks returns every pack (including hidden imported knowledge
// packs) with its sort order, visibility and the number of visible (not
// soft-deleted) words.
func (s *Store) ListAdminPacks(ctx context.Context) ([]model.AdminPack, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT p.code, p.name, p.description, p.level, p.sort_order, p.version, p.updated_at, COALESCE(p.visible, 1),
			(SELECT COUNT(*) FROM words w WHERE w.pack_code = p.code AND w.deleted = 0)
		FROM word_packs p ORDER BY p.sort_order ASC, p.code ASC`)
	if err != nil {
		return nil, fmt.Errorf("list admin packs: %w", err)
	}
	defer rows.Close()
	items := []model.AdminPack{}
	for rows.Next() {
		var p model.AdminPack
		if err := rows.Scan(&p.Code, &p.Name, &p.Description, &p.Level, &p.SortOrder, &p.Version, &p.UpdatedAt, &p.Visible, &p.WordCount); err != nil {
			return nil, fmt.Errorf("scan admin pack: %w", err)
		}
		items = append(items, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate admin packs: %w", err)
	}
	return items, nil
}

// ListAdminWords returns visible words ordered by id, optionally filtered by
// pack and a case-insensitive headword substring.
func (s *Store) ListAdminWords(ctx context.Context, pack, q string, afterID int64, limit int) ([]model.AdminWord, bool, error) {
	query := `SELECT ` + wordColumns + ` FROM words WHERE deleted = 0`
	args := []any{}
	if pack != "" {
		query += ` AND pack_code = ?`
		args = append(args, pack)
	}
	if q != "" {
		query += ` AND headword LIKE ? ESCAPE '\'`
		args = append(args, "%"+escapeLike(q)+"%")
	}
	if afterID > 0 {
		query += ` AND id > ?`
		args = append(args, afterID)
	}
	query += ` ORDER BY id ASC LIMIT ?`
	args = append(args, limit+1)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, false, fmt.Errorf("list admin words: %w", err)
	}
	defer rows.Close()
	items := []model.AdminWord{}
	for rows.Next() {
		w, err := scanWord(rows)
		if err != nil {
			return nil, false, fmt.Errorf("scan admin word: %w", err)
		}
		items = append(items, model.AdminWord{Word: w, Source: w.Source})
	}
	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("iterate admin words: %w", err)
	}
	hasMore := false
	if len(items) > limit {
		hasMore = true
		items = items[:limit]
	}
	return items, hasMore, nil
}

// GetAdminWord returns a word by id including soft-deleted rows. It is used by
// the admin edit/restore path.
func (s *Store) GetAdminWord(ctx context.Context, id int64) (model.AdminWord, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+wordColumns+` FROM words WHERE id = ?`, id)
	w, err := scanWord(row)
	if errors.Is(err, sql.ErrNoRows) {
		return model.AdminWord{}, ErrNotFound
	}
	if err != nil {
		return model.AdminWord{}, fmt.Errorf("select admin word: %w", err)
	}
	return model.AdminWord{Word: w, Source: w.Source}, nil
}

func adminWordInsertArgs(w model.Word, version, now string) []any {
	return []any{
		w.PackCode, w.Headword, w.PhoneticUk, w.PhoneticUs, w.PartOfSpeech,
		encodeJSON(nonNilSlice(w.Definitions)), encodeJSON(nonNilSlice(w.Phrases)), encodeJSON(nonNilSlice(w.Tags)),
		clampDifficulty(w.Difficulty), w.AudioURL, version, now, now,
	}
}

// CreateAdminWord creates an admin-managed word (source = 'admin',
// deleted = 0). When a soft-deleted row with the same (pack_code, headword)
// exists it is restored and updated; an existing visible row yields
// ErrConflict.
func (s *Store) CreateAdminWord(ctx context.Context, w model.Word, version, now string) (model.AdminWord, error) {
	if now == "" {
		now = model.Now()
	}
	if version == "" {
		version = model.SourceAdmin
	}
	var (
		existingID int64
		deleted    int
	)
	err := s.db.QueryRowContext(ctx,
		`SELECT id, COALESCE(deleted, 0) FROM words WHERE pack_code = ? AND headword = ?`,
		w.PackCode, w.Headword).Scan(&existingID, &deleted)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		res, ierr := s.db.ExecContext(ctx,
			`INSERT INTO words(pack_code, headword, phonetic_uk, phonetic_us, part_of_speech, definitions_json, phrases_json, tags_json, difficulty, audio_url, version, source, deleted, created_at, updated_at)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'admin', 0, ?, ?)`,
			adminWordInsertArgs(w, version, now)...)
		if ierr != nil {
			if isUniqueViolation(ierr) {
				return model.AdminWord{}, ErrConflict
			}
			return model.AdminWord{}, fmt.Errorf("insert admin word: %w", ierr)
		}
		id, ierr := res.LastInsertId()
		if ierr != nil {
			return model.AdminWord{}, fmt.Errorf("admin word id: %w", ierr)
		}
		if err := s.TouchPackVersion(ctx, w.PackCode, now); err != nil {
			return model.AdminWord{}, err
		}
		return s.GetAdminWord(ctx, id)
	case err != nil:
		return model.AdminWord{}, fmt.Errorf("lookup admin word: %w", err)
	case deleted == 0:
		return model.AdminWord{}, ErrConflict
	default:
		if _, uerr := s.db.ExecContext(ctx,
			`UPDATE words SET phonetic_uk = ?, phonetic_us = ?, part_of_speech = ?, definitions_json = ?, phrases_json = ?, tags_json = ?, difficulty = ?, audio_url = ?, version = ?, source = 'admin', deleted = 0, updated_at = ? WHERE id = ?`,
			w.PhoneticUk, w.PhoneticUs, w.PartOfSpeech,
			encodeJSON(nonNilSlice(w.Definitions)), encodeJSON(nonNilSlice(w.Phrases)), encodeJSON(nonNilSlice(w.Tags)),
			clampDifficulty(w.Difficulty), w.AudioURL, version, now, existingID); uerr != nil {
			return model.AdminWord{}, fmt.Errorf("restore admin word: %w", uerr)
		}
		if err := s.TouchPackVersion(ctx, w.PackCode, now); err != nil {
			return model.AdminWord{}, err
		}
		return s.GetAdminWord(ctx, existingID)
	}
}

// UpdateAdminWord updates a word by id and marks it as admin-managed. A
// soft-deleted row is restored. Renaming into an existing (pack_code,
// headword) key yields ErrConflict.
func (s *Store) UpdateAdminWord(ctx context.Context, id int64, w model.Word, version, now string) (model.AdminWord, error) {
	if now == "" {
		now = model.Now()
	}
	if version == "" {
		version = model.SourceAdmin
	}
	var oldPack string
	if err := s.db.QueryRowContext(ctx, `SELECT pack_code FROM words WHERE id = ?`, id).Scan(&oldPack); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.AdminWord{}, ErrNotFound
		}
		return model.AdminWord{}, fmt.Errorf("lookup admin word: %w", err)
	}
	var conflictID int64
	err := s.db.QueryRowContext(ctx,
		`SELECT id FROM words WHERE pack_code = ? AND headword = ? AND id <> ?`,
		w.PackCode, w.Headword, id).Scan(&conflictID)
	if err == nil {
		return model.AdminWord{}, ErrConflict
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return model.AdminWord{}, fmt.Errorf("check admin word conflict: %w", err)
	}
	if _, uerr := s.db.ExecContext(ctx,
		`UPDATE words SET pack_code = ?, headword = ?, phonetic_uk = ?, phonetic_us = ?, part_of_speech = ?, definitions_json = ?, phrases_json = ?, tags_json = ?, difficulty = ?, audio_url = ?, version = ?, source = 'admin', deleted = 0, updated_at = ? WHERE id = ?`,
		w.PackCode, w.Headword, w.PhoneticUk, w.PhoneticUs, w.PartOfSpeech,
		encodeJSON(nonNilSlice(w.Definitions)), encodeJSON(nonNilSlice(w.Phrases)), encodeJSON(nonNilSlice(w.Tags)),
		clampDifficulty(w.Difficulty), w.AudioURL, version, now, id); uerr != nil {
		if isUniqueViolation(uerr) {
			return model.AdminWord{}, ErrConflict
		}
		return model.AdminWord{}, fmt.Errorf("update admin word: %w", uerr)
	}
	// Both the pack the word left and the one it joined changed.
	if err := s.TouchPackVersion(ctx, oldPack, now); err != nil {
		return model.AdminWord{}, err
	}
	if w.PackCode != oldPack {
		if err := s.TouchPackVersion(ctx, w.PackCode, now); err != nil {
			return model.AdminWord{}, err
		}
	}
	return s.GetAdminWord(ctx, id)
}

// DeleteAdminWord soft-deletes a word (deleted = 1) and removes its
// word_progress rows. Wordbook entries are left untouched.
func (s *Store) DeleteAdminWord(ctx context.Context, id int64, now string) error {
	if now == "" {
		now = model.Now()
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin delete word: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()
	var packCode string
	if err := tx.QueryRowContext(ctx, `SELECT pack_code FROM words WHERE id = ?`, id).Scan(&packCode); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return fmt.Errorf("lookup word: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE words SET deleted = 1, updated_at = ? WHERE id = ?`, now, id); err != nil {
		return fmt.Errorf("soft delete word: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM word_progress WHERE word_id = ?`, id); err != nil {
		return fmt.Errorf("delete word progress: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit delete word: %w", err)
	}
	committed = true
	if err := s.TouchPackVersion(ctx, packCode, now); err != nil {
		return err
	}
	return nil
}

// ListAdminGrammar returns visible grammar summaries ordered by id, optionally
// filtered by level and a case-insensitive title/summary substring.
func (s *Store) ListAdminGrammar(ctx context.Context, level, q string, afterID int64, limit int) ([]model.AdminGrammarSummary, bool, error) {
	query := `SELECT id, level, title, summary, updated_at, COALESCE(source, 'seed') FROM grammar_points WHERE deleted = 0`
	args := []any{}
	if level != "" {
		query += ` AND level = ?`
		args = append(args, level)
	}
	if q != "" {
		pattern := "%" + escapeLike(q) + "%"
		query += ` AND (title LIKE ? ESCAPE '\' OR summary LIKE ? ESCAPE '\')`
		args = append(args, pattern, pattern)
	}
	if afterID > 0 {
		query += ` AND id > ?`
		args = append(args, afterID)
	}
	query += ` ORDER BY id ASC LIMIT ?`
	args = append(args, limit+1)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, false, fmt.Errorf("list admin grammar: %w", err)
	}
	defer rows.Close()
	items := []model.AdminGrammarSummary{}
	for rows.Next() {
		var g model.AdminGrammarSummary
		if err := rows.Scan(&g.ID, &g.Level, &g.Title, &g.Summary, &g.UpdatedAt, &g.Source); err != nil {
			return nil, false, fmt.Errorf("scan admin grammar: %w", err)
		}
		items = append(items, g)
	}
	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("iterate admin grammar: %w", err)
	}
	hasMore := false
	if len(items) > limit {
		hasMore = true
		items = items[:limit]
	}
	return items, hasMore, nil
}

// GetAdminGrammar returns a grammar point by id including soft-deleted rows.
func (s *Store) GetAdminGrammar(ctx context.Context, id int64) (model.AdminGrammarPoint, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+grammarDetailColumns+` FROM grammar_points WHERE id = ?`, id)
	g, err := scanGrammarPoint(row)
	if errors.Is(err, sql.ErrNoRows) {
		return model.AdminGrammarPoint{}, ErrNotFound
	}
	if err != nil {
		return model.AdminGrammarPoint{}, fmt.Errorf("select admin grammar: %w", err)
	}
	return model.AdminGrammarPoint{GrammarPoint: g, Source: g.Source}, nil
}

// CreateAdminGrammar creates an admin-managed grammar point (source = 'admin',
// deleted = 0). A soft-deleted row with the same (level, title) is restored
// and updated; an existing visible row yields ErrConflict.
func (s *Store) CreateAdminGrammar(ctx context.Context, g model.GrammarPoint, version, now string) (model.AdminGrammarPoint, error) {
	if now == "" {
		now = model.Now()
	}
	if version == "" {
		version = model.SourceAdmin
	}
	var (
		existingID int64
		deleted    int
	)
	err := s.db.QueryRowContext(ctx,
		`SELECT id, COALESCE(deleted, 0) FROM grammar_points WHERE level = ? AND title = ?`,
		g.Level, g.Title).Scan(&existingID, &deleted)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		var maxSort int
		if serr := s.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(sort_order), 0) FROM grammar_points WHERE level = ?`, g.Level).Scan(&maxSort); serr != nil {
			return model.AdminGrammarPoint{}, fmt.Errorf("grammar sort order: %w", serr)
		}
		res, ierr := s.db.ExecContext(ctx,
			`INSERT INTO grammar_points(level, title, summary, sections_json, examples_json, tips_json, sort_order, version, source, deleted, created_at, updated_at)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, 'admin', 0, ?, ?)`,
			g.Level, g.Title, g.Summary, encodeJSON(nonNilSlice(g.Sections)), encodeJSON(nonNilSlice(g.Examples)),
			encodeJSON(nonNilSlice(g.Tips)), maxSort+1, version, now, now)
		if ierr != nil {
			if isUniqueViolation(ierr) {
				return model.AdminGrammarPoint{}, ErrConflict
			}
			return model.AdminGrammarPoint{}, fmt.Errorf("insert admin grammar: %w", ierr)
		}
		id, ierr := res.LastInsertId()
		if ierr != nil {
			return model.AdminGrammarPoint{}, fmt.Errorf("admin grammar id: %w", ierr)
		}
		if err := s.TouchGrammarVersion(ctx, now); err != nil {
			return model.AdminGrammarPoint{}, err
		}
		return s.GetAdminGrammar(ctx, id)
	case err != nil:
		return model.AdminGrammarPoint{}, fmt.Errorf("lookup admin grammar: %w", err)
	case deleted == 0:
		return model.AdminGrammarPoint{}, ErrConflict
	default:
		if _, uerr := s.db.ExecContext(ctx,
			`UPDATE grammar_points SET summary = ?, sections_json = ?, examples_json = ?, tips_json = ?, version = ?, source = 'admin', deleted = 0, updated_at = ? WHERE id = ?`,
			g.Summary, encodeJSON(nonNilSlice(g.Sections)), encodeJSON(nonNilSlice(g.Examples)),
			encodeJSON(nonNilSlice(g.Tips)), version, now, existingID); uerr != nil {
			return model.AdminGrammarPoint{}, fmt.Errorf("restore admin grammar: %w", uerr)
		}
		if err := s.TouchGrammarVersion(ctx, now); err != nil {
			return model.AdminGrammarPoint{}, err
		}
		return s.GetAdminGrammar(ctx, existingID)
	}
}

// UpdateAdminGrammar updates a grammar point by id and marks it as
// admin-managed. A soft-deleted row is restored. Renaming into an existing
// (level, title) key yields ErrConflict.
func (s *Store) UpdateAdminGrammar(ctx context.Context, id int64, g model.GrammarPoint, version, now string) (model.AdminGrammarPoint, error) {
	if now == "" {
		now = model.Now()
	}
	if version == "" {
		version = model.SourceAdmin
	}
	var existingID int64
	if err := s.db.QueryRowContext(ctx, `SELECT id FROM grammar_points WHERE id = ?`, id).Scan(&existingID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.AdminGrammarPoint{}, ErrNotFound
		}
		return model.AdminGrammarPoint{}, fmt.Errorf("lookup admin grammar: %w", err)
	}
	var conflictID int64
	err := s.db.QueryRowContext(ctx,
		`SELECT id FROM grammar_points WHERE level = ? AND title = ? AND id <> ?`,
		g.Level, g.Title, id).Scan(&conflictID)
	if err == nil {
		return model.AdminGrammarPoint{}, ErrConflict
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return model.AdminGrammarPoint{}, fmt.Errorf("check admin grammar conflict: %w", err)
	}
	if _, uerr := s.db.ExecContext(ctx,
		`UPDATE grammar_points SET level = ?, title = ?, summary = ?, sections_json = ?, examples_json = ?, tips_json = ?, version = ?, source = 'admin', deleted = 0, updated_at = ? WHERE id = ?`,
		g.Level, g.Title, g.Summary, encodeJSON(nonNilSlice(g.Sections)), encodeJSON(nonNilSlice(g.Examples)),
		encodeJSON(nonNilSlice(g.Tips)), version, now, id); uerr != nil {
		if isUniqueViolation(uerr) {
			return model.AdminGrammarPoint{}, ErrConflict
		}
		return model.AdminGrammarPoint{}, fmt.Errorf("update admin grammar: %w", uerr)
	}
	if err := s.TouchGrammarVersion(ctx, now); err != nil {
		return model.AdminGrammarPoint{}, err
	}
	return s.GetAdminGrammar(ctx, id)
}

// DeleteAdminGrammar soft-deletes a grammar point (deleted = 1).
func (s *Store) DeleteAdminGrammar(ctx context.Context, id int64, now string) error {
	if now == "" {
		now = model.Now()
	}
	var existingID int64
	if err := s.db.QueryRowContext(ctx, `SELECT id FROM grammar_points WHERE id = ?`, id).Scan(&existingID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return fmt.Errorf("lookup grammar: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE grammar_points SET deleted = 1, updated_at = ? WHERE id = ?`, now, id); err != nil {
		return fmt.Errorf("soft delete grammar: %w", err)
	}
	if err := s.TouchGrammarVersion(ctx, now); err != nil {
		return err
	}
	return nil
}
