package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/kesry-mobile/snow-english/server/internal/model"
)

const adminPassageSelect = `SELECT p.id, p.user_id, COALESCE(u.username, ''), p.kind, p.title, p.source_url, p.sentence_count, p.word_count, p.grammar_count, p.created_at, p.updated_at,
	COALESCE((SELECT sn.text FROM sentences sn WHERE sn.passage_id = p.id ORDER BY sn.position ASC, sn.id ASC LIMIT 1), '')
	FROM passages p LEFT JOIN users u ON u.id = p.user_id`

// ListAdminPassages returns saved passages across all users (or one user when
// userID > 0) ordered by id descending.
func (s *Store) ListAdminPassages(ctx context.Context, userID int64, kind string, beforeID int64, limit int) ([]model.AdminPassageSummary, bool, error) {
	query := adminPassageSelect + ` WHERE 1 = 1`
	args := []any{}
	if userID > 0 {
		query += ` AND p.user_id = ?`
		args = append(args, userID)
	}
	if kind != "" {
		query += ` AND p.kind = ?`
		args = append(args, kind)
	}
	if beforeID > 0 {
		query += ` AND p.id < ?`
		args = append(args, beforeID)
	}
	query += ` ORDER BY p.id DESC LIMIT ?`
	args = append(args, limit+1)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, false, fmt.Errorf("list admin passages: %w", err)
	}
	defer rows.Close()
	items := []model.AdminPassageSummary{}
	for rows.Next() {
		var (
			it    model.AdminPassageSummary
			first string
		)
		if err := rows.Scan(&it.ID, &it.UserID, &it.Username, &it.Kind, &it.Title, &it.SourceURL,
			&it.SentenceCount, &it.WordCount, &it.GrammarCount, &it.CreatedAt, &it.UpdatedAt, &first); err != nil {
			return nil, false, fmt.Errorf("scan admin passage: %w", err)
		}
		it.Preview = truncatePreview(first)
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("iterate admin passages: %w", err)
	}
	hasMore := false
	if len(items) > limit {
		hasMore = true
		items = items[:limit]
	}
	return items, hasMore, nil
}

// DeleteAdminPassage deletes a passage together with its sentences and
// sentence_words rows.
func (s *Store) DeleteAdminPassage(ctx context.Context, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin delete passage: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()
	var existingID int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM passages WHERE id = ?`, id).Scan(&existingID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return fmt.Errorf("lookup passage: %w", err)
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM sentence_words WHERE sentence_id IN (SELECT id FROM sentences WHERE passage_id = ?)`, id); err != nil {
		return fmt.Errorf("delete passage sentence words: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sentences WHERE passage_id = ?`, id); err != nil {
		return fmt.Errorf("delete passage sentences: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM passages WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete passage: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit delete passage: %w", err)
	}
	committed = true
	return nil
}

const adminWordbookSelect = `SELECT w.id, w.user_id, COALESCE(u.username, ''), w.word, w.translation, w.phonetic, w.context, w.source_url, w.source, w.status, w.created_at, w.updated_at
	FROM wordbook w LEFT JOIN users u ON u.id = w.user_id`

// ListAdminWordbook returns wordbook entries across all users (or one user
// when userID > 0) ordered by id descending, optionally filtered by a
// case-insensitive substring of word/translation.
func (s *Store) ListAdminWordbook(ctx context.Context, userID int64, q string, beforeID int64, limit int) ([]model.AdminWordbookItem, bool, error) {
	query := adminWordbookSelect + ` WHERE 1 = 1`
	args := []any{}
	if userID > 0 {
		query += ` AND w.user_id = ?`
		args = append(args, userID)
	}
	if q != "" {
		pattern := "%" + escapeLike(q) + "%"
		query += ` AND (w.word LIKE ? ESCAPE '\' OR w.translation LIKE ? ESCAPE '\')`
		args = append(args, pattern, pattern)
	}
	if beforeID > 0 {
		query += ` AND w.id < ?`
		args = append(args, beforeID)
	}
	query += ` ORDER BY w.id DESC LIMIT ?`
	args = append(args, limit+1)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, false, fmt.Errorf("list admin wordbook: %w", err)
	}
	defer rows.Close()
	items := []model.AdminWordbookItem{}
	for rows.Next() {
		var it model.AdminWordbookItem
		if err := rows.Scan(&it.ID, &it.UserID, &it.Username, &it.Word, &it.Translation, &it.Phonetic,
			&it.Context, &it.SourceURL, &it.Source, &it.Status, &it.CreatedAt, &it.UpdatedAt); err != nil {
			return nil, false, fmt.Errorf("scan admin wordbook: %w", err)
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("iterate admin wordbook: %w", err)
	}
	hasMore := false
	if len(items) > limit {
		hasMore = true
		items = items[:limit]
	}
	return items, hasMore, nil
}

// DeleteAdminWordbook removes one wordbook entry.
func (s *Store) DeleteAdminWordbook(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM wordbook WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete wordbook item: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete wordbook rows: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// OverviewCounts aggregates the counters shown on the admin overview.
type OverviewCounts struct {
	Users         UserCounts
	Packs         int
	Words         int
	Grammar       int
	Passages      int
	Sentences     int
	Wordbook      int
	CheckinsTotal int
	CheckinsToday int
}

// OverviewCounts collects user, content, submission and check-in counters.
// Words and grammar exclude soft-deleted rows.
func (s *Store) OverviewCounts(ctx context.Context, today string) (OverviewCounts, error) {
	var c OverviewCounts
	users, err := s.UserCounts(ctx)
	if err != nil {
		return OverviewCounts{}, err
	}
	c.Users = users
	if err := s.db.QueryRowContext(ctx,
		`SELECT
			(SELECT COUNT(*) FROM word_packs),
			(SELECT COUNT(*) FROM words WHERE deleted = 0),
			(SELECT COUNT(*) FROM grammar_points WHERE deleted = 0),
			(SELECT COUNT(*) FROM passages),
			(SELECT COUNT(*) FROM sentences),
			(SELECT COUNT(*) FROM wordbook),
			(SELECT COUNT(*) FROM checkins),
			(SELECT COUNT(*) FROM checkins WHERE date = ?)`, today).Scan(
		&c.Packs, &c.Words, &c.Grammar, &c.Passages, &c.Sentences, &c.Wordbook, &c.CheckinsTotal, &c.CheckinsToday); err != nil {
		return OverviewCounts{}, fmt.Errorf("overview counts: %w", err)
	}
	return c, nil
}
