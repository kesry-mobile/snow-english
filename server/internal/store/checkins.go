package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/kesry-mobile/snow-english/server/internal/model"
)

const checkinColumns = `date, learned_count, reviewed_count, correct_count, wrong_count, duration_sec`

func scanCheckin(sc interface{ Scan(...any) error }) (model.Checkin, error) {
	var c model.Checkin
	err := sc.Scan(&c.Date, &c.LearnedCount, &c.ReviewedCount, &c.CorrectCount, &c.WrongCount, &c.DurationSec)
	return c, err
}

// UpsertCheckin creates or replaces the check-in for (userID, date). The
// original created_at is preserved on update.
func (s *Store) UpsertCheckin(ctx context.Context, userID int64, in model.CheckinInput, now string) error {
	if now == "" {
		now = model.Now()
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO checkins(user_id, date, learned_count, reviewed_count, correct_count, wrong_count, duration_sec, created_at, updated_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(user_id, date) DO UPDATE SET
			learned_count = excluded.learned_count,
			reviewed_count = excluded.reviewed_count,
			correct_count = excluded.correct_count,
			wrong_count = excluded.wrong_count,
			duration_sec = excluded.duration_sec,
			updated_at = excluded.updated_at`,
		userID, in.Date, in.LearnedCount, in.ReviewedCount, in.CorrectCount, in.WrongCount, in.DurationSec, now, now)
	if err != nil {
		return fmt.Errorf("upsert checkin: %w", err)
	}
	return nil
}

// ListCheckins returns a user's check-ins ordered by date ascending, optionally
// bounded by from/to (inclusive, YYYY-MM-DD).
func (s *Store) ListCheckins(ctx context.Context, userID int64, from, to *string) ([]model.Checkin, error) {
	q := `SELECT ` + checkinColumns + ` FROM checkins WHERE user_id = ?`
	args := []any{userID}
	if from != nil {
		q += ` AND date >= ?`
		args = append(args, *from)
	}
	if to != nil {
		q += ` AND date <= ?`
		args = append(args, *to)
	}
	q += ` ORDER BY date ASC`
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("list checkins: %w", err)
	}
	defer rows.Close()
	items := []model.Checkin{}
	for rows.Next() {
		c, err := scanCheckin(rows)
		if err != nil {
			return nil, fmt.Errorf("scan checkin: %w", err)
		}
		items = append(items, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate checkins: %w", err)
	}
	return items, nil
}

// GetCheckin returns the check-in for a specific date, or ErrNotFound.
func (s *Store) GetCheckin(ctx context.Context, userID int64, date string) (model.Checkin, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+checkinColumns+` FROM checkins WHERE user_id = ? AND date = ?`, userID, date)
	c, err := scanCheckin(row)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Checkin{}, ErrNotFound
	}
	if err != nil {
		return model.Checkin{}, fmt.Errorf("select checkin: %w", err)
	}
	return c, nil
}

// CheckinDates returns all check-in dates for userID in ascending order.
func (s *Store) CheckinDates(ctx context.Context, userID int64) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT date FROM checkins WHERE user_id = ? ORDER BY date ASC`, userID)
	if err != nil {
		return nil, fmt.Errorf("list checkin dates: %w", err)
	}
	defer rows.Close()
	dates := []string{}
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			return nil, fmt.Errorf("scan checkin date: %w", err)
		}
		dates = append(dates, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate checkin dates: %w", err)
	}
	return dates, nil
}
