package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/kesry-mobile/snow-english/server/internal/model"
)

// firstNonEmpty returns the first value that is not blank.
func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// firstDefinitionMeaning returns the meaning of the first dictionary
// definition, or "" when the definitions cannot be parsed.
func firstDefinitionMeaning(raw string) string {
	defs := decodeJSON(raw, []model.Definition{})
	if len(defs) == 0 {
		return ""
	}
	return defs[0].Meaning
}

// Priority returns the user's most repeated words and sentences for the
// priority study list (GET /api/v1/priority).
//
// Words are ranked by occurrences (sentence_words rows), then last seen time,
// then word. Words the user has mastered or snoozed are skipped, as are words
// whose progress is not due yet (state != 'new' and due_at > now). Sentences
// are ranked by how often the same normalized text occurs and are never
// filtered. Only the given user's rows are considered.
func (s *Store) Priority(ctx context.Context, userID int64, limit int, now string) ([]model.PriorityWord, []model.PrioritySentence, error) {
	if now == "" {
		now = model.Now()
	}
	words, err := s.priorityWords(ctx, userID, limit, now)
	if err != nil {
		return nil, nil, err
	}
	sentences, err := s.prioritySentences(ctx, userID, limit)
	if err != nil {
		return nil, nil, err
	}
	return words, sentences, nil
}

// priorityWordRow is one aggregated sentence_words row.
type priorityWordRow struct {
	Word          string
	Occurrences   int
	SentenceCount int
	LastSeenAt    string
	WordID        sql.NullInt64
}

func (s *Store) priorityWords(ctx context.Context, userID int64, limit int, now string) ([]model.PriorityWord, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT agg.word, agg.occurrences, agg.sentence_count, agg.last_seen_at,
			(SELECT w.id FROM words w WHERE LOWER(w.headword) = agg.word AND w.deleted = 0`+visiblePackFilter+` ORDER BY w.id ASC LIMIT 1)
		FROM (
			SELECT sw.word AS word, COUNT(*) AS occurrences, COUNT(DISTINCT sw.sentence_id) AS sentence_count, MAX(sn.created_at) AS last_seen_at
			FROM sentence_words sw
			JOIN sentences sn ON sn.id = sw.sentence_id
			WHERE sw.user_id = ?
			GROUP BY sw.word
		) agg
		ORDER BY agg.occurrences DESC, agg.last_seen_at DESC, agg.word ASC`, userID)
	if err != nil {
		return nil, fmt.Errorf("priority words: %w", err)
	}
	candidates := []priorityWordRow{}
	for rows.Next() {
		var row priorityWordRow
		if err := rows.Scan(&row.Word, &row.Occurrences, &row.SentenceCount, &row.LastSeenAt, &row.WordID); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("scan priority word: %w", err)
		}
		candidates = append(candidates, row)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, fmt.Errorf("iterate priority words: %w", err)
	}
	_ = rows.Close()

	items := []model.PriorityWord{}
	for _, c := range candidates {
		if len(items) >= limit {
			break
		}
		// Wordbook entries for the word: the newest one supplies the display
		// fields and id; any mastered or snoozed entry hides the word.
		wbRows, werr := s.db.QueryContext(ctx,
			`SELECT id, COALESCE(translation, ''), COALESCE(phonetic, ''), status, COALESCE(snoozed_until, '')
			FROM wordbook WHERE user_id = ? AND LOWER(word) = ? ORDER BY updated_at DESC, id DESC`, userID, c.Word)
		if werr != nil {
			return nil, fmt.Errorf("priority wordbook entries: %w", werr)
		}
		var (
			wbID                 sql.NullInt64
			wbTranslation        string
			wbPhonetic           string
			wbFiltered           bool
			wbFirst              = true
		)
		for wbRows.Next() {
			var (
				id                     int64
				translation, phonetic  string
				status, snoozed        string
			)
			if serr := wbRows.Scan(&id, &translation, &phonetic, &status, &snoozed); serr != nil {
				_ = wbRows.Close()
				return nil, fmt.Errorf("scan priority wordbook entry: %w", serr)
			}
			if wbFirst {
				wbFirst = false
				wbID = sql.NullInt64{Int64: id, Valid: true}
				wbTranslation = translation
				wbPhonetic = phonetic
			}
			if status == "mastered" || (snoozed != "" && snoozed > now) {
				wbFiltered = true
			}
		}
		if rerr := wbRows.Err(); rerr != nil {
			_ = wbRows.Close()
			return nil, fmt.Errorf("iterate priority wordbook entries: %w", rerr)
		}
		_ = wbRows.Close()
		if wbFiltered {
			continue
		}

		// Dictionary word (for partOfSpeech and fallback fields) and progress.
		var (
			dictPhonetic, dictPos, dictDefinitions string
			progressState, progressDue             string
			progressSnoozed                        string
			progressFound                          bool
		)
		if c.WordID.Valid {
			err := s.db.QueryRowContext(ctx,
				`SELECT COALESCE(phonetic_uk, ''), COALESCE(part_of_speech, ''), definitions_json FROM words WHERE id = ?`,
				c.WordID.Int64).Scan(&dictPhonetic, &dictPos, &dictDefinitions)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return nil, fmt.Errorf("priority dictionary word: %w", err)
			}
			err = s.db.QueryRowContext(ctx,
				`SELECT state, due_at, COALESCE(snoozed_until, '') FROM word_progress WHERE user_id = ? AND word_id = ?`,
				userID, c.WordID.Int64).Scan(&progressState, &progressDue, &progressSnoozed)
			switch {
			case errors.Is(err, sql.ErrNoRows):
				progressFound = false
			case err != nil:
				return nil, fmt.Errorf("priority progress: %w", err)
			default:
				progressFound = true
			}
		}
		if progressFound {
			if progressState == "mastered" ||
				(progressSnoozed != "" && progressSnoozed > now) ||
				(progressState != "new" && progressDue > now) {
				continue
			}
		}

		item := model.PriorityWord{
			Word:          c.Word,
			Translation:   firstNonEmpty(wbTranslation, firstDefinitionMeaning(dictDefinitions)),
			Phonetic:      firstNonEmpty(wbPhonetic, dictPhonetic),
			PartOfSpeech:  dictPos,
			Occurrences:   c.Occurrences,
			SentenceCount: c.SentenceCount,
			LastSeenAt:    c.LastSeenAt,
		}
		if c.WordID.Valid {
			id := c.WordID.Int64
			item.WordID = &id
		}
		if wbID.Valid {
			id := wbID.Int64
			item.WordbookID = &id
		}
		items = append(items, item)
	}
	return items, nil
}

// prioritySentenceGroup is one group of sentences sharing a text_hash.
type prioritySentenceGroup struct {
	Hash        string
	Occurrences int
	LastSeenAt  string
}

func (s *Store) prioritySentences(ctx context.Context, userID int64, limit int) ([]model.PrioritySentence, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT sn.text_hash, COUNT(*) AS occurrences, MAX(sn.created_at) AS last_seen_at, MIN(sn.text) AS first_text
		FROM sentences sn
		WHERE sn.user_id = ? AND sn.text_hash <> ''
		GROUP BY sn.text_hash
		ORDER BY occurrences DESC, last_seen_at DESC, first_text ASC
		LIMIT ?`, userID, limit)
	if err != nil {
		return nil, fmt.Errorf("priority sentences: %w", err)
	}
	groups := []prioritySentenceGroup{}
	for rows.Next() {
		var (
			g         prioritySentenceGroup
			firstText string
		)
		if err := rows.Scan(&g.Hash, &g.Occurrences, &g.LastSeenAt, &firstText); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("scan priority sentence: %w", err)
		}
		groups = append(groups, g)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, fmt.Errorf("iterate priority sentences: %w", err)
	}
	_ = rows.Close()

	items := []model.PrioritySentence{}
	for _, g := range groups {
		var (
			text, translation, grammar string
			createdAt                  string
		)
		err := s.db.QueryRowContext(ctx,
			`SELECT text, translation, grammar_json, created_at FROM sentences WHERE user_id = ? AND text_hash = ? ORDER BY created_at DESC, id DESC LIMIT 1`,
			userID, g.Hash).Scan(&text, &translation, &grammar, &createdAt)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("priority sentence detail: %w", err)
		}
		items = append(items, model.PrioritySentence{
			Text:        text,
			Translation: translation,
			Occurrences: g.Occurrences,
			Grammar:     decodeJSON(grammar, []model.GrammarHit{}),
			LastSeenAt:  g.LastSeenAt,
		})
	}
	return items, nil
}
