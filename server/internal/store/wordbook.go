package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/kesry-mobile/snow-english/server/internal/model"
)

// Cursor is the sync-style pagination cursor: rows are ordered by
// (updated_at, id) and the cursor marks the last row of the previous page.
type Cursor struct {
	UpdatedAt string
	ID        int64
}

// wordbookColumns selects a wordbook entry (aliased "w") together with its
// snoozed_until value and its frequency: the number of the user's sentences
// that contain the word.
const wordbookColumns = `w.id, w.client_id, w.word, COALESCE(w.translation, ''), COALESCE(w.phonetic, ''), COALESCE(w.context, ''), COALESCE(w.source_url, ''), COALESCE(w.source, 'extension'), w.status, w.created_at, w.updated_at, COALESCE(w.snoozed_until, ''),
	(SELECT COUNT(DISTINCT sw.sentence_id) FROM sentence_words sw WHERE sw.user_id = w.user_id AND sw.word = LOWER(w.word))`

func scanWordbookItem(sc interface{ Scan(...any) error }) (model.WordbookItem, error) {
	var (
		it      model.WordbookItem
		snoozed sql.NullString
	)
	err := sc.Scan(&it.ID, &it.ClientID, &it.Word, &it.Translation, &it.Phonetic, &it.Context,
		&it.SourceURL, &it.Source, &it.Status, &it.CreatedAt, &it.UpdatedAt, &snoozed, &it.Frequency)
	if err != nil {
		return model.WordbookItem{}, err
	}
	if snoozed.Valid && snoozed.String != "" {
		v := snoozed.String
		it.SnoozedUntil = &v
	}
	return it, nil
}

// SyncWordbook inserts new wordbook entries for userID. Entries whose
// (user_id, client_id) already exists are reported as duplicates and left
// untouched, making retries idempotent. It returns the number of accepted and
// duplicate items plus one result per input item, in input order.
func (s *Store) SyncWordbook(ctx context.Context, userID int64, items []model.WordbookInput, now string) (accepted, duplicates int, results []model.WordbookSyncResult, err error) {
	if now == "" {
		now = model.Now()
	}
	results = make([]model.WordbookSyncResult, 0, len(items))
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, nil, fmt.Errorf("begin wordbook sync: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	for _, in := range items {
		var existingID int64
		lookupErr := tx.QueryRowContext(ctx,
			`SELECT id FROM wordbook WHERE user_id = ? AND client_id = ?`, userID, in.ClientID).Scan(&existingID)
		switch {
		case lookupErr == nil:
			duplicates++
			results = append(results, model.WordbookSyncResult{ClientID: in.ClientID, ID: existingID, Status: "duplicate"})
			continue
		case !errors.Is(lookupErr, sql.ErrNoRows):
			return 0, 0, nil, fmt.Errorf("lookup wordbook item: %w", lookupErr)
		}

		source := in.Source
		if source == "" {
			source = "extension"
		}
		res, insertErr := tx.ExecContext(ctx,
			`INSERT INTO wordbook(user_id, client_id, word, translation, phonetic, context, source_url, source, status, created_at, updated_at)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, 'new', ?, ?)`,
			userID, in.ClientID, in.Word, in.Translation, in.Phonetic, in.Context, in.SourceURL, source, now, now)
		if insertErr != nil {
			if isUniqueViolation(insertErr) {
				// Lost a race with another writer: treat as duplicate.
				var id int64
				if qerr := tx.QueryRowContext(ctx, `SELECT id FROM wordbook WHERE user_id = ? AND client_id = ?`, userID, in.ClientID).Scan(&id); qerr != nil {
					return 0, 0, nil, fmt.Errorf("resolve wordbook duplicate: %w", qerr)
				}
				duplicates++
				results = append(results, model.WordbookSyncResult{ClientID: in.ClientID, ID: id, Status: "duplicate"})
				continue
			}
			return 0, 0, nil, fmt.Errorf("insert wordbook item: %w", insertErr)
		}
		id, idErr := res.LastInsertId()
		if idErr != nil {
			return 0, 0, nil, fmt.Errorf("wordbook item id: %w", idErr)
		}
		accepted++
		results = append(results, model.WordbookSyncResult{ClientID: in.ClientID, ID: id, Status: "new"})
	}
	if err = tx.Commit(); err != nil {
		return 0, 0, nil, fmt.Errorf("commit wordbook sync: %w", err)
	}
	return accepted, duplicates, results, nil
}

// ListWordbook returns a user's saved words ordered by (updated_at, id),
// optionally filtered by status, updated_at > since and the cursor position.
func (s *Store) ListWordbook(ctx context.Context, userID int64, status string, since *string, cursor *Cursor, limit int) ([]model.WordbookItem, bool, error) {
	q := `SELECT ` + wordbookColumns + ` FROM wordbook w WHERE w.user_id = ?`
	args := []any{userID}
	if status != "" {
		q += ` AND w.status = ?`
		args = append(args, status)
	}
	if since != nil {
		q += ` AND w.updated_at > ?`
		args = append(args, *since)
	}
	if cursor != nil {
		q += ` AND (w.updated_at > ? OR (w.updated_at = ? AND w.id > ?))`
		args = append(args, cursor.UpdatedAt, cursor.UpdatedAt, cursor.ID)
	}
	q += ` ORDER BY w.updated_at ASC, w.id ASC LIMIT ?`
	args = append(args, limit+1)

	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, false, fmt.Errorf("list wordbook: %w", err)
	}
	defer rows.Close()
	items := []model.WordbookItem{}
	for rows.Next() {
		it, err := scanWordbookItem(rows)
		if err != nil {
			return nil, false, fmt.Errorf("scan wordbook: %w", err)
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("iterate wordbook: %w", err)
	}
	hasMore := false
	if len(items) > limit {
		hasMore = true
		items = items[:limit]
	}
	return items, hasMore, nil
}

// GetWordbookItem returns a single wordbook entry owned by userID.
func (s *Store) GetWordbookItem(ctx context.Context, userID, id int64) (model.WordbookItem, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+wordbookColumns+` FROM wordbook w WHERE w.id = ? AND w.user_id = ?`, id, userID)
	it, err := scanWordbookItem(row)
	if errors.Is(err, sql.ErrNoRows) {
		return model.WordbookItem{}, ErrNotFound
	}
	if err != nil {
		return model.WordbookItem{}, fmt.Errorf("select wordbook item: %w", err)
	}
	return it, nil
}

// WordbookUpdate holds optional edits to a wordbook entry.
type WordbookUpdate struct {
	Status *string
	// SnoozedUntilSet reports whether the request explicitly set snoozedUntil
	// (including an explicit null, which clears the column).
	SnoozedUntilSet bool
	SnoozedUntil    *string
}

// nullableString converts an optional string pointer into a SQL argument.
func nullableString(v *string) any {
	if v == nil || *v == "" {
		return nil
	}
	return *v
}

// UpdateWordbook applies the provided status and/or snoozedUntil to a user's
// wordbook entry and refreshes updated_at.
func (s *Store) UpdateWordbook(ctx context.Context, userID, id int64, upd WordbookUpdate, now string) (model.WordbookItem, error) {
	if now == "" {
		now = model.Now()
	}
	item, err := s.GetWordbookItem(ctx, userID, id)
	if err != nil {
		return model.WordbookItem{}, err
	}
	status := item.Status
	if upd.Status != nil {
		status = *upd.Status
	}
	if upd.SnoozedUntilSet {
		if _, err := s.db.ExecContext(ctx,
			`UPDATE wordbook SET status = ?, snoozed_until = ?, updated_at = ? WHERE id = ? AND user_id = ?`,
			status, nullableString(upd.SnoozedUntil), now, id, userID); err != nil {
			return model.WordbookItem{}, fmt.Errorf("update wordbook item: %w", err)
		}
	} else {
		if _, err := s.db.ExecContext(ctx,
			`UPDATE wordbook SET status = ?, updated_at = ? WHERE id = ? AND user_id = ?`,
			status, now, id, userID); err != nil {
			return model.WordbookItem{}, fmt.Errorf("update wordbook item: %w", err)
		}
	}
	return s.GetWordbookItem(ctx, userID, id)
}

// UpdateWordbookStatus changes the status of a user's wordbook entry and
// refreshes updated_at, leaving snoozed_until untouched.
func (s *Store) UpdateWordbookStatus(ctx context.Context, userID, id int64, status, now string) (model.WordbookItem, error) {
	return s.UpdateWordbook(ctx, userID, id, WordbookUpdate{Status: &status}, now)
}
