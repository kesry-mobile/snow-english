package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/kesry-mobile/snow-english/server/internal/model"
)

// Translation is a cached dictionary translation for one normalized word
// (word_translations table). It is a global cache: it never contains user
// content.
type Translation struct {
	Word        string
	Translation string
	PhoneticUk  string
	PhoneticUs  string
	Source      string
	UpdatedAt   string
}

const translationColumns = `word, translation, COALESCE(phonetic_uk, ''), COALESCE(phonetic_us, ''), source, updated_at`

// normalizeLookupWord lowercases and trims a dictionary lookup key.
func normalizeLookupWord(word string) string {
	return strings.ToLower(strings.TrimSpace(word))
}

// formatPhonetic wraps a raw dictionary phone in slashes, preferring the UK
// phone and falling back to the US phone. It returns "" when both are empty.
func formatPhonetic(uk, us string) string {
	p := strings.TrimSpace(uk)
	if p == "" {
		p = strings.TrimSpace(us)
	}
	p = strings.Trim(strings.TrimSpace(p), "/")
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	return "/" + p + "/"
}

// GetTranslation returns the cached translation for a word, or ErrNotFound.
func (s *Store) GetTranslation(ctx context.Context, word string) (Translation, error) {
	word = normalizeLookupWord(word)
	var t Translation
	err := s.db.QueryRowContext(ctx,
		`SELECT `+translationColumns+` FROM word_translations WHERE word = ?`, word).
		Scan(&t.Word, &t.Translation, &t.PhoneticUk, &t.PhoneticUs, &t.Source, &t.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Translation{}, ErrNotFound
	}
	if err != nil {
		return Translation{}, fmt.Errorf("select translation: %w", err)
	}
	return t, nil
}

// UpsertTranslation inserts or replaces a cached translation. The word is
// normalized (lowercased, trimmed) and the translation must be non-empty.
func (s *Store) UpsertTranslation(ctx context.Context, t Translation) error {
	word := normalizeLookupWord(t.Word)
	if word == "" {
		return fmt.Errorf("upsert translation: empty word")
	}
	translation := strings.TrimSpace(t.Translation)
	if translation == "" {
		return fmt.Errorf("upsert translation %q: empty translation", word)
	}
	updatedAt := t.UpdatedAt
	if updatedAt == "" {
		updatedAt = model.Now()
	}
	source := strings.TrimSpace(t.Source)
	if source == "" {
		source = "youdao"
	}
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO word_translations(word, translation, phonetic_uk, phonetic_us, source, updated_at)
		VALUES(?, ?, ?, ?, ?, ?)
		ON CONFLICT(word) DO UPDATE SET
			translation = excluded.translation,
			phonetic_uk = excluded.phonetic_uk,
			phonetic_us = excluded.phonetic_us,
			source = excluded.source,
			updated_at = excluded.updated_at`,
		word, translation, strings.TrimSpace(t.PhoneticUk), strings.TrimSpace(t.PhoneticUs), source, updatedAt); err != nil {
		return fmt.Errorf("upsert translation %q: %w", word, err)
	}
	return nil
}

// WordsWithEmptyTranslation returns the distinct lowercased wordbook words
// that have an empty translation. userID <= 0 considers every user; a
// non-empty words list restricts the result to those words. The result is
// sorted by word.
func (s *Store) WordsWithEmptyTranslation(ctx context.Context, userID int64, words []string) ([]string, error) {
	q := `SELECT DISTINCT LOWER(word) FROM wordbook WHERE translation = ''`
	args := []any{}
	if userID > 0 {
		q += ` AND user_id = ?`
		args = append(args, userID)
	}
	if len(words) > 0 {
		normalized := make([]string, 0, len(words))
		seen := make(map[string]struct{}, len(words))
		for _, w := range words {
			w = normalizeLookupWord(w)
			if w == "" {
				continue
			}
			if _, ok := seen[w]; ok {
				continue
			}
			seen[w] = struct{}{}
			normalized = append(normalized, w)
		}
		if len(normalized) == 0 {
			return []string{}, nil
		}
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(normalized)), ",")
		q += ` AND LOWER(word) IN (` + placeholders + `)`
		for _, w := range normalized {
			args = append(args, w)
		}
	}
	q += ` ORDER BY LOWER(word) ASC`

	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("list words with empty translation: %w", err)
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var w string
		if err := rows.Scan(&w); err != nil {
			return nil, fmt.Errorf("scan word with empty translation: %w", err)
		}
		out = append(out, w)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate words with empty translation: %w", err)
	}
	return out, nil
}

// FillWordbookTranslation fills the empty translation and phonetic fields of
// every wordbook row whose word matches (case-insensitive). Non-empty fields
// are never overwritten, and only changed rows get a new updated_at. The
// phonetic is stored wrapped in slashes (/.../), preferring the UK phone. It
// returns the number of rows changed.
func (s *Store) FillWordbookTranslation(ctx context.Context, word, translation, phoneticUk, phoneticUs, now string) (int, error) {
	word = normalizeLookupWord(word)
	translation = strings.TrimSpace(translation)
	if word == "" || translation == "" {
		return 0, nil
	}
	if now == "" {
		now = model.Now()
	}
	phonetic := formatPhonetic(phoneticUk, phoneticUs)

	rows, err := s.db.QueryContext(ctx,
		`SELECT id, COALESCE(translation, ''), COALESCE(phonetic, '') FROM wordbook WHERE LOWER(word) = ?`, word)
	if err != nil {
		return 0, fmt.Errorf("load wordbook rows for %q: %w", word, err)
	}
	type target struct {
		id                   int64
		translation, phonetic string
	}
	var targets []target
	for rows.Next() {
		var t target
		if err := rows.Scan(&t.id, &t.translation, &t.phonetic); err != nil {
			_ = rows.Close()
			return 0, fmt.Errorf("scan wordbook row for %q: %w", word, err)
		}
		targets = append(targets, t)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return 0, fmt.Errorf("iterate wordbook rows for %q: %w", word, err)
	}
	_ = rows.Close()

	changed := 0
	for _, t := range targets {
		newTranslation := t.translation
		newPhonetic := t.phonetic
		if strings.TrimSpace(newTranslation) == "" {
			newTranslation = translation
		}
		if strings.TrimSpace(newPhonetic) == "" && phonetic != "" {
			newPhonetic = phonetic
		}
		if newTranslation == t.translation && newPhonetic == t.phonetic {
			continue
		}
		if _, err := s.db.ExecContext(ctx,
			`UPDATE wordbook SET translation = ?, phonetic = ?, updated_at = ? WHERE id = ?`,
			newTranslation, newPhonetic, now, t.id); err != nil {
			return changed, fmt.Errorf("fill wordbook row %d for %q: %w", t.id, word, err)
		}
		changed++
	}
	return changed, nil
}
