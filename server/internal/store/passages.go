package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/kesry-mobile/snow-english/server/internal/model"
)

// previewRunes is the maximum length of a passage preview in list responses.
const previewRunes = 120

// ErrPassageExists is returned by CreatePassage when the (user_id, client_id)
// pair already exists (for example because of a concurrent duplicate sync).
var ErrPassageExists = errors.New("passage exists")

// PassageSentenceInput is the analyzed form of one sentence to persist.
type PassageSentenceInput struct {
	Position       int
	Text           string
	Translation    string
	Grammar        []model.GrammarHit
	Words          []string
	MatchedWordIDs []int64
}

// AutoCollectWord is a content word candidate for automatic wordbook
// collection.
type AutoCollectWord struct {
	Word        string
	Context     string
	Translation string
}

// PassageRecord holds the passage-level columns to persist.
type PassageRecord struct {
	Kind          string
	Title         string
	SourceURL     string
	Translation   string
	SentenceCount int
	WordCount     int
	GrammarCount  int
}

// CreatePassage persists a passage, its sentences and sentence_words rows and
// optionally auto-collects words into the user's wordbook, all in one
// transaction.
//
// Auto-collection skips any word that already exists in the wordbook
// (case-insensitive) and inserts new ones with client_id "auto:<lemma>",
// source "extension" and status "new". It returns the new passage id, the
// sentence ids in input order and the number of newly collected words.
func (s *Store) CreatePassage(ctx context.Context, userID int64, clientID string, rec PassageRecord, sentences []PassageSentenceInput, autoWords []AutoCollectWord, now string) (passageID int64, sentenceIDs []int64, collected int, err error) {
	if now == "" {
		now = model.Now()
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, nil, 0, fmt.Errorf("begin passage create: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	res, err := tx.ExecContext(ctx,
		`INSERT INTO passages(user_id, client_id, kind, title, source_url, translation, sentence_count, word_count, grammar_count, created_at, updated_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		userID, clientID, rec.Kind, rec.Title, rec.SourceURL, rec.Translation,
		rec.SentenceCount, rec.WordCount, rec.GrammarCount, now, now)
	if err != nil {
		if isUniqueViolation(err) {
			err = ErrPassageExists
			return 0, nil, 0, err
		}
		return 0, nil, 0, fmt.Errorf("insert passage: %w", err)
	}
	passageID, err = res.LastInsertId()
	if err != nil {
		return 0, nil, 0, fmt.Errorf("passage id: %w", err)
	}

	sentenceIDs = make([]int64, 0, len(sentences))
	for _, sn := range sentences {
		sres, ierr := tx.ExecContext(ctx,
			`INSERT INTO sentences(passage_id, user_id, position, text, translation, grammar_json, words_json, matched_word_ids_json, text_hash, created_at)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			passageID, userID, sn.Position, sn.Text, sn.Translation,
			encodeJSON(sn.Grammar), encodeJSON(sn.Words), encodeJSON(sn.MatchedWordIDs), model.TextHash(sn.Text), now)
		if ierr != nil {
			return 0, nil, 0, fmt.Errorf("insert sentence: %w", ierr)
		}
		sentenceID, ierr := sres.LastInsertId()
		if ierr != nil {
			return 0, nil, 0, fmt.Errorf("sentence id: %w", ierr)
		}
		sentenceIDs = append(sentenceIDs, sentenceID)
		for _, word := range sn.Words {
			if _, werr := tx.ExecContext(ctx,
				`INSERT INTO sentence_words(sentence_id, user_id, word, created_at) VALUES(?, ?, ?, ?)`,
				sentenceID, userID, word, now); werr != nil {
				return 0, nil, 0, fmt.Errorf("insert sentence word: %w", werr)
			}
		}
	}

	if len(autoWords) > 0 {
		existing := make(map[string]struct{})
		rows, qerr := tx.QueryContext(ctx, `SELECT LOWER(word) FROM wordbook WHERE user_id = ?`, userID)
		if qerr != nil {
			return 0, nil, 0, fmt.Errorf("load wordbook words: %w", qerr)
		}
		for rows.Next() {
			var w string
			if serr := rows.Scan(&w); serr != nil {
				_ = rows.Close()
				return 0, nil, 0, fmt.Errorf("scan wordbook word: %w", serr)
			}
			existing[w] = struct{}{}
		}
		if rerr := rows.Err(); rerr != nil {
			_ = rows.Close()
			return 0, nil, 0, fmt.Errorf("iterate wordbook words: %w", rerr)
		}
		_ = rows.Close()

		for _, aw := range autoWords {
			word := strings.TrimSpace(aw.Word)
			if word == "" {
				continue
			}
			key := strings.ToLower(word)
			if _, ok := existing[key]; ok {
				continue
			}
			wres, ierr := tx.ExecContext(ctx,
				`INSERT OR IGNORE INTO wordbook(user_id, client_id, word, translation, phonetic, context, source_url, source, status, created_at, updated_at)
				VALUES(?, ?, ?, ?, '', ?, '', 'extension', 'new', ?, ?)`,
				userID, "auto:"+word, word, aw.Translation, aw.Context, now, now)
			if ierr != nil {
				return 0, nil, 0, fmt.Errorf("auto-collect word: %w", ierr)
			}
			if n, aerr := wres.RowsAffected(); aerr == nil && n > 0 {
				collected++
				existing[key] = struct{}{}
			}
		}
	}

	if err = tx.Commit(); err != nil {
		return 0, nil, 0, fmt.Errorf("commit passage create: %w", err)
	}
	return passageID, sentenceIDs, collected, nil
}

const passageColumns = `id, client_id, kind, title, source_url, translation, sentence_count, word_count, grammar_count, created_at, updated_at`

func (s *Store) passageDetail(ctx context.Context, row *sql.Row) (model.PassageDetail, error) {
	var d model.PassageDetail
	err := row.Scan(&d.ID, &d.ClientID, &d.Kind, &d.Title, &d.SourceURL, &d.Translation,
		&d.SentenceCount, &d.WordCount, &d.GrammarCount, &d.CreatedAt, &d.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return model.PassageDetail{}, ErrNotFound
	}
	if err != nil {
		return model.PassageDetail{}, fmt.Errorf("select passage: %w", err)
	}
	sentences, err := s.listSentences(ctx, d.ID)
	if err != nil {
		return model.PassageDetail{}, err
	}
	d.Sentences = sentences
	if len(sentences) > 0 {
		d.Preview = truncatePreview(sentences[0].Text)
	}
	return d, nil
}

func (s *Store) listSentences(ctx context.Context, passageID int64) ([]model.SentenceDetail, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, text, translation, grammar_json, words_json, matched_word_ids_json
		FROM sentences WHERE passage_id = ? ORDER BY position ASC, id ASC`, passageID)
	if err != nil {
		return nil, fmt.Errorf("list sentences: %w", err)
	}
	defer rows.Close()
	items := []model.SentenceDetail{}
	for rows.Next() {
		var (
			it                 model.SentenceDetail
			grammar, words, id string
		)
		if err := rows.Scan(&it.ID, &it.Text, &it.Translation, &grammar, &words, &id); err != nil {
			return nil, fmt.Errorf("scan sentence: %w", err)
		}
		it.Grammar = decodeJSON(grammar, []model.GrammarHit{})
		it.Words = decodeJSON(words, []string{})
		it.MatchedWordIDs = decodeJSON(id, []int64{})
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate sentences: %w", err)
	}
	return items, nil
}

func truncatePreview(text string) string {
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) <= previewRunes {
		return text
	}
	runes := []rune(text)
	return string(runes[:previewRunes]) + "…"
}

// GetPassage returns a passage with its full analysis for userID.
func (s *Store) GetPassage(ctx context.Context, userID, id int64) (model.PassageDetail, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT `+passageColumns+` FROM passages WHERE id = ? AND user_id = ?`, id, userID)
	return s.passageDetail(ctx, row)
}

// GetPassageByClientID returns a user's passage by its client id.
func (s *Store) GetPassageByClientID(ctx context.Context, userID int64, clientID string) (model.PassageDetail, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT `+passageColumns+` FROM passages WHERE user_id = ? AND client_id = ?`, userID, clientID)
	return s.passageDetail(ctx, row)
}

// ListPassages returns a user's saved passages ordered by updated_at
// descending (newest first), optionally filtered by kind and positioned after
// cursor.
func (s *Store) ListPassages(ctx context.Context, userID int64, kind string, cursor *Cursor, limit int) ([]model.PassageSummary, bool, error) {
	q := `SELECT p.id, p.kind, p.title, p.source_url, p.sentence_count, p.word_count, p.grammar_count, p.created_at, p.updated_at,
		COALESCE((SELECT sn.text FROM sentences sn WHERE sn.passage_id = p.id ORDER BY sn.position ASC, sn.id ASC LIMIT 1), '')
		FROM passages p WHERE p.user_id = ?`
	args := []any{userID}
	if kind != "" {
		q += ` AND p.kind = ?`
		args = append(args, kind)
	}
	if cursor != nil {
		q += ` AND (p.updated_at < ? OR (p.updated_at = ? AND p.id < ?))`
		args = append(args, cursor.UpdatedAt, cursor.UpdatedAt, cursor.ID)
	}
	q += ` ORDER BY p.updated_at DESC, p.id DESC LIMIT ?`
	args = append(args, limit+1)

	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, false, fmt.Errorf("list passages: %w", err)
	}
	defer rows.Close()
	items := []model.PassageSummary{}
	for rows.Next() {
		var (
			it    model.PassageSummary
			first string
		)
		if err := rows.Scan(&it.ID, &it.Kind, &it.Title, &it.SourceURL, &it.SentenceCount, &it.WordCount,
			&it.GrammarCount, &it.CreatedAt, &it.UpdatedAt, &first); err != nil {
			return nil, false, fmt.Errorf("scan passage: %w", err)
		}
		it.Preview = truncatePreview(first)
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("iterate passages: %w", err)
	}
	hasMore := false
	if len(items) > limit {
		hasMore = true
		items = items[:limit]
	}
	return items, hasMore, nil
}

// ListExamples returns sentences saved by userID that contain the normalized
// word, most repeated first (then newest first). Each item carries the number
// of the user's sentences with the same normalized text.
func (s *Store) ListExamples(ctx context.Context, userID int64, lemma string, limit int) ([]model.ExampleItem, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT sn.id, sn.passage_id, sn.text, sn.translation, sn.grammar_json, p.source_url, sn.created_at,
			CASE WHEN sn.text_hash = '' THEN 1
				ELSE (SELECT COUNT(*) FROM sentences s2 WHERE s2.user_id = sn.user_id AND s2.text_hash = sn.text_hash)
			END AS occurrences
		FROM sentence_words sw
		JOIN sentences sn ON sn.id = sw.sentence_id
		JOIN passages p ON p.id = sn.passage_id
		WHERE sw.user_id = ? AND sw.word = ?
		ORDER BY occurrences DESC, sn.created_at DESC, sn.id DESC
		LIMIT ?`, userID, lemma, limit)
	if err != nil {
		return nil, fmt.Errorf("list examples: %w", err)
	}
	defer rows.Close()
	items := []model.ExampleItem{}
	for rows.Next() {
		var (
			it      model.ExampleItem
			grammar string
		)
		if err := rows.Scan(&it.SentenceID, &it.PassageID, &it.Text, &it.Translation, &grammar, &it.SourceURL, &it.CreatedAt, &it.Occurrences); err != nil {
			return nil, fmt.Errorf("scan example: %w", err)
		}
		it.Grammar = decodeJSON(grammar, []model.GrammarHit{})
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate examples: %w", err)
	}
	return items, nil
}

// LookupWords returns visible (not soft-deleted) dictionary words matching the
// given headwords (case-insensitive), keyed by lowercased headword and ordered
// by id. The same headword may exist in several packs.
func (s *Store) LookupWords(ctx context.Context, headwords []string) (map[string][]model.Word, error) {
	out := make(map[string][]model.Word)
	seen := make(map[string]struct{}, len(headwords))
	keys := make([]string, 0, len(headwords))
	for _, h := range headwords {
		k := strings.ToLower(strings.TrimSpace(h))
		if k == "" {
			continue
		}
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		keys = append(keys, k)
	}
	const chunkSize = 400
	for start := 0; start < len(keys); start += chunkSize {
		end := start + chunkSize
		if end > len(keys) {
			end = len(keys)
		}
		part := keys[start:end]
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(part)), ",")
		q := `SELECT ` + wordColumns + ` FROM words WHERE LOWER(headword) IN (` + placeholders + `) AND deleted = 0 ORDER BY id ASC`
		args := make([]any, len(part))
		for i, k := range part {
			args[i] = k
		}
		rows, err := s.db.QueryContext(ctx, q, args...)
		if err != nil {
			return nil, fmt.Errorf("lookup words: %w", err)
		}
		for rows.Next() {
			w, werr := scanWord(rows)
			if werr != nil {
				_ = rows.Close()
				return nil, fmt.Errorf("scan word: %w", werr)
			}
			key := strings.ToLower(w.Headword)
			out[key] = append(out[key], w)
		}
		if rerr := rows.Err(); rerr != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("iterate words: %w", rerr)
		}
		_ = rows.Close()
	}
	return out, nil
}
