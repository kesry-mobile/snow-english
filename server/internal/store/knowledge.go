package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/kesry-mobile/snow-english/server/internal/model"
)

// KnowledgeSentenceInput is one analyzed sentence of a knowledge import.
type KnowledgeSentenceInput struct {
	Text        string
	Translation string
	Kind        string
	WordCount   int
	Grammar     []model.GrammarHit
	Words       []string
}

// KnowledgeWordInput is one resolved word of a knowledge import. The store
// creates the matching words row (source = 'admin') in the import's pack and
// links it through knowledge_words.
type KnowledgeWordInput struct {
	Headword      string
	Frequency     int
	FirstSentence string
	PhoneticUk    string
	PhoneticUs    string
	PartOfSpeech  string
	Definitions   []model.Definition
}

// KnowledgeImportInput is the payload of CreateKnowledgeImport.
type KnowledgeImportInput struct {
	Title            string
	Level            string
	Domain           string
	Description      string
	SourceType       string
	SourceName       string
	RawText          string
	Version          string
	CreatedBy        int64
	SkippedWordCount int
	Sentences        []KnowledgeSentenceInput
	Words            []KnowledgeWordInput
	// Now overrides the creation timestamp (used by tests); empty uses
	// model.Now().
	Now string
}

const knowledgeImportColumns = `id, title, level, COALESCE(domain, ''), COALESCE(description, ''), source_type,
	COALESCE(source_name, ''), status, COALESCE(pack_code, ''), COALESCE(raw_text, ''),
	sentence_count, short_count, long_count, hard_count, word_count, skipped_word_count,
	COALESCE(version, ''), created_by, created_at, updated_at, COALESCE(published_at, '')`

func scanKnowledgeImport(sc interface{ Scan(...any) error }) (model.KnowledgeImport, error) {
	var k model.KnowledgeImport
	err := sc.Scan(&k.ID, &k.Title, &k.Level, &k.Domain, &k.Description, &k.SourceType,
		&k.SourceName, &k.Status, &k.PackCode, &k.RawText,
		&k.SentenceCount, &k.ShortCount, &k.LongCount, &k.HardCount, &k.WordCount, &k.SkippedWordCount,
		&k.Version, &k.CreatedBy, &k.CreatedAt, &k.UpdatedAt, &k.PublishedAt)
	if err != nil {
		return model.KnowledgeImport{}, err
	}
	return k, nil
}

// CreateKnowledgeImport persists an analyzed import, its sentences, a hidden
// word pack (code knowledge-<id>, visible = 0) holding the resolved words, and
// the knowledge_words links, all in one transaction. It returns the created
// import summary.
func (s *Store) CreateKnowledgeImport(ctx context.Context, in KnowledgeImportInput) (model.KnowledgeImport, error) {
	now := in.Now
	if now == "" {
		now = model.Now()
	}
	version := in.Version
	if version == "" {
		version = now
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.KnowledgeImport{}, fmt.Errorf("begin create import: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	shortCount, longCount, hardCount := 0, 0, 0
	for _, sentence := range in.Sentences {
		switch sentence.Kind {
		case "short":
			shortCount++
		case "long":
			longCount++
		case "hard":
			hardCount++
		}
	}
	wordCount := len(in.Words)

	res, err := tx.ExecContext(ctx,
		`INSERT INTO knowledge_imports(title, level, domain, description, source_type, source_name, status, pack_code, raw_text,
			sentence_count, short_count, long_count, hard_count, word_count, skipped_word_count, version, created_by, created_at, updated_at, published_at)
		VALUES(?, ?, ?, ?, ?, ?, 'draft', '', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '')`,
		in.Title, in.Level, in.Domain, in.Description, in.SourceType, in.SourceName, in.RawText,
		len(in.Sentences), shortCount, longCount, hardCount, wordCount, in.SkippedWordCount, version, in.CreatedBy, now, now)
	if err != nil {
		return model.KnowledgeImport{}, fmt.Errorf("insert knowledge import: %w", err)
	}
	importID, err := res.LastInsertId()
	if err != nil {
		return model.KnowledgeImport{}, fmt.Errorf("knowledge import id: %w", err)
	}
	packCode := fmt.Sprintf("knowledge-%d", importID)
	if _, err := tx.ExecContext(ctx, `UPDATE knowledge_imports SET pack_code = ? WHERE id = ?`, packCode, importID); err != nil {
		return model.KnowledgeImport{}, fmt.Errorf("set knowledge import pack code: %w", err)
	}

	var maxSort int
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(sort_order), 0) FROM word_packs`).Scan(&maxSort); err != nil {
		return model.KnowledgeImport{}, fmt.Errorf("knowledge pack sort order: %w", err)
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO word_packs(code, name, description, level, version, sort_order, visible, updated_at)
		VALUES(?, ?, ?, ?, ?, ?, 0, ?)`,
		packCode, in.Title, in.Description, in.Level, version, maxSort+1, now); err != nil {
		return model.KnowledgeImport{}, fmt.Errorf("insert knowledge pack: %w", err)
	}

	tags := []string{"import", in.Level}
	if in.Domain != "" {
		tags = append(tags, in.Domain)
	}
	for _, w := range in.Words {
		wres, werr := tx.ExecContext(ctx,
			`INSERT INTO words(pack_code, headword, phonetic_uk, phonetic_us, part_of_speech, definitions_json, phrases_json, tags_json, difficulty, audio_url, version, source, deleted, created_at, updated_at)
			VALUES(?, ?, ?, ?, ?, ?, '[]', ?, 3, '', ?, 'admin', 0, ?, ?)`,
			packCode, w.Headword, w.PhoneticUk, w.PhoneticUs, w.PartOfSpeech,
			encodeJSON(nonNilSlice(w.Definitions)), encodeJSON(tags), version, now, now)
		if werr != nil {
			return model.KnowledgeImport{}, fmt.Errorf("insert knowledge word %s: %w", w.Headword, werr)
		}
		wordID, werr := wres.LastInsertId()
		if werr != nil {
			return model.KnowledgeImport{}, fmt.Errorf("knowledge word id %s: %w", w.Headword, werr)
		}
		if _, werr := tx.ExecContext(ctx,
			`INSERT INTO knowledge_words(import_id, word_id, headword, frequency, first_sentence, created_at)
			VALUES(?, ?, ?, ?, ?, ?)`,
			importID, wordID, w.Headword, w.Frequency, w.FirstSentence, now); werr != nil {
			return model.KnowledgeImport{}, fmt.Errorf("insert knowledge_words %s: %w", w.Headword, werr)
		}
	}

	for i, sentence := range in.Sentences {
		if _, serr := tx.ExecContext(ctx,
			`INSERT INTO knowledge_sentences(import_id, position, text, translation, kind, word_count, grammar_json, words_json, created_at)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			importID, i, sentence.Text, sentence.Translation, sentence.Kind, sentence.WordCount,
			encodeJSON(nonNilSlice(sentence.Grammar)), encodeJSON(nonNilSlice(sentence.Words)), now); serr != nil {
			return model.KnowledgeImport{}, fmt.Errorf("insert knowledge sentence %d: %w", i, serr)
		}
	}

	if err := tx.Commit(); err != nil {
		return model.KnowledgeImport{}, fmt.Errorf("commit create import: %w", err)
	}
	committed = true
	return s.GetKnowledgeImport(ctx, importID)
}

// GetKnowledgeImport returns one import (any status), or ErrNotFound.
func (s *Store) GetKnowledgeImport(ctx context.Context, id int64) (model.KnowledgeImport, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+knowledgeImportColumns+` FROM knowledge_imports WHERE id = ?`, id)
	k, err := scanKnowledgeImport(row)
	if errors.Is(err, sql.ErrNoRows) {
		return model.KnowledgeImport{}, ErrNotFound
	}
	if err != nil {
		return model.KnowledgeImport{}, fmt.Errorf("select knowledge import: %w", err)
	}
	return k, nil
}

// ListKnowledgeImports returns imports ordered by id descending, optionally
// filtered by status and level. beforeID > 0 returns rows with id < beforeID
// (the next page). It returns the page and whether more rows exist.
func (s *Store) ListKnowledgeImports(ctx context.Context, status, level string, beforeID int64, limit int) ([]model.KnowledgeImport, bool, error) {
	q := `SELECT ` + knowledgeImportColumns + ` FROM knowledge_imports WHERE 1 = 1`
	args := []any{}
	if status != "" {
		q += ` AND status = ?`
		args = append(args, status)
	}
	if level != "" {
		q += ` AND level = ?`
		args = append(args, level)
	}
	if beforeID > 0 {
		q += ` AND id < ?`
		args = append(args, beforeID)
	}
	q += ` ORDER BY id DESC LIMIT ?`
	args = append(args, limit+1)

	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, false, fmt.Errorf("list knowledge imports: %w", err)
	}
	defer rows.Close()
	items := []model.KnowledgeImport{}
	for rows.Next() {
		k, err := scanKnowledgeImport(rows)
		if err != nil {
			return nil, false, fmt.Errorf("scan knowledge import: %w", err)
		}
		items = append(items, k)
	}
	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("iterate knowledge imports: %w", err)
	}
	hasMore := false
	if len(items) > limit {
		hasMore = true
		items = items[:limit]
	}
	return items, hasMore, nil
}

// ListPublishedKnowledge returns published imports ordered by published_at
// descending and id descending, optionally filtered by level. cursor marks the
// last row of the previous page (published_at, id).
func (s *Store) ListPublishedKnowledge(ctx context.Context, level string, cursor *Cursor, limit int) ([]model.KnowledgeImport, bool, error) {
	q := `SELECT ` + knowledgeImportColumns + ` FROM knowledge_imports WHERE status = 'published'`
	args := []any{}
	if level != "" {
		q += ` AND level = ?`
		args = append(args, level)
	}
	if cursor != nil {
		q += ` AND (published_at < ? OR (published_at = ? AND id < ?))`
		args = append(args, cursor.UpdatedAt, cursor.UpdatedAt, cursor.ID)
	}
	q += ` ORDER BY published_at DESC, id DESC LIMIT ?`
	args = append(args, limit+1)

	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, false, fmt.Errorf("list published knowledge: %w", err)
	}
	defer rows.Close()
	items := []model.KnowledgeImport{}
	for rows.Next() {
		k, err := scanKnowledgeImport(rows)
		if err != nil {
			return nil, false, fmt.Errorf("scan published knowledge: %w", err)
		}
		items = append(items, k)
	}
	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("iterate published knowledge: %w", err)
	}
	hasMore := false
	if len(items) > limit {
		hasMore = true
		items = items[:limit]
	}
	return items, hasMore, nil
}

// ListKnowledgeSentences returns the sentences of an import ordered by
// position, optionally filtered by kind. afterPosition < 0 starts at the first
// sentence; otherwise only rows with position > afterPosition are returned.
func (s *Store) ListKnowledgeSentences(ctx context.Context, importID int64, kind string, afterPosition int64, limit int) ([]model.KnowledgeSentence, bool, error) {
	q := `SELECT id, position, text, COALESCE(translation, ''), kind, word_count, grammar_json, words_json
		FROM knowledge_sentences WHERE import_id = ?`
	args := []any{importID}
	if kind != "" {
		q += ` AND kind = ?`
		args = append(args, kind)
	}
	if afterPosition >= 0 {
		q += ` AND position > ?`
		args = append(args, afterPosition)
	}
	q += ` ORDER BY position ASC LIMIT ?`
	args = append(args, limit+1)

	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, false, fmt.Errorf("list knowledge sentences: %w", err)
	}
	defer rows.Close()
	items := []model.KnowledgeSentence{}
	for rows.Next() {
		var (
			it           model.KnowledgeSentence
			grammar, wds string
		)
		if err := rows.Scan(&it.ID, &it.Position, &it.Text, &it.Translation, &it.Kind, &it.WordCount, &grammar, &wds); err != nil {
			return nil, false, fmt.Errorf("scan knowledge sentence: %w", err)
		}
		it.Grammar = decodeJSON(grammar, []model.GrammarHit{})
		it.Words = decodeJSON(wds, []string{})
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("iterate knowledge sentences: %w", err)
	}
	hasMore := false
	if len(items) > limit {
		hasMore = true
		items = items[:limit]
	}
	return items, hasMore, nil
}

// ListKnowledgeWords returns the words of an import ordered by frequency
// descending and insertion order (first appearance) ascending. q filters on a
// case-insensitive headword substring. afterID > 0 continues after the
// (afterFrequency, afterID) cursor.
func (s *Store) ListKnowledgeWords(ctx context.Context, importID int64, q string, afterFrequency int, afterID int64, limit int) ([]model.KnowledgeWord, bool, error) {
	query := `SELECT kw.id, kw.word_id, kw.headword, kw.frequency, COALESCE(kw.first_sentence, ''),
			COALESCE(w.phonetic_uk, ''), COALESCE(w.phonetic_us, ''), COALESCE(w.part_of_speech, ''), COALESCE(w.definitions_json, '[]')
		FROM knowledge_words kw LEFT JOIN words w ON w.id = kw.word_id
		WHERE kw.import_id = ?`
	args := []any{importID}
	if q != "" {
		query += ` AND LOWER(kw.headword) LIKE ? ESCAPE '\'`
		args = append(args, "%"+escapeLike(strings.ToLower(q))+"%")
	}
	if afterID > 0 {
		query += ` AND (kw.frequency < ? OR (kw.frequency = ? AND kw.id > ?))`
		args = append(args, afterFrequency, afterFrequency, afterID)
	}
	query += ` ORDER BY kw.frequency DESC, kw.id ASC LIMIT ?`
	args = append(args, limit+1)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, false, fmt.Errorf("list knowledge words: %w", err)
	}
	defer rows.Close()
	items := []model.KnowledgeWord{}
	for rows.Next() {
		var (
			it  model.KnowledgeWord
			def string
		)
		if err := rows.Scan(&it.ID, &it.WordID, &it.Headword, &it.Frequency, &it.FirstSentence,
			&it.PhoneticUk, &it.PhoneticUs, &it.PartOfSpeech, &def); err != nil {
			return nil, false, fmt.Errorf("scan knowledge word: %w", err)
		}
		it.Definitions = decodeJSON(def, []model.Definition{})
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("iterate knowledge words: %w", err)
	}
	hasMore := false
	if len(items) > limit {
		hasMore = true
		items = items[:limit]
	}
	return items, hasMore, nil
}

// FindWordsByHeadword returns the visible (deleted = 0) words matching any of
// the given headwords, keyed by headword. When several rows share a headword,
// seed rows win and the lowest id is kept. Used to reuse existing definitions
// when importing knowledge documents.
func (s *Store) FindWordsByHeadword(ctx context.Context, headwords []string) (map[string]model.Word, error) {
	out := map[string]model.Word{}
	if len(headwords) == 0 {
		return out, nil
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(headwords)), ",")
	args := make([]any, 0, len(headwords))
	for _, h := range headwords {
		args = append(args, h)
	}
	q := `SELECT ` + wordColumns + ` FROM words WHERE deleted = 0 AND headword IN (` + placeholders + `)
		ORDER BY CASE WHEN COALESCE(source, 'seed') = 'seed' THEN 0 ELSE 1 END, id ASC`
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("find words by headword: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		w, err := scanWord(rows)
		if err != nil {
			return nil, fmt.Errorf("scan word by headword: %w", err)
		}
		if _, ok := out[w.Headword]; !ok {
			out[w.Headword] = w
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate words by headword: %w", err)
	}
	return out, nil
}

// PublishKnowledgeImport marks a draft import as published and makes its word
// pack visible (visible = 1) in one transaction. Publishing an already
// published import is a no-op that returns the current summary. The import's
// version (and the pack version) is not changed so downloaded clients do not
// re-download the pack.
func (s *Store) PublishKnowledgeImport(ctx context.Context, id int64) (model.KnowledgeImport, error) {
	now := model.Now()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.KnowledgeImport{}, fmt.Errorf("begin publish import: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()
	var (
		status   string
		packCode string
	)
	err = tx.QueryRowContext(ctx, `SELECT status, COALESCE(pack_code, '') FROM knowledge_imports WHERE id = ?`, id).Scan(&status, &packCode)
	if errors.Is(err, sql.ErrNoRows) {
		return model.KnowledgeImport{}, ErrNotFound
	}
	if err != nil {
		return model.KnowledgeImport{}, fmt.Errorf("lookup knowledge import: %w", err)
	}
	if status != model.KnowledgePublished {
		if _, err := tx.ExecContext(ctx,
			`UPDATE knowledge_imports SET status = 'published', published_at = ?, updated_at = ? WHERE id = ?`,
			now, now, id); err != nil {
			return model.KnowledgeImport{}, fmt.Errorf("publish knowledge import: %w", err)
		}
		if packCode != "" {
			if _, err := tx.ExecContext(ctx,
				`UPDATE word_packs SET visible = 1, updated_at = ? WHERE code = ?`, now, packCode); err != nil {
				return model.KnowledgeImport{}, fmt.Errorf("show knowledge pack: %w", err)
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return model.KnowledgeImport{}, fmt.Errorf("commit publish import: %w", err)
	}
	committed = true
	return s.GetKnowledgeImport(ctx, id)
}

// UnpublishKnowledgeImport moves a published import back to draft and hides
// its word pack (visible = 0) in one transaction. Unpublishing a draft import
// is a no-op that returns the current summary.
func (s *Store) UnpublishKnowledgeImport(ctx context.Context, id int64) (model.KnowledgeImport, error) {
	now := model.Now()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.KnowledgeImport{}, fmt.Errorf("begin unpublish import: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()
	var (
		status   string
		packCode string
	)
	err = tx.QueryRowContext(ctx, `SELECT status, COALESCE(pack_code, '') FROM knowledge_imports WHERE id = ?`, id).Scan(&status, &packCode)
	if errors.Is(err, sql.ErrNoRows) {
		return model.KnowledgeImport{}, ErrNotFound
	}
	if err != nil {
		return model.KnowledgeImport{}, fmt.Errorf("lookup knowledge import: %w", err)
	}
	if status != model.KnowledgeDraft {
		if _, err := tx.ExecContext(ctx,
			`UPDATE knowledge_imports SET status = 'draft', published_at = '', updated_at = ? WHERE id = ?`,
			now, id); err != nil {
			return model.KnowledgeImport{}, fmt.Errorf("unpublish knowledge import: %w", err)
		}
		if packCode != "" {
			if _, err := tx.ExecContext(ctx,
				`UPDATE word_packs SET visible = 0, updated_at = ? WHERE code = ?`, now, packCode); err != nil {
				return model.KnowledgeImport{}, fmt.Errorf("hide knowledge pack: %w", err)
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return model.KnowledgeImport{}, fmt.Errorf("commit unpublish import: %w", err)
	}
	committed = true
	return s.GetKnowledgeImport(ctx, id)
}

// DeleteKnowledgeImport removes an import, its sentences and word links, its
// word pack and words, and any word_progress rows of those words. It returns
// ErrNotFound when the import does not exist.
func (s *Store) DeleteKnowledgeImport(ctx context.Context, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin delete import: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()
	var packCode string
	err = tx.QueryRowContext(ctx, `SELECT COALESCE(pack_code, '') FROM knowledge_imports WHERE id = ?`, id).Scan(&packCode)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("lookup knowledge import: %w", err)
	}
	if packCode != "" {
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM word_progress WHERE word_id IN (SELECT id FROM words WHERE pack_code = ?)`, packCode); err != nil {
			return fmt.Errorf("delete knowledge word progress: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM words WHERE pack_code = ?`, packCode); err != nil {
			return fmt.Errorf("delete knowledge words: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM word_packs WHERE code = ?`, packCode); err != nil {
			return fmt.Errorf("delete knowledge pack: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM knowledge_words WHERE import_id = ?`, id); err != nil {
		return fmt.Errorf("delete knowledge word links: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM knowledge_sentences WHERE import_id = ?`, id); err != nil {
		return fmt.Errorf("delete knowledge sentences: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM knowledge_imports WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete knowledge import: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit delete import: %w", err)
	}
	committed = true
	return nil
}
