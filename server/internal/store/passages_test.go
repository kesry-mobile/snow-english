package store_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/kesry-mobile/snow-english/server/internal/model"
	"github.com/kesry-mobile/snow-english/server/internal/store"
)

func passageRec(kind, title, sourceURL, translation string, sentences, words, grammar int) store.PassageRecord {
	return store.PassageRecord{
		Kind:          kind,
		Title:         title,
		SourceURL:     sourceURL,
		Translation:   translation,
		SentenceCount: sentences,
		WordCount:     words,
		GrammarCount:  grammar,
	}
}

func TestLookupWords(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()

	for _, code := range []string{"primary", "senior"} {
		if err := st.UpsertPack(ctx, model.WordPack{Code: code, Name: code, Description: "d", Level: code, Version: "v1", UpdatedAt: t1}); err != nil {
			t.Fatalf("UpsertPack: %v", err)
		}
	}
	apple := sampleWord("primary", "apple", t1, 1)
	apple.Definitions[0].Meaning = "苹果"
	if err := st.UpsertWord(ctx, apple); err != nil {
		t.Fatalf("UpsertWord: %v", err)
	}
	bookPrimary := sampleWord("primary", "book", t1, 1)
	if err := st.UpsertWord(ctx, bookPrimary); err != nil {
		t.Fatalf("UpsertWord: %v", err)
	}
	bookSenior := sampleWord("senior", "book", t1, 2)
	if err := st.UpsertWord(ctx, bookSenior); err != nil {
		t.Fatalf("UpsertWord: %v", err)
	}

	matches, err := st.LookupWords(ctx, []string{"book", "APPLE", "missing", " apple "})
	if err != nil {
		t.Fatalf("LookupWords: %v", err)
	}
	if len(matches["apple"]) != 1 || matches["apple"][0].Definitions[0].Meaning != "苹果" {
		t.Fatalf("unexpected apple match: %+v", matches["apple"])
	}
	if len(matches["book"]) != 2 {
		t.Fatalf("book matches = %d, want 2 (same headword in two packs)", len(matches["book"]))
	}
	if matches["book"][0].ID >= matches["book"][1].ID {
		t.Fatalf("book matches must be ordered by id: %+v", matches["book"])
	}
	if _, ok := matches["missing"]; ok {
		t.Fatalf("missing headword returned a match")
	}

	empty, err := st.LookupWords(ctx, nil)
	if err != nil || len(empty) != 0 {
		t.Fatalf("LookupWords(nil) = %v, %v", empty, err)
	}
}

func TestCreatePassageAndReadBack(t *testing.T) {
	st := newTestStore(t)
	user := mustUser(t, st, "alice")
	other := mustUser(t, st, "bob")
	ctx := context.Background()

	if err := st.UpsertPack(ctx, model.WordPack{Code: "senior", Name: "高中核心词", Description: "d", Level: "senior", Version: "v1", UpdatedAt: t1}); err != nil {
		t.Fatalf("UpsertPack: %v", err)
	}
	abandon := sampleWord("senior", "abandon", t1, 2)
	abandon.Definitions[0].Meaning = "放弃；抛弃"
	if err := st.UpsertWord(ctx, abandon); err != nil {
		t.Fatalf("UpsertWord: %v", err)
	}
	matches, err := st.LookupWords(ctx, []string{"abandon"})
	if err != nil || len(matches["abandon"]) != 1 {
		t.Fatalf("LookupWords: %v, %v", matches, err)
	}
	abandonID := matches["abandon"][0].ID

	grammar := []model.GrammarHit{{Code: "past_simple", Label: "一般过去时", Explanation: "表示过去发生的动作或状态。", Evidence: "abandoned"}}
	sentences := []store.PassageSentenceInput{
		{Position: 1, Text: "They abandoned the plan yesterday.", Translation: "他们昨天放弃了这个计划。", Grammar: grammar, Words: []string{"abandon", "plan", "yesterday"}, MatchedWordIDs: []int64{abandonID}},
		{Position: 2, Text: "We should not abandon hope.", Translation: "我们不应该放弃希望。", Grammar: []model.GrammarHit{}, Words: []string{"abandon", "hope"}, MatchedWordIDs: []int64{abandonID}},
	}
	autoWords := []store.AutoCollectWord{
		{Word: "abandon", Context: "They abandoned the plan yesterday.", Translation: "放弃；抛弃"},
		{Word: "plan", Context: "They abandoned the plan yesterday.", Translation: ""},
		{Word: "yesterday", Context: "They abandoned the plan yesterday.", Translation: ""},
		{Word: "hope", Context: "We should not abandon hope.", Translation: ""},
	}
	rec := passageRec("sentence", "", "https://example.com/a", "他们昨天放弃了这个计划。\n我们不应该放弃希望。", 2, 4, 2)
	passageID, sentenceIDs, collected, err := st.CreatePassage(ctx, user.ID, "client-1", rec, sentences, autoWords, t1)
	if err != nil {
		t.Fatalf("CreatePassage: %v", err)
	}
	if passageID <= 0 || len(sentenceIDs) != 2 {
		t.Fatalf("passageID=%d sentenceIDs=%v", passageID, sentenceIDs)
	}
	if collected != 4 {
		t.Fatalf("collected = %d, want 4", collected)
	}

	detail, err := st.GetPassage(ctx, user.ID, passageID)
	if err != nil {
		t.Fatalf("GetPassage: %v", err)
	}
	if detail.ClientID != "client-1" || detail.Kind != "sentence" || detail.Title != "" || detail.SourceURL != "https://example.com/a" {
		t.Fatalf("unexpected passage fields: %+v", detail)
	}
	if detail.SentenceCount != 2 || detail.WordCount != 4 || detail.GrammarCount != 2 || detail.Translation != rec.Translation {
		t.Fatalf("unexpected counts/translation: %+v", detail)
	}
	if detail.Preview != sentences[0].Text {
		t.Fatalf("preview = %q, want %q", detail.Preview, sentences[0].Text)
	}
	if detail.CreatedAt != t1 || detail.UpdatedAt != t1 {
		t.Fatalf("timestamps = %q/%q, want %q", detail.CreatedAt, detail.UpdatedAt, t1)
	}
	if len(detail.Sentences) != 2 {
		t.Fatalf("sentences = %d, want 2", len(detail.Sentences))
	}
	for i, sn := range detail.Sentences {
		if sn.ID != sentenceIDs[i] {
			t.Errorf("sentence %d id = %d, want %d", i, sn.ID, sentenceIDs[i])
		}
		if sn.Text != sentences[i].Text || sn.Translation != sentences[i].Translation {
			t.Errorf("sentence %d text/translation mismatch: %+v", i, sn)
		}
		if len(sn.Words) != len(sentences[i].Words) {
			t.Errorf("sentence %d words = %v", i, sn.Words)
		}
		if len(sn.MatchedWordIDs) != 1 || sn.MatchedWordIDs[0] != abandonID {
			t.Errorf("sentence %d matchedWordIds = %v, want [%d]", i, sn.MatchedWordIDs, abandonID)
		}
	}
	if len(detail.Sentences[0].Grammar) != 1 || detail.Sentences[0].Grammar[0].Code != "past_simple" || detail.Sentences[0].Grammar[0].Evidence != "abandoned" {
		t.Fatalf("sentence 0 grammar = %+v", detail.Sentences[0].Grammar)
	}
	if detail.Sentences[1].Grammar == nil || detail.Sentences[1].Words == nil {
		t.Fatalf("empty JSON arrays must decode to non-nil slices: %+v", detail.Sentences[1])
	}

	byClient, err := st.GetPassageByClientID(ctx, user.ID, "client-1")
	if err != nil || byClient.ID != passageID {
		t.Fatalf("GetPassageByClientID = %+v, %v", byClient, err)
	}
	if _, err := st.GetPassageByClientID(ctx, user.ID, "missing"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("missing client id error = %v, want ErrNotFound", err)
	}
	if _, err := st.GetPassage(ctx, other.ID, passageID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("cross-user GetPassage error = %v, want ErrNotFound", err)
	}
	if _, err := st.GetPassageByClientID(ctx, other.ID, "client-1"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("cross-user GetPassageByClientID error = %v, want ErrNotFound", err)
	}

	// Same (user_id, client_id) cannot be inserted twice.
	if _, _, _, err := st.CreatePassage(ctx, user.ID, "client-1", rec, sentences, nil, t2); !errors.Is(err, store.ErrPassageExists) {
		t.Fatalf("duplicate CreatePassage error = %v, want ErrPassageExists", err)
	}
	if _, _, _, err := st.CreatePassage(ctx, other.ID, "client-1", rec, sentences, nil, t2); err != nil {
		t.Fatalf("same client id for another user should succeed: %v", err)
	}

	// Auto-collected wordbook rows.
	items, _, err := st.ListWordbook(ctx, user.ID, "", nil, nil, 50)
	if err != nil || len(items) != 4 {
		t.Fatalf("wordbook items = %d, %v", len(items), err)
	}
	byWord := map[string]model.WordbookItem{}
	for _, it := range items {
		byWord[it.Word] = it
	}
	ab := byWord["abandon"]
	if ab.ClientID != "auto:abandon" || ab.Source != "extension" || ab.Status != "new" ||
		ab.Translation != "放弃；抛弃" || ab.Context != "They abandoned the plan yesterday." ||
		ab.CreatedAt != t1 || ab.UpdatedAt != t1 {
		t.Fatalf("unexpected auto-collected abandon: %+v", ab)
	}
	plan := byWord["plan"]
	if plan.ClientID != "auto:plan" || plan.Translation != "" || plan.Context != "They abandoned the plan yesterday." {
		t.Fatalf("unexpected auto-collected plan: %+v", plan)
	}
	hope := byWord["hope"]
	if hope.Context != "We should not abandon hope." {
		t.Fatalf("hope context = %q, want the sentence where it first appears", hope.Context)
	}
}

func TestPassageAutoCollectSkipsExistingWords(t *testing.T) {
	st := newTestStore(t)
	user := mustUser(t, st, "alice")
	ctx := context.Background()

	// A manually saved word (different case) must not be overwritten or duplicated.
	accepted, duplicates, _, err := st.SyncWordbook(ctx, user.ID, []model.WordbookInput{
		{ClientID: "manual-1", Word: "Plan", Translation: "手动释义", Source: "extension"},
	}, t1)
	if err != nil || accepted != 1 || duplicates != 0 {
		t.Fatalf("SyncWordbook: accepted=%d duplicates=%d err=%v", accepted, duplicates, err)
	}

	rec := passageRec("sentence", "", "", "", 1, 2, 0)
	sentences := []store.PassageSentenceInput{{Position: 1, Text: "Plan your work.", Words: []string{"plan", "work"}, MatchedWordIDs: []int64{}}}
	autoWords := []store.AutoCollectWord{
		{Word: "plan", Context: "Plan your work.", Translation: "计划"},
		{Word: "work", Context: "Plan your work.", Translation: "工作"},
		{Word: "work", Context: "duplicate candidate", Translation: "工作"},
	}
	_, _, collected, err := st.CreatePassage(ctx, user.ID, "p-1", rec, sentences, autoWords, t2)
	if err != nil {
		t.Fatalf("CreatePassage: %v", err)
	}
	if collected != 1 {
		t.Fatalf("collected = %d, want 1 (plan exists manually, work inserted once)", collected)
	}
	items, _, err := st.ListWordbook(ctx, user.ID, "", nil, nil, 50)
	if err != nil || len(items) != 2 {
		t.Fatalf("wordbook items = %d, %v", len(items), err)
	}
	for _, it := range items {
		switch it.Word {
		case "Plan":
			if it.ClientID != "manual-1" || it.Translation != "手动释义" || it.UpdatedAt != t1 {
				t.Fatalf("manual word was modified: %+v", it)
			}
		case "work":
			if it.ClientID != "auto:work" || it.Context != "Plan your work." || it.UpdatedAt != t2 {
				t.Fatalf("unexpected auto-collected work: %+v", it)
			}
		default:
			t.Fatalf("unexpected wordbook word %q", it.Word)
		}
	}

	// A second passage containing "work" again collects nothing.
	_, _, collected, err = st.CreatePassage(ctx, user.ID, "p-2", rec, sentences, autoWords, t3)
	if err != nil {
		t.Fatalf("CreatePassage second: %v", err)
	}
	if collected != 0 {
		t.Fatalf("second passage collected = %d, want 0", collected)
	}
}

func TestListPassagesOrderFilterAndPagination(t *testing.T) {
	st := newTestStore(t)
	user := mustUser(t, st, "alice")
	other := mustUser(t, st, "bob")
	ctx := context.Background()

	mk := func(clientID, kind, title, text, now string) int64 {
		t.Helper()
		rec := passageRec(kind, title, "https://example.com/"+clientID, "", 1, 1, 0)
		sentences := []store.PassageSentenceInput{{Position: 1, Text: text, Words: []string{"word"}, MatchedWordIDs: []int64{}}}
		id, _, _, err := st.CreatePassage(ctx, user.ID, clientID, rec, sentences, nil, now)
		if err != nil {
			t.Fatalf("CreatePassage(%s): %v", clientID, err)
		}
		return id
	}
	p1 := mk("c1", "sentence", "one", "First sentence.", "2026-01-01T00:00:00Z")
	p2 := mk("c2", "article", "two", "Second sentence.", "2026-01-02T00:00:00Z")
	p3 := mk("c3", "sentence", "", "Third sentence.", "2026-01-03T00:00:00Z")
	// Two passages sharing an updated_at exercise the id tie-breaker.
	p4 := mk("c4", "article", "", "Fourth sentence.", "2026-01-03T00:00:00Z")
	p5 := mk("c5", "sentence", "", "Fifth sentence.", "2026-01-03T00:00:00Z")

	all, more, err := st.ListPassages(ctx, user.ID, "", nil, 10)
	if err != nil || more || len(all) != 5 {
		t.Fatalf("ListPassages = %d items, more=%v, err=%v", len(all), more, err)
	}
	wantOrder := []int64{p5, p4, p3, p2, p1}
	for i, id := range wantOrder {
		if all[i].ID != id {
			t.Fatalf("order[%d] = %d, want %d (updated_at desc, id desc)", i, all[i].ID, id)
		}
	}
	if all[0].Preview != "Fifth sentence." || all[0].Kind != "sentence" || all[0].SourceURL != "https://example.com/c5" {
		t.Fatalf("unexpected summary: %+v", all[0])
	}
	if all[3].Title != "two" || all[3].Kind != "article" {
		t.Fatalf("unexpected summary: %+v", all[3])
	}

	articles, more, err := st.ListPassages(ctx, user.ID, "article", nil, 10)
	if err != nil || more || len(articles) != 2 || articles[0].ID != p4 || articles[1].ID != p2 {
		t.Fatalf("kind filter = %+v, more=%v, err=%v", articles, more, err)
	}
	sentences, more, err := st.ListPassages(ctx, user.ID, "sentence", nil, 10)
	if err != nil || more || len(sentences) != 3 || sentences[0].ID != p5 || sentences[1].ID != p3 || sentences[2].ID != p1 {
		t.Fatalf("kind filter = %+v, more=%v, err=%v", sentences, more, err)
	}

	// Paginate with limit 2.
	var (
		got    []int64
		cursor *store.Cursor
		pages  int
	)
	for {
		page, hasMore, err := st.ListPassages(ctx, user.ID, "", cursor, 2)
		if err != nil {
			t.Fatalf("ListPassages page: %v", err)
		}
		pages++
		for _, it := range page {
			got = append(got, it.ID)
		}
		if !hasMore {
			break
		}
		last := page[len(page)-1]
		cursor = &store.Cursor{UpdatedAt: last.UpdatedAt, ID: last.ID}
		if pages > 10 {
			t.Fatalf("pagination did not terminate")
		}
	}
	if len(got) != 5 || pages != 3 {
		t.Fatalf("paged %v over %d pages", got, pages)
	}
	for i := range wantOrder {
		if got[i] != wantOrder[i] {
			t.Fatalf("paged order = %v, want %v", got, wantOrder)
		}
	}

	if otherList, _, err := st.ListPassages(ctx, other.ID, "", nil, 10); err != nil || len(otherList) != 0 {
		t.Fatalf("other user passages = %v, %v", otherList, err)
	}
}

func TestPassagePreviewTruncation(t *testing.T) {
	st := newTestStore(t)
	user := mustUser(t, st, "alice")
	ctx := context.Background()

	long := ""
	for i := 0; i < 30; i++ {
		long += "word "
	}
	long += "end."
	rec := passageRec("article", "", "", "", 1, 1, 0)
	sentences := []store.PassageSentenceInput{{Position: 1, Text: long, Words: []string{}, MatchedWordIDs: []int64{}}}
	id, _, _, err := st.CreatePassage(ctx, user.ID, "long-1", rec, sentences, nil, t1)
	if err != nil {
		t.Fatalf("CreatePassage: %v", err)
	}
	detail, err := st.GetPassage(ctx, user.ID, id)
	if err != nil {
		t.Fatalf("GetPassage: %v", err)
	}
	if !strings.HasSuffix(detail.Preview, "…") || len([]rune(detail.Preview)) != 121 {
		t.Fatalf("preview = %q (runes=%d), want 120 runes plus ellipsis", detail.Preview, len([]rune(detail.Preview)))
	}
	// The full sentence is preserved on the sentence itself.
	if detail.Sentences[0].Text != long {
		t.Fatalf("sentence text was truncated")
	}
}

func TestListExamples(t *testing.T) {
	st := newTestStore(t)
	user := mustUser(t, st, "alice")
	other := mustUser(t, st, "bob")
	ctx := context.Background()

	mk := func(clientID, sourceURL string, sentences []store.PassageSentenceInput, now string) int64 {
		t.Helper()
		rec := passageRec("article", "", sourceURL, "", len(sentences), 1, 0)
		id, _, _, err := st.CreatePassage(ctx, user.ID, clientID, rec, sentences, nil, now)
		if err != nil {
			t.Fatalf("CreatePassage(%s): %v", clientID, err)
		}
		return id
	}
	grammar := []model.GrammarHit{{Code: "past_simple", Label: "一般过去时", Explanation: "e", Evidence: "abandoned"}}
	p1 := mk("c1", "https://example.com/1", []store.PassageSentenceInput{
		{Position: 1, Text: "They abandoned the plan yesterday.", Translation: "他们昨天放弃了这个计划。", Grammar: grammar, Words: []string{"abandon", "plan", "yesterday"}, MatchedWordIDs: []int64{}},
		{Position: 2, Text: "The plan is good.", Translation: "这个计划很好。", Grammar: []model.GrammarHit{}, Words: []string{"plan", "good"}, MatchedWordIDs: []int64{}},
	}, "2026-01-01T00:00:00Z")
	p2 := mk("c2", "https://example.com/2", []store.PassageSentenceInput{
		{Position: 1, Text: "We should never abandon hope.", Translation: "我们绝不应该放弃希望。", Grammar: []model.GrammarHit{}, Words: []string{"abandon", "hope"}, MatchedWordIDs: []int64{}},
	}, "2026-01-02T00:00:00Z")

	examples, err := st.ListExamples(ctx, user.ID, "abandon", 10)
	if err != nil {
		t.Fatalf("ListExamples: %v", err)
	}
	if len(examples) != 2 {
		t.Fatalf("examples = %d, want 2", len(examples))
	}
	if examples[0].PassageID != p2 || examples[0].Text != "We should never abandon hope." || examples[0].SourceURL != "https://example.com/2" || examples[0].CreatedAt != "2026-01-02T00:00:00Z" {
		t.Fatalf("newest example first expected, got %+v", examples[0])
	}
	if examples[1].PassageID != p1 || examples[1].SentenceID == 0 || examples[1].Translation != "他们昨天放弃了这个计划。" {
		t.Fatalf("unexpected second example: %+v", examples[1])
	}
	if len(examples[1].Grammar) != 1 || examples[1].Grammar[0].Evidence != "abandoned" {
		t.Fatalf("example grammar not round-tripped: %+v", examples[1].Grammar)
	}

	// limit is applied.
	limited, err := st.ListExamples(ctx, user.ID, "abandon", 1)
	if err != nil || len(limited) != 1 || limited[0].PassageID != p2 {
		t.Fatalf("limited examples = %+v, %v", limited, err)
	}
	// A word shared by several sentences returns one entry per sentence.
	plan, err := st.ListExamples(ctx, user.ID, "plan", 10)
	if err != nil || len(plan) != 2 {
		t.Fatalf("plan examples = %+v, %v", plan, err)
	}
	if plan[0].PassageID != p1 || plan[1].PassageID != p1 {
		t.Fatalf("unexpected plan examples: %+v", plan)
	}
	if plan[0].Text != plan[1].Text {
		// Both sentences of p1 contain "plan"; newest sentence (id desc) comes first.
		if plan[0].Text != "The plan is good." || plan[1].Text != "They abandoned the plan yesterday." {
			t.Fatalf("unexpected plan example order: %+v", plan)
		}
	}
	// Unknown word and other user.
	if none, err := st.ListExamples(ctx, user.ID, "unknownword", 10); err != nil || len(none) != 0 {
		t.Fatalf("unknown word examples = %v, %v", none, err)
	}
	if none, err := st.ListExamples(ctx, other.ID, "abandon", 10); err != nil || len(none) != 0 {
		t.Fatalf("other user examples = %v, %v", none, err)
	}
}
