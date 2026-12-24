package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/kesry-mobile/snow-english/server/internal/model"
	"github.com/kesry-mobile/snow-english/server/internal/store"
)

func sampleKnowledgeInput(title string) store.KnowledgeImportInput {
	return store.KnowledgeImportInput{
		Title:            title,
		Level:            "senior",
		Domain:           "科技",
		Description:      "科技英语精选",
		SourceType:       "text",
		SourceName:       "",
		RawText:          "They abandoned the plan yesterday. Students often read books in the school library every day.",
		Version:          t1,
		CreatedBy:        7,
		SkippedWordCount: 2,
		Now:              t1,
		Sentences: []store.KnowledgeSentenceInput{
			{
				Text:      "They abandoned the plan yesterday.",
				Kind:      "short",
				WordCount: 6,
				Grammar: []model.GrammarHit{{
					Code: "past_simple", Label: "一般过去时", Explanation: "…", Evidence: "abandoned",
				}},
				Words: []string{"abandon", "plan", "yesterday"},
			},
			{
				Text:      "Students often read books in the school library every day.",
				Kind:      "long",
				WordCount: 10,
				Grammar:   []model.GrammarHit{},
				Words:     []string{"student", "read", "book", "school", "library", "day"},
			},
		},
		Words: []store.KnowledgeWordInput{
			{
				Headword:      "abandon",
				Frequency:     2,
				FirstSentence: "They abandoned the plan yesterday.",
				PhoneticUk:    "əˈbændən",
				PartOfSpeech:  "v.",
				Definitions: []model.Definition{{
					Pos: "v.", Meaning: "放弃", Example: "They abandoned the plan yesterday.", ExampleZh: "",
				}},
			},
			{
				Headword:      "plan",
				Frequency:     1,
				FirstSentence: "They abandoned the plan yesterday.",
				Definitions:   []model.Definition{{Pos: "", Meaning: "n. 计划"}},
			},
			{
				Headword:      "library",
				Frequency:     1,
				FirstSentence: "Students often read books in the school library every day.",
				Definitions:   []model.Definition{{Pos: "", Meaning: "n. 图书馆"}},
			},
		},
	}
}

func TestCreateKnowledgeImportAndLists(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()

	created, err := st.CreateKnowledgeImport(ctx, sampleKnowledgeInput("科技英语精选"))
	if err != nil {
		t.Fatalf("CreateKnowledgeImport: %v", err)
	}
	if created.ID != 1 {
		t.Fatalf("id = %d, want 1", created.ID)
	}
	if created.PackCode != "knowledge-1" {
		t.Fatalf("packCode = %q, want knowledge-1", created.PackCode)
	}
	if created.Status != model.KnowledgeDraft {
		t.Fatalf("status = %q, want draft", created.Status)
	}
	if created.PublishedAt != "" {
		t.Fatalf("publishedAt = %q, want empty", created.PublishedAt)
	}
	if created.SentenceCount != 2 || created.ShortCount != 1 || created.LongCount != 1 || created.HardCount != 0 {
		t.Fatalf("sentence counts = %d/%d/%d/%d, want 2/1/1/0",
			created.SentenceCount, created.ShortCount, created.LongCount, created.HardCount)
	}
	if created.WordCount != 3 || created.SkippedWordCount != 2 {
		t.Fatalf("word counts = %d/%d, want 3/2", created.WordCount, created.SkippedWordCount)
	}
	if created.Version != t1 || created.CreatedAt != t1 || created.UpdatedAt != t1 {
		t.Fatalf("timestamps = version %q created %q updated %q, want %q", created.Version, created.CreatedAt, created.UpdatedAt, t1)
	}

	// The import pack is hidden until published.
	packs, err := st.ListPacks(ctx)
	if err != nil {
		t.Fatalf("ListPacks: %v", err)
	}
	if len(packs) != 0 {
		t.Fatalf("ListPacks returned %d packs, want 0 (hidden import pack)", len(packs))
	}
	pack, err := st.GetPack(ctx, created.PackCode)
	if err != nil {
		t.Fatalf("GetPack: %v", err)
	}
	if pack.Visible {
		t.Fatalf("import pack Visible = true, want false")
	}
	if pack.Version != t1 || pack.Level != "senior" || pack.Name != "科技英语精选" {
		t.Fatalf("import pack = %+v", pack)
	}
	adminPacks, err := st.ListAdminPacks(ctx)
	if err != nil {
		t.Fatalf("ListAdminPacks: %v", err)
	}
	if len(adminPacks) != 1 || adminPacks[0].Code != created.PackCode || adminPacks[0].Visible {
		t.Fatalf("ListAdminPacks = %+v, want the hidden import pack", adminPacks)
	}

	// Words are stored in the import pack with source admin and import tags.
	words, hasMore, err := st.ListKnowledgeWords(ctx, created.ID, "", 0, 0, 50)
	if err != nil {
		t.Fatalf("ListKnowledgeWords: %v", err)
	}
	if hasMore || len(words) != 3 {
		t.Fatalf("ListKnowledgeWords = %d words (hasMore=%v), want 3", len(words), hasMore)
	}
	if words[0].Headword != "abandon" || words[0].Frequency != 2 {
		t.Fatalf("first word = %+v, want abandon frequency 2", words[0])
	}
	if words[0].WordID == 0 || words[0].PartOfSpeech != "v." || words[0].PhoneticUk != "əˈbændən" {
		t.Fatalf("first word details = %+v", words[0])
	}
	if len(words[0].Definitions) != 1 || words[0].Definitions[0].Meaning != "放弃" {
		t.Fatalf("first word definitions = %+v", words[0].Definitions)
	}
	// Words of a draft import belong to a hidden pack: the public GetWord does
	// not return them, the admin view does.
	if _, err := st.GetWord(ctx, words[0].WordID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("GetWord(draft word) error = %v, want ErrNotFound", err)
	}
	stored, err := st.GetAdminWord(ctx, words[0].WordID)
	if err != nil {
		t.Fatalf("GetAdminWord: %v", err)
	}
	if stored.Source != model.SourceAdmin || stored.Version != t1 || stored.PackCode != created.PackCode {
		t.Fatalf("stored word = %+v", stored)
	}
	if stored.Difficulty != 3 {
		t.Fatalf("stored word difficulty = %d, want 3", stored.Difficulty)
	}
	wantTags := []string{"import", "senior", "科技"}
	if len(stored.Tags) != len(wantTags) {
		t.Fatalf("stored word tags = %v, want %v", stored.Tags, wantTags)
	}
	for i := range wantTags {
		if stored.Tags[i] != wantTags[i] {
			t.Fatalf("stored word tags = %v, want %v", stored.Tags, wantTags)
		}
	}

	// Sentences keep order, kind and JSON payloads.
	sentences, hasMore, err := st.ListKnowledgeSentences(ctx, created.ID, "", -1, 50)
	if err != nil {
		t.Fatalf("ListKnowledgeSentences: %v", err)
	}
	if hasMore || len(sentences) != 2 {
		t.Fatalf("ListKnowledgeSentences = %d (hasMore=%v), want 2", len(sentences), hasMore)
	}
	if sentences[0].Position != 0 || sentences[0].Kind != "short" || sentences[0].WordCount != 6 {
		t.Fatalf("first sentence = %+v", sentences[0])
	}
	if len(sentences[0].Grammar) != 1 || sentences[0].Grammar[0].Code != "past_simple" {
		t.Fatalf("first sentence grammar = %+v", sentences[0].Grammar)
	}
	if len(sentences[0].Words) != 3 || sentences[0].Words[0] != "abandon" {
		t.Fatalf("first sentence words = %v", sentences[0].Words)
	}
	if sentences[1].Position != 1 || sentences[1].Kind != "long" {
		t.Fatalf("second sentence = %+v", sentences[1])
	}
}

func TestKnowledgePaginationAndFilters(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()

	first, err := st.CreateKnowledgeImport(ctx, sampleKnowledgeInput("First"))
	if err != nil {
		t.Fatalf("create first: %v", err)
	}
	secondInput := sampleKnowledgeInput("Second")
	secondInput.Level = "primary"
	secondInput.Domain = ""
	secondInput.Now = t2
	secondInput.Version = t2
	second, err := st.CreateKnowledgeImport(ctx, secondInput)
	if err != nil {
		t.Fatalf("create second: %v", err)
	}
	if second.PackCode != "knowledge-2" {
		t.Fatalf("second packCode = %q, want knowledge-2", second.PackCode)
	}

	items, hasMore, err := st.ListKnowledgeImports(ctx, "", "", 0, 1)
	if err != nil {
		t.Fatalf("ListKnowledgeImports: %v", err)
	}
	if !hasMore || len(items) != 1 || items[0].ID != second.ID {
		t.Fatalf("first page = %+v (hasMore=%v), want id %d", items, hasMore, second.ID)
	}
	items, hasMore, err = st.ListKnowledgeImports(ctx, "", "", items[0].ID, 1)
	if err != nil {
		t.Fatalf("ListKnowledgeImports page 2: %v", err)
	}
	if hasMore || len(items) != 1 || items[0].ID != first.ID {
		t.Fatalf("second page = %+v (hasMore=%v), want id %d", items, hasMore, first.ID)
	}
	filtered, _, err := st.ListKnowledgeImports(ctx, "", "primary", 0, 50)
	if err != nil {
		t.Fatalf("ListKnowledgeImports(level): %v", err)
	}
	if len(filtered) != 1 || filtered[0].ID != second.ID {
		t.Fatalf("level filter = %+v, want only second import", filtered)
	}
	drafts, _, err := st.ListKnowledgeImports(ctx, model.KnowledgeDraft, "", 0, 50)
	if err != nil {
		t.Fatalf("ListKnowledgeImports(status): %v", err)
	}
	if len(drafts) != 2 {
		t.Fatalf("draft filter = %d imports, want 2", len(drafts))
	}

	// Sentence kind filter and position pagination.
	longOnly, _, err := st.ListKnowledgeSentences(ctx, first.ID, "long", -1, 50)
	if err != nil {
		t.Fatalf("ListKnowledgeSentences(kind): %v", err)
	}
	if len(longOnly) != 1 || longOnly[0].Position != 1 {
		t.Fatalf("long sentences = %+v", longOnly)
	}
	page, hasMore, err := st.ListKnowledgeSentences(ctx, first.ID, "", -1, 1)
	if err != nil {
		t.Fatalf("ListKnowledgeSentences page 1: %v", err)
	}
	if !hasMore || len(page) != 1 || page[0].Position != 0 {
		t.Fatalf("sentence page 1 = %+v (hasMore=%v)", page, hasMore)
	}
	page, hasMore, err = st.ListKnowledgeSentences(ctx, first.ID, "", 0, 1)
	if err != nil {
		t.Fatalf("ListKnowledgeSentences page 2: %v", err)
	}
	if hasMore || len(page) != 1 || page[0].Position != 1 {
		t.Fatalf("sentence page 2 = %+v (hasMore=%v)", page, hasMore)
	}

	// Word substring filter and (frequency, id) pagination.
	byQ, _, err := st.ListKnowledgeWords(ctx, first.ID, "LIB", 0, 0, 50)
	if err != nil {
		t.Fatalf("ListKnowledgeWords(q): %v", err)
	}
	if len(byQ) != 1 || byQ[0].Headword != "library" {
		t.Fatalf("word q filter = %+v, want library", byQ)
	}
	w1, hasMore, err := st.ListKnowledgeWords(ctx, first.ID, "", 0, 0, 1)
	if err != nil {
		t.Fatalf("ListKnowledgeWords page 1: %v", err)
	}
	if !hasMore || len(w1) != 1 || w1[0].Headword != "abandon" {
		t.Fatalf("word page 1 = %+v (hasMore=%v)", w1, hasMore)
	}
	w2, hasMore, err := st.ListKnowledgeWords(ctx, first.ID, "", w1[0].Frequency, w1[0].ID, 1)
	if err != nil {
		t.Fatalf("ListKnowledgeWords page 2: %v", err)
	}
	if !hasMore || len(w2) != 1 || w2[0].Headword != "plan" {
		t.Fatalf("word page 2 = %+v (hasMore=%v), want plan", w2, hasMore)
	}
	w3, hasMore, err := st.ListKnowledgeWords(ctx, first.ID, "", w2[0].Frequency, w2[0].ID, 1)
	if err != nil {
		t.Fatalf("ListKnowledgeWords page 3: %v", err)
	}
	if hasMore || len(w3) != 1 || w3[0].Headword != "library" {
		t.Fatalf("word page 3 = %+v (hasMore=%v), want library", w3, hasMore)
	}
}

func TestPublishUnpublishKnowledgeImport(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()

	created, err := st.CreateKnowledgeImport(ctx, sampleKnowledgeInput("科技英语精选"))
	if err != nil {
		t.Fatalf("CreateKnowledgeImport: %v", err)
	}
	// A seed pack stays visible alongside the import pack.
	seedPack := model.WordPack{
		Code: "core", Name: "核心", Description: "种子词库", Level: "senior", Version: "seed-v1", UpdatedAt: t1,
	}
	if err := st.UpsertPack(ctx, seedPack); err != nil {
		t.Fatalf("UpsertPack: %v", err)
	}
	seed, err := st.GetPack(ctx, "core")
	if err != nil {
		t.Fatalf("GetPack(seed): %v", err)
	}
	if !seed.Visible {
		t.Fatalf("seed pack Visible = false, want true")
	}

	// Draft imports are invisible to regular users.
	if items, _, err := st.ListPublishedKnowledge(ctx, "", nil, 50); err != nil {
		t.Fatalf("ListPublishedKnowledge: %v", err)
	} else if len(items) != 0 {
		t.Fatalf("published list before publish = %+v, want empty", items)
	}
	if packs, err := st.ListPacks(ctx); err != nil {
		t.Fatalf("ListPacks: %v", err)
	} else if len(packs) != 1 || packs[0].Code != "core" {
		t.Fatalf("ListPacks before publish = %+v, want only core", packs)
	}
	// The draft's words are not publicly readable.
	words, _, err := st.ListKnowledgeWords(ctx, created.ID, "", 0, 0, 50)
	if err != nil || len(words) == 0 {
		t.Fatalf("ListKnowledgeWords = %+v, %v", words, err)
	}
	draftWordID := words[0].WordID
	if _, err := st.GetWord(ctx, draftWordID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("GetWord(draft word) error = %v, want ErrNotFound", err)
	}

	published, err := st.PublishKnowledgeImport(ctx, created.ID)
	if err != nil {
		t.Fatalf("PublishKnowledgeImport: %v", err)
	}
	if published.Status != model.KnowledgePublished {
		t.Fatalf("status = %q, want published", published.Status)
	}
	if published.PublishedAt == "" {
		t.Fatalf("publishedAt is empty")
	}
	if published.Version != created.Version {
		t.Fatalf("version changed on publish: %q -> %q", created.Version, published.Version)
	}
	pack, err := st.GetPack(ctx, created.PackCode)
	if err != nil {
		t.Fatalf("GetPack: %v", err)
	}
	if !pack.Visible {
		t.Fatalf("pack Visible = false after publish")
	}
	if pack.Version != created.Version {
		t.Fatalf("pack version = %q, want stable %q", pack.Version, created.Version)
	}
	if packs, err := st.ListPacks(ctx); err != nil {
		t.Fatalf("ListPacks: %v", err)
	} else if len(packs) != 2 {
		t.Fatalf("ListPacks after publish = %d packs, want 2", len(packs))
	}
	// Publishing makes the words publicly readable.
	if w, err := st.GetWord(ctx, draftWordID); err != nil || w.ID != draftWordID || w.PackCode != created.PackCode {
		t.Fatalf("GetWord(published word) = %+v, %v, want the import pack word", w, err)
	}
	items, _, err := st.ListPublishedKnowledge(ctx, "", nil, 50)
	if err != nil {
		t.Fatalf("ListPublishedKnowledge: %v", err)
	}
	if len(items) != 1 || items[0].ID != created.ID || items[0].Status != model.KnowledgePublished {
		t.Fatalf("published list = %+v", items)
	}
	// Publishing again is idempotent and keeps published_at and version.
	again, err := st.PublishKnowledgeImport(ctx, created.ID)
	if err != nil {
		t.Fatalf("PublishKnowledgeImport(again): %v", err)
	}
	if again.PublishedAt != published.PublishedAt || again.Version != published.Version {
		t.Fatalf("idempotent publish changed fields: %+v -> %+v", published, again)
	}

	unpublished, err := st.UnpublishKnowledgeImport(ctx, created.ID)
	if err != nil {
		t.Fatalf("UnpublishKnowledgeImport: %v", err)
	}
	if unpublished.Status != model.KnowledgeDraft || unpublished.PublishedAt != "" {
		t.Fatalf("unpublished = %+v, want draft with empty publishedAt", unpublished)
	}
	if pack, err := st.GetPack(ctx, created.PackCode); err != nil {
		t.Fatalf("GetPack: %v", err)
	} else if pack.Visible {
		t.Fatalf("pack Visible = true after unpublish")
	}
	// Unpublishing hides the words again.
	if _, err := st.GetWord(ctx, draftWordID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("GetWord after unpublish error = %v, want ErrNotFound", err)
	}
	if items, _, err := st.ListPublishedKnowledge(ctx, "", nil, 50); err != nil {
		t.Fatalf("ListPublishedKnowledge: %v", err)
	} else if len(items) != 0 {
		t.Fatalf("published list after unpublish = %+v, want empty", items)
	}
	if again, err := st.UnpublishKnowledgeImport(ctx, created.ID); err != nil {
		t.Fatalf("UnpublishKnowledgeImport(again): %v", err)
	} else if again.Status != model.KnowledgeDraft {
		t.Fatalf("idempotent unpublish status = %q", again.Status)
	}
	if _, err := st.PublishKnowledgeImport(ctx, 9999); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("PublishKnowledgeImport(missing) error = %v, want ErrNotFound", err)
	}
	if _, err := st.UnpublishKnowledgeImport(ctx, 9999); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("UnpublishKnowledgeImport(missing) error = %v, want ErrNotFound", err)
	}
}

func TestListPublishedKnowledgeOrderAndFilter(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()

	first, err := st.CreateKnowledgeImport(ctx, sampleKnowledgeInput("First"))
	if err != nil {
		t.Fatalf("create first: %v", err)
	}
	secondInput := sampleKnowledgeInput("Second")
	secondInput.Level = "primary"
	secondInput.Domain = ""
	second, err := st.CreateKnowledgeImport(ctx, secondInput)
	if err != nil {
		t.Fatalf("create second: %v", err)
	}
	if _, err := st.PublishKnowledgeImport(ctx, first.ID); err != nil {
		t.Fatalf("publish first: %v", err)
	}
	if _, err := st.PublishKnowledgeImport(ctx, second.ID); err != nil {
		t.Fatalf("publish second: %v", err)
	}
	// Fix published_at so ordering is deterministic.
	if _, err := st.DB().Exec(`UPDATE knowledge_imports SET published_at = ? WHERE id = ?`, t1, first.ID); err != nil {
		t.Fatalf("set first published_at: %v", err)
	}
	if _, err := st.DB().Exec(`UPDATE knowledge_imports SET published_at = ? WHERE id = ?`, t2, second.ID); err != nil {
		t.Fatalf("set second published_at: %v", err)
	}

	items, hasMore, err := st.ListPublishedKnowledge(ctx, "", nil, 1)
	if err != nil {
		t.Fatalf("ListPublishedKnowledge: %v", err)
	}
	if !hasMore || len(items) != 1 || items[0].ID != second.ID {
		t.Fatalf("first page = %+v (hasMore=%v), want second import", items, hasMore)
	}
	cursor := &store.Cursor{UpdatedAt: items[0].PublishedAt, ID: items[0].ID}
	items, hasMore, err = st.ListPublishedKnowledge(ctx, "", cursor, 1)
	if err != nil {
		t.Fatalf("ListPublishedKnowledge page 2: %v", err)
	}
	if hasMore || len(items) != 1 || items[0].ID != first.ID {
		t.Fatalf("second page = %+v (hasMore=%v), want first import", items, hasMore)
	}
	primary, _, err := st.ListPublishedKnowledge(ctx, "primary", nil, 50)
	if err != nil {
		t.Fatalf("ListPublishedKnowledge(level): %v", err)
	}
	if len(primary) != 1 || primary[0].ID != second.ID {
		t.Fatalf("level filter = %+v, want second import", primary)
	}
}

func TestDeleteKnowledgeImport(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	user := mustUser(t, st, "alice")

	created, err := st.CreateKnowledgeImport(ctx, sampleKnowledgeInput("科技英语精选"))
	if err != nil {
		t.Fatalf("CreateKnowledgeImport: %v", err)
	}
	words, _, err := st.ListKnowledgeWords(ctx, created.ID, "", 0, 0, 50)
	if err != nil {
		t.Fatalf("ListKnowledgeWords: %v", err)
	}
	wordID := words[0].WordID
	if _, err := st.DB().Exec(
		`INSERT INTO word_progress(user_id, word_id, state, due_at, updated_at) VALUES(?, ?, 'new', ?, ?)`,
		user.ID, wordID, t1, t1); err != nil {
		t.Fatalf("insert word_progress: %v", err)
	}

	if err := st.DeleteKnowledgeImport(ctx, created.ID); err != nil {
		t.Fatalf("DeleteKnowledgeImport: %v", err)
	}
	if _, err := st.GetKnowledgeImport(ctx, created.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("GetKnowledgeImport after delete error = %v, want ErrNotFound", err)
	}
	if _, err := st.GetPack(ctx, created.PackCode); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("GetPack after delete error = %v, want ErrNotFound", err)
	}
	if _, err := st.GetWord(ctx, wordID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("GetWord after delete error = %v, want ErrNotFound", err)
	}
	var n int
	for _, query := range []string{
		`SELECT COUNT(*) FROM knowledge_sentences WHERE import_id = ?`,
		`SELECT COUNT(*) FROM knowledge_words WHERE import_id = ?`,
	} {
		if err := st.DB().QueryRow(query, created.ID).Scan(&n); err != nil {
			t.Fatalf("count query: %v", err)
		}
		if n != 0 {
			t.Fatalf("rows remaining after delete: %d", n)
		}
	}
	if err := st.DB().QueryRow(`SELECT COUNT(*) FROM words WHERE pack_code = ?`, created.PackCode).Scan(&n); err != nil {
		t.Fatalf("count words: %v", err)
	}
	if n != 0 {
		t.Fatalf("words remaining after delete: %d", n)
	}
	if err := st.DB().QueryRow(`SELECT COUNT(*) FROM word_progress WHERE word_id = ?`, wordID).Scan(&n); err != nil {
		t.Fatalf("count progress: %v", err)
	}
	if n != 0 {
		t.Fatalf("word_progress remaining after delete: %d", n)
	}
	if err := st.DeleteKnowledgeImport(ctx, created.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("DeleteKnowledgeImport(missing) error = %v, want ErrNotFound", err)
	}
}

func TestFindWordsByHeadwordPrefersSeed(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()

	for _, code := range []string{"core", "extra"} {
		if err := st.UpsertPack(ctx, model.WordPack{
			Code: code, Name: code, Description: code, Level: "senior", Version: t1, UpdatedAt: t1,
		}); err != nil {
			t.Fatalf("UpsertPack(%s): %v", code, err)
		}
	}
	seedWord := sampleWord("core", "abandon", t1, 2)
	seedWord.Definitions = []model.Definition{{Pos: "v.", Meaning: "放弃(seed)"}}
	if err := st.UpsertWord(ctx, seedWord); err != nil {
		t.Fatalf("UpsertWord(seed): %v", err)
	}
	if _, err := st.CreateAdminWord(ctx, model.Word{
		PackCode: "extra", Headword: "abandon", Definitions: []model.Definition{{Pos: "v.", Meaning: "放弃(admin)"}},
		Difficulty: 3, UpdatedAt: t1,
	}, t1, t1); err != nil {
		t.Fatalf("CreateAdminWord: %v", err)
	}
	deleted := sampleWord("core", "plan", t1, 2)
	if err := st.UpsertWord(ctx, deleted); err != nil {
		t.Fatalf("UpsertWord(plan): %v", err)
	}
	if err := st.DeleteAdminWord(ctx, mustWordID(t, st, "core", "plan"), t1); err != nil {
		t.Fatalf("DeleteAdminWord(plan): %v", err)
	}

	found, err := st.FindWordsByHeadword(ctx, []string{"abandon", "plan", "missing"})
	if err != nil {
		t.Fatalf("FindWordsByHeadword: %v", err)
	}
	if len(found) != 1 {
		t.Fatalf("found %d words, want 1 (plan is soft-deleted): %+v", len(found), found)
	}
	w, ok := found["abandon"]
	if !ok {
		t.Fatalf("abandon not found: %+v", found)
	}
	if w.PackCode != "core" || w.Source != model.SourceSeed {
		t.Fatalf("abandon = pack %q source %q, want seed row from core", w.PackCode, w.Source)
	}
	if len(w.Definitions) != 1 || w.Definitions[0].Meaning != "放弃(seed)" {
		t.Fatalf("abandon definitions = %+v", w.Definitions)
	}
	empty, err := st.FindWordsByHeadword(ctx, nil)
	if err != nil || len(empty) != 0 {
		t.Fatalf("FindWordsByHeadword(nil) = %+v, %v; want empty map", empty, err)
	}
}

