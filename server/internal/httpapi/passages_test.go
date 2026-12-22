package httpapi_test

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/kesry-mobile/snow-english/server/internal/model"
)

type passageSyncResp struct {
	Accepted   int                       `json:"accepted"`
	Duplicates int                       `json:"duplicates"`
	Items      []model.PassageSyncResult `json:"items"`
}

type passageListResp struct {
	Items      []model.PassageSummary `json:"items"`
	NextCursor string                 `json:"nextCursor"`
}

type examplesResp struct {
	Items []model.ExampleItem `json:"items"`
}

func (e *testEnv) syncPassages(token string, items ...map[string]any) (apiResponse, passageSyncResp) {
	e.t.Helper()
	resp := e.do(http.MethodPost, "/api/v1/passages/sync", token, map[string]any{"items": items})
	return resp, decodeBody[passageSyncResp](e.t, resp.body)
}

// wordIDs resolves headwords to dictionary word ids (ordered by id) from the
// seeded content, mirroring what the sync handler matches.
func (e *testEnv) wordIDs(headwords ...string) map[string][]int64 {
	e.t.Helper()
	matches, err := e.store.LookupWords(context.Background(), headwords)
	if err != nil {
		e.t.Fatalf("LookupWords: %v", err)
	}
	out := make(map[string][]int64, len(matches))
	for k, words := range matches {
		for _, w := range words {
			out[k] = append(out[k], w.ID)
		}
	}
	return out
}

func sentenceInput(text, translation string) map[string]any {
	return map[string]any{"text": text, "translation": translation}
}

func TestPassageSyncSentence(t *testing.T) {
	env := newTestEnv(t, nil)
	auth := env.register("alice", "Alice")
	ids := env.wordIDs("abandon")

	item := map[string]any{
		"clientId":  "8f0f8c1e-6d2a-4f6e-9a3b-2f0c1d2e3f40",
		"kind":      "sentence",
		"title":     "",
		"sourceUrl": "https://example.com/article",
		"segments": []any{
			sentenceInput("They abandoned the plan yesterday.", "他们昨天放弃了这个计划。"),
		},
		"collectWords": true,
		"capturedAt":   "2026-12-22T08:00:00Z",
	}
	resp, synced := env.syncPassages(auth.Token, item)
	assertStatus(t, resp, http.StatusOK)
	if synced.Accepted != 1 || synced.Duplicates != 0 || len(synced.Items) != 1 {
		t.Fatalf("unexpected sync result: %+v", synced)
	}
	it := synced.Items[0]
	if it.Status != "created" || it.Kind != "sentence" || it.ClientID != "8f0f8c1e-6d2a-4f6e-9a3b-2f0c1d2e3f40" || it.ID <= 0 {
		t.Fatalf("unexpected item header: %+v", it)
	}
	if it.SentenceCount != 1 || it.WordCount != 3 || it.GrammarCount != 1 || it.CollectedWords != 3 {
		t.Fatalf("counts = sentence:%d word:%d grammar:%d collected:%d, want 1/3/1/3", it.SentenceCount, it.WordCount, it.GrammarCount, it.CollectedWords)
	}
	if len(it.Sentences) != 1 {
		t.Fatalf("sentences = %d, want 1", len(it.Sentences))
	}
	sn := it.Sentences[0]
	if sn.ID <= 0 || sn.Text != "They abandoned the plan yesterday." || sn.Translation != "他们昨天放弃了这个计划。" {
		t.Fatalf("unexpected sentence: %+v", sn)
	}
	if len(sn.Grammar) != 1 || sn.Grammar[0].Code != "past_simple" || sn.Grammar[0].Label != "一般过去时" || sn.Grammar[0].Evidence != "abandoned" || sn.Grammar[0].Explanation == "" {
		t.Fatalf("unexpected grammar: %+v", sn.Grammar)
	}
	if len(sn.Words) != 3 || sn.Words[0] != "abandon" || sn.Words[1] != "plan" || sn.Words[2] != "yesterday" {
		t.Fatalf("unexpected words: %v", sn.Words)
	}
	if len(ids["abandon"]) == 0 {
		t.Fatalf("seed content has no abandon entry")
	}
	if len(sn.MatchedWordIDs) != len(ids["abandon"]) {
		t.Fatalf("matchedWordIds = %v, want %v", sn.MatchedWordIDs, ids["abandon"])
	}
	for i, id := range ids["abandon"] {
		if sn.MatchedWordIDs[i] != id {
			t.Fatalf("matchedWordIds = %v, want %v", sn.MatchedWordIDs, ids["abandon"])
		}
	}
	// The matched id really is the abandon word.
	wordResp := env.do(http.MethodGet, "/api/v1/words/"+strconv.FormatInt(sn.MatchedWordIDs[0], 10), auth.Token, nil)
	assertStatus(t, wordResp, http.StatusOK)
	if w := decodeBody[model.Word](t, wordResp.body); w.Headword != "abandon" {
		t.Fatalf("matched word id points to %q, want abandon", w.Headword)
	}

	// Auto-collected words appear in the wordbook.
	wbResp := env.do(http.MethodGet, "/api/v1/wordbook", auth.Token, nil)
	assertStatus(t, wbResp, http.StatusOK)
	wb := decodeBody[wordbookListResponse](t, wbResp.body)
	if len(wb.Items) != 3 {
		t.Fatalf("wordbook items = %d, want 3: %+v", len(wb.Items), wb.Items)
	}
	byWord := map[string]wordbookItem{}
	for _, w := range wb.Items {
		byWord[w.Word] = w
	}
	ab, ok := byWord["abandon"]
	if !ok {
		t.Fatalf("abandon not auto-collected: %+v", wb.Items)
	}
	if ab.ClientID != "auto:abandon" || ab.Source != "extension" || ab.Status != "new" ||
		ab.Translation != "放弃；抛弃" || ab.Context != "They abandoned the plan yesterday." {
		t.Fatalf("unexpected auto-collected abandon: %+v", ab)
	}
	if plan, ok := byWord["plan"]; !ok || plan.ClientID != "auto:plan" || plan.Translation != "" ||
		plan.Context != "They abandoned the plan yesterday." {
		t.Fatalf("unexpected auto-collected plan: %+v", plan)
	}
	if _, ok := byWord["yesterday"]; !ok {
		t.Fatalf("yesterday not auto-collected: %+v", wb.Items)
	}

	// Replaying the same clientId is idempotent.
	resp, replay := env.syncPassages(auth.Token, item)
	assertStatus(t, resp, http.StatusOK)
	if replay.Accepted != 0 || replay.Duplicates != 1 || len(replay.Items) != 1 {
		t.Fatalf("unexpected replay result: %+v", replay)
	}
	dup := replay.Items[0]
	if dup.Status != "duplicate" || dup.ID != it.ID || dup.ClientID != it.ClientID {
		t.Fatalf("unexpected duplicate item: %+v", dup)
	}
	if dup.CollectedWords != 0 {
		t.Fatalf("duplicate collectedWords = %d, want 0", dup.CollectedWords)
	}
	if dup.SentenceCount != 1 || dup.WordCount != 3 || dup.GrammarCount != 1 || len(dup.Sentences) != 1 || dup.Sentences[0].ID != sn.ID {
		t.Fatalf("duplicate item should carry the stored analysis: %+v", dup)
	}
	wbResp = env.do(http.MethodGet, "/api/v1/wordbook", auth.Token, nil)
	assertStatus(t, wbResp, http.StatusOK)
	if wb = decodeBody[wordbookListResponse](t, wbResp.body); len(wb.Items) != 3 {
		t.Fatalf("wordbook items after replay = %d, want 3", len(wb.Items))
	}
}

func TestPassageSyncArticleWithSegmentsAndTextFallback(t *testing.T) {
	env := newTestEnv(t, nil)
	auth := env.register("alice", "Alice")
	ids := env.wordIDs("apple", "red", "student", "book", "teacher", "write")

	article := map[string]any{
		"clientId":  "article-1",
		"kind":      "article",
		"title":     "A short article",
		"sourceUrl": "https://example.com/article/1",
		"segments": []any{
			sentenceInput("The apple is red. Students like apples.", "苹果是红色的。学生们喜欢苹果。"),
			sentenceInput("The book was written by a teacher.", "这本书是一位老师写的。"),
		},
		"capturedAt": "2026-12-22T08:00:00Z",
	}
	single := map[string]any{
		"clientId":     "text-1",
		"kind":         "sentence",
		"text":         "There is a book on the desk.",
		"translation":  "桌子上有一本书。",
		"collectWords": false,
	}
	resp, synced := env.syncPassages(auth.Token, article, single)
	assertStatus(t, resp, http.StatusOK)
	if synced.Accepted != 2 || synced.Duplicates != 0 || len(synced.Items) != 2 {
		t.Fatalf("unexpected sync result: %+v", synced)
	}

	art := synced.Items[0]
	if art.Status != "created" || art.Kind != "article" || art.SentenceCount != 3 || art.WordCount != 7 || art.GrammarCount != 1 || art.CollectedWords != 7 {
		t.Fatalf("unexpected article counts: %+v", art)
	}
	if len(art.Sentences) != 3 {
		t.Fatalf("article sentences = %d, want 3", len(art.Sentences))
	}
	wantTexts := []string{"The apple is red.", "Students like apples.", "The book was written by a teacher."}
	wantTranslations := []string{"苹果是红色的。", "学生们喜欢苹果。", "这本书是一位老师写的。"}
	wantWords := [][]string{{"apple", "red"}, {"student", "like", "apple"}, {"book", "write", "teacher"}}
	for i, sn := range art.Sentences {
		if sn.Text != wantTexts[i] {
			t.Errorf("sentence %d text = %q, want %q", i, sn.Text, wantTexts[i])
		}
		if sn.Translation != wantTranslations[i] {
			t.Errorf("sentence %d translation = %q, want %q", i, sn.Translation, wantTranslations[i])
		}
		if strings.Join(sn.Words, ",") != strings.Join(wantWords[i], ",") {
			t.Errorf("sentence %d words = %v, want %v", i, sn.Words, wantWords[i])
		}
	}
	if len(art.Sentences[0].MatchedWordIDs) != 2 || art.Sentences[0].MatchedWordIDs[0] != ids["apple"][0] || art.Sentences[0].MatchedWordIDs[1] != ids["red"][0] {
		t.Errorf("sentence 0 matchedWordIds = %v, want %v,%v", art.Sentences[0].MatchedWordIDs, ids["apple"], ids["red"])
	}
	if len(art.Sentences[1].MatchedWordIDs) != 2 || art.Sentences[1].MatchedWordIDs[0] != ids["student"][0] || art.Sentences[1].MatchedWordIDs[1] != ids["apple"][0] {
		t.Errorf("sentence 1 matchedWordIds = %v, want %v,%v", art.Sentences[1].MatchedWordIDs, ids["student"], ids["apple"])
	}
	if len(art.Sentences[2].MatchedWordIDs) != 3 || art.Sentences[2].MatchedWordIDs[0] != ids["book"][0] || art.Sentences[2].MatchedWordIDs[1] != ids["write"][0] || art.Sentences[2].MatchedWordIDs[2] != ids["teacher"][0] {
		t.Errorf("sentence 2 matchedWordIds = %v, want %v,%v,%v", art.Sentences[2].MatchedWordIDs, ids["book"], ids["write"], ids["teacher"])
	}
	if len(art.Sentences[2].Grammar) != 1 || art.Sentences[2].Grammar[0].Code != "passive_voice" || art.Sentences[2].Grammar[0].Evidence != "was written" {
		t.Errorf("sentence 2 grammar = %+v", art.Sentences[2].Grammar)
	}
	if art.Sentences[0].Grammar == nil {
		t.Errorf("empty grammar must be a non-nil slice")
	}

	singleItem := synced.Items[1]
	if singleItem.Status != "created" || singleItem.SentenceCount != 1 || singleItem.WordCount != 2 || singleItem.GrammarCount != 1 || singleItem.CollectedWords != 0 {
		t.Fatalf("unexpected text fallback counts: %+v", singleItem)
	}
	if singleItem.Sentences[0].Text != "There is a book on the desk." || singleItem.Sentences[0].Translation != "桌子上有一本书。" {
		t.Fatalf("unexpected text fallback sentence: %+v", singleItem.Sentences[0])
	}
	if len(singleItem.Sentences[0].Grammar) != 1 || singleItem.Sentences[0].Grammar[0].Code != "there_be" || singleItem.Sentences[0].Grammar[0].Evidence != "there is" {
		t.Fatalf("text fallback grammar = %+v", singleItem.Sentences[0].Grammar)
	}
	if strings.Join(singleItem.Sentences[0].Words, ",") != "book,desk" {
		t.Fatalf("text fallback words = %v", singleItem.Sentences[0].Words)
	}

	// Wordbook received only the 7 words of the article (collectWords=false
	// on the second item), not the fallback item's words.
	wbResp := env.do(http.MethodGet, "/api/v1/wordbook", auth.Token, nil)
	assertStatus(t, wbResp, http.StatusOK)
	wb := decodeBody[wordbookListResponse](t, wbResp.body)
	if len(wb.Items) != 7 {
		t.Fatalf("wordbook items = %d, want 7 (collectWords=false must not collect)", len(wb.Items))
	}

	// Passage detail.
	detailResp := env.do(http.MethodGet, "/api/v1/passages/"+strconv.FormatInt(art.ID, 10), auth.Token, nil)
	assertStatus(t, detailResp, http.StatusOK)
	detail := decodeBody[model.PassageDetail](t, detailResp.body)
	if detail.ID != art.ID || detail.ClientID != "article-1" || detail.Kind != "article" || detail.Title != "A short article" ||
		detail.SourceURL != "https://example.com/article/1" {
		t.Fatalf("unexpected detail metadata: %+v", detail)
	}
	if detail.Preview != "The apple is red." {
		t.Fatalf("preview = %q, want the first sentence", detail.Preview)
	}
	if detail.Translation != "苹果是红色的。学生们喜欢苹果。\n这本书是一位老师写的。" {
		t.Fatalf("passage translation = %q", detail.Translation)
	}
	if detail.SentenceCount != 3 || detail.WordCount != 7 || detail.GrammarCount != 1 || len(detail.Sentences) != 3 {
		t.Fatalf("unexpected detail counts: %+v", detail)
	}
	assertRFC3339(t, "createdAt", detail.CreatedAt)
	assertRFC3339(t, "updatedAt", detail.UpdatedAt)
	for i, sn := range detail.Sentences {
		if sn.ID != art.Sentences[i].ID || sn.Text != art.Sentences[i].Text || sn.Translation != art.Sentences[i].Translation {
			t.Errorf("detail sentence %d differs from sync response: %+v", i, sn)
		}
		if strings.Join(sn.Words, ",") != strings.Join(art.Sentences[i].Words, ",") {
			t.Errorf("detail sentence %d words = %v", i, sn.Words)
		}
		if len(sn.MatchedWordIDs) != len(art.Sentences[i].MatchedWordIDs) {
			t.Errorf("detail sentence %d matchedWordIds = %v", i, sn.MatchedWordIDs)
		}
	}

	// Detail errors and ownership.
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/passages/999999", auth.Token, nil), http.StatusNotFound, "NOT_FOUND")
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/passages/abc", auth.Token, nil), http.StatusBadRequest, "BAD_REQUEST")
	bob := env.register("bob", "Bob")
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/passages/"+strconv.FormatInt(art.ID, 10), bob.Token, nil), http.StatusNotFound, "NOT_FOUND")
}

func TestPassageCollectWordsDedupeAndExistingWordbook(t *testing.T) {
	env := newTestEnv(t, nil)
	auth := env.register("alice", "Alice")

	// A manually saved word must not be duplicated or overwritten by auto-collect.
	resp := env.do(http.MethodPost, "/api/v1/wordbook/sync", auth.Token, map[string]any{"items": []any{
		map[string]any{"clientId": "manual-1", "word": "Apple", "translation": "我的苹果", "source": "extension"},
	}})
	assertStatus(t, resp, http.StatusOK)

	resp, synced := env.syncPassages(auth.Token, map[string]any{
		"clientId": "p-1", "kind": "sentence", "text": "Apple is a fruit.", "translation": "苹果是一种水果。",
	})
	assertStatus(t, resp, http.StatusOK)
	if synced.Accepted != 1 || len(synced.Items) != 1 {
		t.Fatalf("unexpected sync result: %+v", synced)
	}
	it := synced.Items[0]
	if it.WordCount != 2 || it.CollectedWords != 1 {
		t.Fatalf("wordCount=%d collectedWords=%d, want 2/1 (apple already saved)", it.WordCount, it.CollectedWords)
	}
	if strings.Join(it.Sentences[0].Words, ",") != "apple,fruit" {
		t.Fatalf("words = %v, want [apple fruit]", it.Sentences[0].Words)
	}
	// "apple" matches the seeded dictionary word; the sentence is matched.
	if len(it.Sentences[0].MatchedWordIDs) != 1 {
		t.Fatalf("matchedWordIds = %v, want the apple word id", it.Sentences[0].MatchedWordIDs)
	}

	wbResp := env.do(http.MethodGet, "/api/v1/wordbook", auth.Token, nil)
	assertStatus(t, wbResp, http.StatusOK)
	wb := decodeBody[wordbookListResponse](t, wbResp.body)
	if len(wb.Items) != 2 {
		t.Fatalf("wordbook items = %d, want 2: %+v", len(wb.Items), wb.Items)
	}
	byWord := map[string]wordbookItem{}
	for _, w := range wb.Items {
		byWord[w.Word] = w
	}
	manual, ok := byWord["Apple"]
	if !ok || manual.ClientID != "manual-1" || manual.Translation != "我的苹果" {
		t.Fatalf("manual word was modified: %+v", manual)
	}
	if manual.UpdatedAt != manual.CreatedAt {
		t.Fatalf("manual word updatedAt changed: %+v", manual)
	}
	fruit, ok := byWord["fruit"]
	if !ok || fruit.ClientID != "auto:fruit" || fruit.Context != "Apple is a fruit." || fruit.Source != "extension" {
		t.Fatalf("unexpected auto-collected fruit: %+v", fruit)
	}

	// collectWords=false collects nothing.
	resp, synced = env.syncPassages(auth.Token, map[string]any{
		"clientId": "p-2", "kind": "sentence", "text": "The apple and the fruit are fresh.", "translation": "苹果和水果很新鲜。", "collectWords": false,
	})
	assertStatus(t, resp, http.StatusOK)
	if synced.Items[0].CollectedWords != 0 {
		t.Fatalf("collectWords=false collected %d words", synced.Items[0].CollectedWords)
	}
	// A later passage with collectWords=true containing already collected words adds nothing new.
	resp, synced = env.syncPassages(auth.Token, map[string]any{
		"clientId": "p-3", "kind": "sentence", "text": "Fruit is a fruit.", "translation": "水果就是水果。",
	})
	assertStatus(t, resp, http.StatusOK)
	if synced.Items[0].CollectedWords != 0 {
		t.Fatalf("existing words were collected again: %+v", synced.Items[0])
	}
	wbResp = env.do(http.MethodGet, "/api/v1/wordbook", auth.Token, nil)
	assertStatus(t, wbResp, http.StatusOK)
	if wb = decodeBody[wordbookListResponse](t, wbResp.body); len(wb.Items) != 2 {
		t.Fatalf("wordbook items = %d after more passages, want 2", len(wb.Items))
	}
}

func TestPassageAutoCollectCapsAt100Words(t *testing.T) {
	env := newTestEnv(t, nil)
	auth := env.register("alice", "Alice")

	// 105 distinct content words (4 letters each, not stopwords).
	tokens := make([]string, 0, 105)
	for i := 0; i < 105; i++ {
		tokens = append(tokens, fmt.Sprintf("qx%c%c", 'a'+i/26, 'a'+i%26))
	}
	text := strings.Join(tokens, " ") + "."
	item := map[string]any{"clientId": "big-1", "kind": "article", "text": text}
	resp, synced := env.syncPassages(auth.Token, item)
	assertStatus(t, resp, http.StatusOK)
	it := synced.Items[0]
	if it.WordCount != 105 {
		t.Fatalf("wordCount = %d, want 105", it.WordCount)
	}
	if it.CollectedWords != 100 {
		t.Fatalf("collectedWords = %d, want 100 (cap per passage)", it.CollectedWords)
	}
	wbResp := env.do(http.MethodGet, "/api/v1/wordbook?limit=500", auth.Token, nil)
	assertStatus(t, wbResp, http.StatusOK)
	wb := decodeBody[wordbookListResponse](t, wbResp.body)
	if len(wb.Items) != 100 {
		t.Fatalf("wordbook items = %d, want 100", len(wb.Items))
	}
	for _, w := range wb.Items {
		if !strings.HasPrefix(w.ClientID, "auto:qx") || w.Source != "extension" || w.Context != strings.Join(tokens, " ")+"." {
			t.Fatalf("unexpected auto-collected item: %+v", w)
		}
	}

	// Replaying the same passage does not collect more; a new clientId with
	// the same words also collects nothing new.
	resp, replay := env.syncPassages(auth.Token, item)
	assertStatus(t, resp, http.StatusOK)
	if replay.Duplicates != 1 || replay.Items[0].CollectedWords != 0 {
		t.Fatalf("replay collected words: %+v", replay)
	}
	item2 := map[string]any{"clientId": "big-2", "kind": "article", "text": text}
	resp, synced = env.syncPassages(auth.Token, item2)
	assertStatus(t, resp, http.StatusOK)
	if synced.Items[0].CollectedWords != 0 {
		t.Fatalf("second passage collected %d words, want 0", synced.Items[0].CollectedWords)
	}
	wbResp = env.do(http.MethodGet, "/api/v1/wordbook?limit=500", auth.Token, nil)
	assertStatus(t, wbResp, http.StatusOK)
	if wb = decodeBody[wordbookListResponse](t, wbResp.body); len(wb.Items) != 100 {
		t.Fatalf("wordbook items = %d, want 100", len(wb.Items))
	}
}

func TestPassageListAndDetail(t *testing.T) {
	env := newTestEnv(t, nil)
	auth := env.register("alice", "Alice")

	p1Resp, _ := env.syncPassages(auth.Token, map[string]any{
		"clientId": "p1", "kind": "sentence", "text": "I like apples.", "translation": "我喜欢苹果。",
	})
	assertStatus(t, p1Resp, http.StatusOK)
	p1 := decodeBody[passageSyncResp](t, p1Resp.body).Items[0]

	p2Resp, _ := env.syncPassages(auth.Token, map[string]any{
		"clientId": "p2", "kind": "article", "title": "My Day", "sourceUrl": "https://example.com/day",
		"segments": []any{
			sentenceInput("I am reading a book. I go to school by bus.", "我正在读一本书。我乘公交车去上学。"),
			sentenceInput("I will play football after school.", "放学后我将踢足球。"),
		},
	})
	assertStatus(t, p2Resp, http.StatusOK)
	p2 := decodeBody[passageSyncResp](t, p2Resp.body).Items[0]

	p3Resp, _ := env.syncPassages(auth.Token, map[string]any{
		"clientId": "p3", "kind": "sentence", "text": "There is a book on the desk.", "translation": "桌子上有一本书。",
	})
	assertStatus(t, p3Resp, http.StatusOK)
	p3 := decodeBody[passageSyncResp](t, p3Resp.body).Items[0]

	if p1.ID >= p2.ID || p2.ID >= p3.ID {
		t.Fatalf("passage ids not ascending: %d, %d, %d", p1.ID, p2.ID, p3.ID)
	}
	if p2.SentenceCount != 3 || p2.WordCount != 7 || p2.GrammarCount != 2 {
		t.Fatalf("unexpected p2 counts: sentence=%d word=%d grammar=%d, want 3/7/2", p2.SentenceCount, p2.WordCount, p2.GrammarCount)
	}

	resp := env.do(http.MethodGet, "/api/v1/passages", auth.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	list := decodeBody[passageListResp](t, resp.body)
	if len(list.Items) != 3 || list.NextCursor != "" {
		t.Fatalf("passages = %d, nextCursor=%q", len(list.Items), list.NextCursor)
	}
	// Newest first.
	if list.Items[0].ID != p3.ID || list.Items[1].ID != p2.ID || list.Items[2].ID != p1.ID {
		t.Fatalf("unexpected order: %d, %d, %d", list.Items[0].ID, list.Items[1].ID, list.Items[2].ID)
	}
	s0 := list.Items[0]
	if s0.Kind != "sentence" || s0.Title != "" || s0.SourceURL != "" || s0.Preview != "There is a book on the desk." ||
		s0.SentenceCount != 1 || s0.WordCount != 2 || s0.GrammarCount != 1 {
		t.Fatalf("unexpected summary p3: %+v", s0)
	}
	assertRFC3339(t, "createdAt", s0.CreatedAt)
	assertRFC3339(t, "updatedAt", s0.UpdatedAt)
	s1 := list.Items[1]
	if s1.Kind != "article" || s1.Title != "My Day" || s1.SourceURL != "https://example.com/day" || s1.Preview != "I am reading a book." ||
		s1.SentenceCount != 3 || s1.WordCount != 7 || s1.GrammarCount != 2 {
		t.Fatalf("unexpected summary p2: %+v", s1)
	}
	s2 := list.Items[2]
	if s2.Kind != "sentence" || s2.Preview != "I like apples." || s2.SentenceCount != 1 || s2.WordCount != 2 {
		t.Fatalf("unexpected summary p1: %+v", s2)
	}

	// kind filter.
	resp = env.do(http.MethodGet, "/api/v1/passages?kind=article", auth.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	articles := decodeBody[passageListResp](t, resp.body)
	if len(articles.Items) != 1 || articles.Items[0].ID != p2.ID {
		t.Fatalf("article filter = %+v", articles.Items)
	}
	resp = env.do(http.MethodGet, "/api/v1/passages?kind=sentence", auth.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	sentences := decodeBody[passageListResp](t, resp.body)
	if len(sentences.Items) != 2 || sentences.Items[0].ID != p3.ID || sentences.Items[1].ID != p1.ID {
		t.Fatalf("sentence filter = %+v", sentences.Items)
	}
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/passages?kind=novel", auth.Token, nil), http.StatusBadRequest, "BAD_REQUEST")

	// Cursor pagination with limit=1.
	var (
		seen   []int64
		cursor string
		pages  int
	)
	for {
		path := "/api/v1/passages?limit=1"
		if cursor != "" {
			path += "&cursor=" + cursor
		}
		resp = env.do(http.MethodGet, path, auth.Token, nil)
		assertStatus(t, resp, http.StatusOK)
		page := decodeBody[passageListResp](t, resp.body)
		if len(page.Items) != 1 {
			t.Fatalf("limit=1 page = %d items", len(page.Items))
		}
		seen = append(seen, page.Items[0].ID)
		pages++
		cursor = page.NextCursor
		if cursor == "" {
			break
		}
		if pages > 10 {
			t.Fatalf("pagination did not terminate")
		}
	}
	if len(seen) != 3 || pages != 3 || seen[0] != p3.ID || seen[1] != p2.ID || seen[2] != p1.ID {
		t.Fatalf("paged %v over %d pages", seen, pages)
	}
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/passages?cursor=bad", auth.Token, nil), http.StatusBadRequest, "BAD_REQUEST")
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/passages?limit=0", auth.Token, nil), http.StatusBadRequest, "BAD_REQUEST")
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/passages?limit=abc", auth.Token, nil), http.StatusBadRequest, "BAD_REQUEST")
	// limit above the maximum is clamped rather than rejected.
	resp = env.do(http.MethodGet, "/api/v1/passages?limit=999", auth.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	if clamped := decodeBody[passageListResp](t, resp.body); len(clamped.Items) != 3 {
		t.Fatalf("clamped list = %d items", len(clamped.Items))
	}

	// Detail of the multi-sentence article.
	resp = env.do(http.MethodGet, "/api/v1/passages/"+strconv.FormatInt(p2.ID, 10), auth.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	detail := decodeBody[model.PassageDetail](t, resp.body)
	if detail.ID != p2.ID || detail.Kind != "article" || detail.Title != "My Day" || detail.Preview != "I am reading a book." {
		t.Fatalf("unexpected detail: %+v", detail)
	}
	if len(detail.Sentences) != 3 {
		t.Fatalf("detail sentences = %d, want 3", len(detail.Sentences))
	}
	if detail.Sentences[0].Text != "I am reading a book." || detail.Sentences[0].Translation != "我正在读一本书。" {
		t.Fatalf("detail sentence 0: %+v", detail.Sentences[0])
	}
	if detail.Sentences[1].Text != "I go to school by bus." || detail.Sentences[1].Translation != "我乘公交车去上学。" {
		t.Fatalf("detail sentence 1: %+v", detail.Sentences[1])
	}
	if detail.Sentences[2].Text != "I will play football after school." || detail.Sentences[2].Translation != "放学后我将踢足球。" {
		t.Fatalf("detail sentence 2: %+v", detail.Sentences[2])
	}
	if detail.Sentences[0].Grammar == nil || len(detail.Sentences[0].Grammar) != 1 || detail.Sentences[0].Grammar[0].Code != "present_continuous" {
		t.Fatalf("detail sentence 0 grammar = %+v", detail.Sentences[0].Grammar)
	}
	if len(detail.Sentences[2].Grammar) != 1 || detail.Sentences[2].Grammar[0].Code != "future" {
		t.Fatalf("detail sentence 2 grammar = %+v", detail.Sentences[2].Grammar)
	}
	if detail.Sentences[1].Grammar == nil {
		t.Fatalf("empty grammar must be non-nil")
	}

	// Another user sees nothing and cannot read alice's passages.
	bob := env.register("bob", "Bob")
	resp = env.do(http.MethodGet, "/api/v1/passages", bob.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	if bobList := decodeBody[passageListResp](t, resp.body); len(bobList.Items) != 0 || !strings.Contains(string(resp.body), `"items":[]`) {
		t.Fatalf("bob sees passages: %s", resp.body)
	}
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/passages/"+strconv.FormatInt(p1.ID, 10), bob.Token, nil), http.StatusNotFound, "NOT_FOUND")
}

func TestExamplesEndpoint(t *testing.T) {
	env := newTestEnv(t, nil)
	auth := env.register("alice", "Alice")

	_, r1 := env.syncPassages(auth.Token, map[string]any{
		"clientId": "e1", "kind": "sentence", "sourceUrl": "https://example.com/1",
		"text": "They abandoned the plan yesterday.", "translation": "他们昨天放弃了这个计划。",
	})
	p1 := r1.Items[0]
	_, r2 := env.syncPassages(auth.Token, map[string]any{
		"clientId": "e2", "kind": "article", "sourceUrl": "https://example.com/2",
		"segments": []any{
			sentenceInput("The plan is good.", "这个计划很好。"),
			sentenceInput("We should never abandon hope.", "我们绝不应该放弃希望。"),
		},
	})
	p2 := r2.Items[0]
	_, r3 := env.syncPassages(auth.Token, map[string]any{
		"clientId": "e3", "kind": "sentence",
		"text": "Students like apples.", "translation": "学生们喜欢苹果。",
	})
	p3 := r3.Items[0]

	// Case-insensitive, lemmatized query: "abandon" matches "abandoned" and
	// "abandon", newest sentence first.
	resp := env.do(http.MethodGet, "/api/v1/examples?word=abandon", auth.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	ex := decodeBody[examplesResp](t, resp.body)
	if len(ex.Items) != 2 {
		t.Fatalf("examples(abandon) = %d, want 2: %+v", len(ex.Items), ex.Items)
	}
	first := ex.Items[0]
	if first.PassageID != p2.ID || first.SentenceID != p2.Sentences[1].ID || first.Text != "We should never abandon hope." ||
		first.Translation != "我们绝不应该放弃希望。" || first.SourceURL != "https://example.com/2" {
		t.Fatalf("unexpected newest abandon example: %+v", first)
	}
	assertRFC3339(t, "createdAt", first.CreatedAt)
	if len(first.Grammar) != 1 || first.Grammar[0].Code != "modal_verbs" {
		t.Fatalf("unexpected example grammar: %+v", first.Grammar)
	}
	second := ex.Items[1]
	if second.PassageID != p1.ID || second.SentenceID != p1.Sentences[0].ID || second.Text != "They abandoned the plan yesterday." ||
		second.Translation != "他们昨天放弃了这个计划。" || second.SourceURL != "https://example.com/1" {
		t.Fatalf("unexpected second abandon example: %+v", second)
	}
	if len(second.Grammar) != 1 || second.Grammar[0].Code != "past_simple" || second.Grammar[0].Evidence != "abandoned" {
		t.Fatalf("unexpected example grammar: %+v", second.Grammar)
	}

	// Query normalization: uppercase and inflected forms resolve to the lemma.
	for _, word := range []string{"ABANDONED", "Abandon", "abandoning", "abandon!"} {
		resp = env.do(http.MethodGet, withQuery("/api/v1/examples", map[string]string{"word": word}), auth.Token, nil)
		assertStatus(t, resp, http.StatusOK)
		if got := decodeBody[examplesResp](t, resp.body); len(got.Items) != 2 {
			t.Errorf("examples(%q) = %d items, want 2", word, len(got.Items))
		}
	}

	resp = env.do(http.MethodGet, "/api/v1/examples?word=plans", auth.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	planEx := decodeBody[examplesResp](t, resp.body)
	if len(planEx.Items) != 2 {
		t.Fatalf("examples(plans) = %d, want 2", len(planEx.Items))
	}
	if planEx.Items[0].PassageID != p2.ID || planEx.Items[0].Text != "The plan is good." ||
		planEx.Items[1].PassageID != p1.ID || planEx.Items[1].Text != "They abandoned the plan yesterday." {
		t.Fatalf("unexpected plan examples: %+v", planEx.Items)
	}

	resp = env.do(http.MethodGet, "/api/v1/examples?word=students", auth.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	studentEx := decodeBody[examplesResp](t, resp.body)
	if len(studentEx.Items) != 1 || studentEx.Items[0].PassageID != p3.ID || studentEx.Items[0].Text != "Students like apples." {
		t.Fatalf("unexpected student examples: %+v", studentEx.Items)
	}
	if studentEx.Items[0].Grammar == nil {
		t.Fatalf("grammar must be a non-nil slice")
	}

	// limit applies and is clamped.
	resp = env.do(http.MethodGet, "/api/v1/examples?word=abandon&limit=1", auth.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	limited := decodeBody[examplesResp](t, resp.body)
	if len(limited.Items) != 1 || limited.Items[0].Text != "We should never abandon hope." {
		t.Fatalf("limited examples = %+v", limited.Items)
	}
	resp = env.do(http.MethodGet, "/api/v1/examples?word=abandon&limit=25", auth.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	if clamped := decodeBody[examplesResp](t, resp.body); len(clamped.Items) != 2 {
		t.Fatalf("clamped examples = %d items", len(clamped.Items))
	}

	// No results -> empty array, never null.
	for _, word := range []string{"unknownword", "the", "zzzz"} {
		resp = env.do(http.MethodGet, withQuery("/api/v1/examples", map[string]string{"word": word}), auth.Token, nil)
		assertStatus(t, resp, http.StatusOK)
		if !strings.Contains(string(resp.body), `"items":[]`) {
			t.Errorf("examples(%q) must return an empty array: %s", word, resp.body)
		}
	}

	// Validation.
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/examples", auth.Token, nil), http.StatusBadRequest, "BAD_REQUEST")
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/examples?word=", auth.Token, nil), http.StatusBadRequest, "BAD_REQUEST")
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/examples?word=abandon&limit=0", auth.Token, nil), http.StatusBadRequest, "BAD_REQUEST")
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/examples?word=abandon&limit=abc", auth.Token, nil), http.StatusBadRequest, "BAD_REQUEST")

	// Examples are per user.
	bob := env.register("bob", "Bob")
	resp = env.do(http.MethodGet, "/api/v1/examples?word=abandon", bob.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	if bobEx := decodeBody[examplesResp](t, resp.body); len(bobEx.Items) != 0 {
		t.Fatalf("bob sees alice's examples: %+v", bobEx.Items)
	}
}

func TestPassageSyncValidation(t *testing.T) {
	env := newTestEnv(t, nil)
	auth := env.register("alice", "Alice")

	// Too many items (> 20).
	tooMany := make([]any, 21)
	for i := range tooMany {
		tooMany[i] = map[string]any{"clientId": "c" + strconv.Itoa(i), "text": "Hello world."}
	}
	assertErrorCode(t, env.do(http.MethodPost, "/api/v1/passages/sync", auth.Token, map[string]any{"items": tooMany}), http.StatusBadRequest, "BAD_REQUEST")

	// Individual item validation errors.
	badItems := []struct {
		name string
		item map[string]any
	}{
		{"missing clientId", map[string]any{"text": "Hello world."}},
		{"blank clientId", map[string]any{"clientId": "   ", "text": "Hello world."}},
		{"long clientId", map[string]any{"clientId": strings.Repeat("c", 129), "text": "Hello world."}},
		{"invalid kind", map[string]any{"clientId": "c1", "kind": "novel", "text": "Hello world."}},
		{"long title", map[string]any{"clientId": "c1", "title": strings.Repeat("t", 201), "text": "Hello world."}},
		{"long sourceUrl", map[string]any{"clientId": "c1", "sourceUrl": "https://example.com/" + strings.Repeat("x", 2048), "text": "Hello world."}},
		{"empty content", map[string]any{"clientId": "c1"}},
		{"whitespace content", map[string]any{"clientId": "c1", "text": "   \n  "}},
		{"symbol only", map[string]any{"clientId": "c1", "text": "..."}},
		{"empty segments", map[string]any{"clientId": "c1", "segments": []any{sentenceInput("   ", "空")}}},
		{"text too long", map[string]any{"clientId": "c1", "text": strings.Repeat("a", 20001)}},
		{"translation too long", map[string]any{"clientId": "c1", "text": "Hello.", "translation": strings.Repeat("译", 20001)}},
		{"too many segments", map[string]any{"clientId": "c1", "segments": make([]any, 201)}},
		{"segments text too long", map[string]any{"clientId": "c1", "segments": []any{
			sentenceInput(strings.Repeat("a", 12000), ""),
			sentenceInput(strings.Repeat("b", 9000), ""),
		}}},
	}
	for _, tc := range badItems {
		t.Run(tc.name, func(t *testing.T) {
			resp := env.do(http.MethodPost, "/api/v1/passages/sync", auth.Token, map[string]any{"items": []any{tc.item}})
			assertErrorCode(t, resp, http.StatusBadRequest, "BAD_REQUEST")
		})
	}
	// A batch is rejected as a whole when one item is invalid.
	resp := env.do(http.MethodPost, "/api/v1/passages/sync", auth.Token, map[string]any{"items": []any{
		map[string]any{"clientId": "ok-1", "text": "Hello world."},
		map[string]any{"clientId": "", "text": "Missing client id."},
	}})
	assertErrorCode(t, resp, http.StatusBadRequest, "BAD_REQUEST")
	// Nothing from the rejected batch was stored.
	resp = env.do(http.MethodGet, "/api/v1/passages", auth.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	if list := decodeBody[passageListResp](t, resp.body); len(list.Items) != 0 {
		t.Fatalf("rejected batch stored %d passages", len(list.Items))
	}

	// Malformed JSON.
	assertErrorCode(t, env.doRaw(http.MethodPost, "/api/v1/passages/sync", auth.Token, strings.NewReader("{not json")), http.StatusBadRequest, "BAD_REQUEST")

	// Empty batch is accepted as a no-op with an empty items array.
	resp = env.do(http.MethodPost, "/api/v1/passages/sync", auth.Token, map[string]any{"items": []any{}})
	assertStatus(t, resp, http.StatusOK)
	if !strings.Contains(string(resp.body), `"items":[]`) {
		t.Fatalf("empty batch must encode items as []: %s", resp.body)
	}
	empty := decodeBody[passageSyncResp](t, resp.body)
	if empty.Accepted != 0 || empty.Duplicates != 0 {
		t.Fatalf("empty batch = %+v", empty)
	}

	// Exactly 20,000 runes is accepted; segments take precedence over text.
	limitText := strings.Repeat("a", 19999) + "."
	if len([]rune(limitText)) != 20000 {
		t.Fatalf("test setup: rune count = %d", len([]rune(limitText)))
	}
	resp = env.do(http.MethodPost, "/api/v1/passages/sync", auth.Token, map[string]any{"items": []any{
		map[string]any{"clientId": "limit-ok", "text": limitText},
	}})
	assertStatus(t, resp, http.StatusOK)
	if it := decodeBody[passageSyncResp](t, resp.body).Items[0]; it.SentenceCount != 1 {
		t.Fatalf("20000 runes should be accepted: %+v", it)
	}

	resp = env.do(http.MethodPost, "/api/v1/passages/sync", auth.Token, map[string]any{"items": []any{
		map[string]any{
			"clientId": "segments-win",
			"text":     "Text ignored.",
			"segments": []any{sentenceInput("Segments win.", "分段优先。")},
		},
	}})
	assertStatus(t, resp, http.StatusOK)
	win := decodeBody[passageSyncResp](t, resp.body).Items[0]
	if win.SentenceCount != 1 || win.Sentences[0].Text != "Segments win." || win.Sentences[0].Translation != "分段优先。" {
		t.Fatalf("segments should take precedence over text: %+v", win)
	}

	// Duplicate clientId inside one batch: first created, second duplicate.
	resp = env.do(http.MethodPost, "/api/v1/passages/sync", auth.Token, map[string]any{"items": []any{
		map[string]any{"clientId": "batch-dup", "text": "The apple is red.", "translation": "苹果是红色的。"},
		map[string]any{"clientId": "batch-dup", "text": "The apple is red.", "translation": "苹果是红色的。"},
	}})
	assertStatus(t, resp, http.StatusOK)
	batch := decodeBody[passageSyncResp](t, resp.body)
	if batch.Accepted != 1 {
		t.Fatalf("unexpected accepted count: %+v", batch)
	}
	if batch.Duplicates != 1 || len(batch.Items) != 2 {
		t.Fatalf("in-batch duplicate result: %+v", batch)
	}
	if batch.Items[0].Status != "created" || batch.Items[1].Status != "duplicate" || batch.Items[0].ID != batch.Items[1].ID {
		t.Fatalf("in-batch duplicate items: %+v", batch.Items)
	}
	if batch.Items[1].CollectedWords != 0 {
		t.Fatalf("duplicate item collected words: %+v", batch.Items[1])
	}
}
