package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/kesry-mobile/snow-english/server/internal/model"
)

// SyncProgress upserts SRS state rows keyed by (user_id, word_id) in a single
// transaction. accepted is the number of processed items.
func (s *Store) SyncProgress(ctx context.Context, userID int64, items []model.ProgressInput, now string) (accepted int, err error) {
	if now == "" {
		now = model.Now()
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin progress sync: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	stmt, err := tx.PrepareContext(ctx,
		`INSERT INTO word_progress(user_id, word_id, state, due_at, interval_days, ease, repetitions, lapses, last_reviewed_at, snoozed_until, updated_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(user_id, word_id) DO UPDATE SET
			state = excluded.state,
			due_at = excluded.due_at,
			interval_days = excluded.interval_days,
			ease = excluded.ease,
			repetitions = excluded.repetitions,
			lapses = excluded.lapses,
			last_reviewed_at = excluded.last_reviewed_at,
			snoozed_until = excluded.snoozed_until,
			updated_at = excluded.updated_at`)
	if err != nil {
		return 0, fmt.Errorf("prepare progress upsert: %w", err)
	}
	defer stmt.Close()

	for _, in := range items {
		var lastReviewed any
		if in.LastReviewedAt != nil && *in.LastReviewedAt != "" {
			lastReviewed = *in.LastReviewedAt
		}
		var snoozed any
		if in.SnoozedUntil != nil && *in.SnoozedUntil != "" {
			snoozed = *in.SnoozedUntil
		}
		if _, err = stmt.ExecContext(ctx, userID, in.WordID, in.State, in.DueAt, in.IntervalDays, in.Ease,
			in.Repetitions, in.Lapses, lastReviewed, snoozed, now); err != nil {
			return 0, fmt.Errorf("upsert progress: %w", err)
		}
		accepted++
	}
	if err = tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit progress sync: %w", err)
	}
	return accepted, nil
}

const progressColumns = `word_id, state, due_at, interval_days, ease, repetitions, lapses, last_reviewed_at, COALESCE(snoozed_until, ''), updated_at`

func scanProgress(sc interface{ Scan(...any) error }) (model.Progress, error) {
	var (
		p       model.Progress
		last    sql.NullString
		snoozed sql.NullString
	)
	err := sc.Scan(&p.WordID, &p.State, &p.DueAt, &p.IntervalDays, &p.Ease, &p.Repetitions, &p.Lapses, &last, &snoozed, &p.UpdatedAt)
	if err != nil {
		return model.Progress{}, err
	}
	if last.Valid {
		v := last.String
		p.LastReviewedAt = &v
	}
	if snoozed.Valid && snoozed.String != "" {
		v := snoozed.String
		p.SnoozedUntil = &v
	}
	return p, nil
}

// ListProgress returns a user's SRS rows ordered by (updated_at, word_id),
// optionally filtered by updated_at > since and the cursor position.
func (s *Store) ListProgress(ctx context.Context, userID int64, since *string, cursor *Cursor, limit int) ([]model.Progress, bool, error) {
	q := `SELECT ` + progressColumns + ` FROM word_progress WHERE user_id = ?`
	args := []any{userID}
	if since != nil {
		q += ` AND updated_at > ?`
		args = append(args, *since)
	}
	if cursor != nil {
		q += ` AND (updated_at > ? OR (updated_at = ? AND word_id > ?))`
		args = append(args, cursor.UpdatedAt, cursor.UpdatedAt, cursor.ID)
	}
	q += ` ORDER BY updated_at ASC, word_id ASC LIMIT ?`
	args = append(args, limit+1)

	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, false, fmt.Errorf("list progress: %w", err)
	}
	defer rows.Close()
	items := []model.Progress{}
	for rows.Next() {
		p, err := scanProgress(rows)
		if err != nil {
			return nil, false, fmt.Errorf("scan progress: %w", err)
		}
		items = append(items, p)
	}
	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("iterate progress: %w", err)
	}
	hasMore := false
	if len(items) > limit {
		hasMore = true
		items = items[:limit]
	}
	return items, hasMore, nil
}

// ProgressCounts summarizes a user's progress for stats.
type ProgressCounts struct {
	// Total is the number of words with any recorded progress.
	Total int
	// Mastered is the number of words in state "mastered".
	Mastered int
	// Due is the number of non-mastered words whose due_at is at or before now.
	Due int
}

// CountProgress computes total, mastered and due counts for userID.
func (s *Store) CountProgress(ctx context.Context, userID int64, now string) (ProgressCounts, error) {
	var c ProgressCounts
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*),
			COALESCE(SUM(CASE WHEN state = 'mastered' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN state <> 'mastered' AND due_at <= ? THEN 1 ELSE 0 END), 0)
		FROM word_progress WHERE user_id = ?`, now, userID).Scan(&c.Total, &c.Mastered, &c.Due)
	if err != nil {
		return ProgressCounts{}, fmt.Errorf("count progress: %w", err)
	}
	return c, nil
}

// GetProgress returns one progress row, or ErrNotFound.
func (s *Store) GetProgress(ctx context.Context, userID, wordID int64) (model.Progress, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+progressColumns+` FROM word_progress WHERE user_id = ? AND word_id = ?`, userID, wordID)
	p, err := scanProgress(row)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Progress{}, ErrNotFound
	}
	if err != nil {
		return model.Progress{}, fmt.Errorf("select progress: %w", err)
	}
	return p, nil
}
