package httpapi_test

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/kesry-mobile/snow-english/server/internal/model"
)

type wordbookItemV2 struct {
	ID           int64   `json:"id"`
	Word         string  `json:"word"`
	Status       string  `json:"status"`
	Frequency    int     `json:"frequency"`
	SnoozedUntil *string `json:"snoozedUntil"`
	UpdatedAt    string  `json:"updatedAt"`
}

type wordbookListV2 struct {
	Items      []wordbookItemV2 `json:"items"`
	NextCursor string           `json:"nextCursor"`
}

func (e *testEnv) listWordbookV2(token string) wordbookListV2 {
	e.t.Helper()
	resp := e.do(http.MethodGet, "/api/v1/wordbook", token, nil)
	assertStatus(e.t, resp, http.StatusOK)
	return decodeBody[wordbookListV2](e.t, resp.body)
}

func (e *testEnv) wordbookID(token, word string) int64 {
	e.t.Helper()
	list := e.listWordbookV2(token)
	for _, it := range list.Items {
		if it.Word == word {
			return it.ID
		}
	}
	e.t.Fatalf("wordbook item %q not found", word)
	return 0
}

func TestPriorityEndpoint(t *testing.T) {
	env := newTestEnv(t, nil)
	alice := env.register("alice", "Alice")
	bob := env.register("bob", "Bob")

	// "They abandoned the plan yesterday." appears three times across three
	// passages; "The plan is good." once.
	resp, s1 := env.syncPassages(alice.Token, map[string]any{
		"collectWords": false, "clientId": "p1", "kind": "sentence", "text": "They abandoned the plan yesterday.", "translation": "他们昨天放弃了这个计划。",
	})
	assertStatus(t, resp, http.StatusOK)
	if len(s1.Items) != 1 || s1.Items[0].ID <= 0 {
		t.Fatalf("sentence sync = %+v", s1)
	}
	resp, synced := env.syncPassages(alice.Token, map[string]any{
		"collectWords": false, "clientId": "p2", "kind": "article", "title": "Plan article",
		"segments": []any{
			sentenceInput("They abandoned the plan yesterday.", "他们昨天放弃了这个计划。"),
			sentenceInput("The plan is good.", "这个计划很好。"),
		},
	})
	assertStatus(t, resp, http.StatusOK)
	if len(synced.Items) != 1 || synced.Items[0].ID <= 0 {
		t.Fatalf("article sync = %+v", synced)
	}
	resp, s3 := env.syncPassages(alice.Token, map[string]any{
		"collectWords": false, "clientId": "p3", "kind": "sentence", "text": "They abandoned the plan yesterday.", "translation": "他们昨天放弃了这个计划。",
	})
	assertStatus(t, resp, http.StatusOK)
	if len(s3.Items) != 1 || s3.Items[0].ID <= 0 {
		t.Fatalf("third sentence sync = %+v", s3)
	}

	resp = env.do(http.MethodGet, "/api/v1/priority", alice.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	priority := decodeBody[model.PriorityResponse](t, resp.body)

	// Words: plan (4) first, then abandon/yesterday (3, word asc), then good (1).
	wantOrder := []string{"plan", "abandon", "yesterday", "good"}
	if len(priority.Words) != len(wantOrder) {
		t.Fatalf("priority words = %d, want %d: %+v", len(priority.Words), len(wantOrder), priority.Words)
	}
	for i, want := range wantOrder {
		if priority.Words[i].Word != want {
			t.Fatalf("priority words[%d] = %q, want %q (%+v)", i, priority.Words[i].Word, want, priority.Words)
		}
	}
	plan := priority.Words[0]
	if plan.Occurrences != 4 || plan.SentenceCount != 4 || plan.WordID != nil || plan.WordbookID != nil {
		t.Fatalf("plan priority word = %+v", plan)
	}
	if plan.Translation != "" || plan.Phonetic != "" || plan.PartOfSpeech != "" {
		t.Fatalf("plan should have empty display fields (not in dictionary/wordbook): %+v", plan)
	}
	assertRFC3339(t, "plan lastSeenAt", plan.LastSeenAt)

	// abandon is in the seeded dictionary: wordId, translation, phonetic and
	// partOfSpeech come from the dictionary.
	abandon := priority.Words[1]
	abandonIDs := env.wordIDs("abandon")
	if len(abandonIDs["abandon"]) == 0 {
		t.Fatalf("seed word abandon not found")
	}
	if abandon.WordID == nil || *abandon.WordID != abandonIDs["abandon"][0] {
		t.Fatalf("abandon wordId = %v, want %d", abandon.WordID, abandonIDs["abandon"][0])
	}
	if abandon.WordbookID != nil {
		t.Fatalf("abandon wordbookId = %v, want nil (not in wordbook)", abandon.WordbookID)
	}
	if abandon.Translation != "放弃；抛弃" || abandon.Phonetic != "/əˈbændən/" || abandon.PartOfSpeech != "v." {
		t.Fatalf("abandon display fields = %+v", abandon)
	}
	if abandon.Occurrences != 3 || abandon.SentenceCount != 3 {
		t.Fatalf("abandon counts = %d/%d, want 3/3", abandon.Occurrences, abandon.SentenceCount)
	}
	yesterday := priority.Words[2]
	if yesterday.WordID != nil || yesterday.Occurrences != 3 || yesterday.SentenceCount != 3 {
		t.Fatalf("yesterday priority word = %+v", yesterday)
	}
	good := priority.Words[3]
	if good.Occurrences != 1 || good.SentenceCount != 1 {
		t.Fatalf("good priority word = %+v", good)
	}

	// Sentences: the repeated sentence first with occurrences and grammar.
	if len(priority.Sentences) != 2 {
		t.Fatalf("priority sentences = %d, want 2: %+v", len(priority.Sentences), priority.Sentences)
	}
	first := priority.Sentences[0]
	if first.Text != "They abandoned the plan yesterday." || first.Translation != "他们昨天放弃了这个计划。" || first.Occurrences != 3 {
		t.Fatalf("priority sentence[0] = %+v", first)
	}
	if len(first.Grammar) != 1 || first.Grammar[0].Code != "past_simple" {
		t.Fatalf("priority sentence[0] grammar = %+v", first.Grammar)
	}
	assertRFC3339(t, "sentence lastSeenAt", first.LastSeenAt)
	second := priority.Sentences[1]
	if second.Text != "The plan is good." || second.Translation != "这个计划很好。" || second.Occurrences != 1 {
		t.Fatalf("priority sentence[1] = %+v", second)
	}

	// limit caps both lists.
	resp = env.do(http.MethodGet, withQuery("/api/v1/priority", map[string]string{"limit": "1"}), alice.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	limited := decodeBody[model.PriorityResponse](t, resp.body)
	if len(limited.Words) != 1 || limited.Words[0].Word != "plan" || len(limited.Sentences) != 1 || limited.Sentences[0].Occurrences != 3 {
		t.Fatalf("limited priority = %+v", limited)
	}
	// limit validation and clamping.
	assertErrorCode(t, env.do(http.MethodGet, withQuery("/api/v1/priority", map[string]string{"limit": "0"}), alice.Token, nil), http.StatusBadRequest, "BAD_REQUEST")
	assertErrorCode(t, env.do(http.MethodGet, withQuery("/api/v1/priority", map[string]string{"limit": "abc"}), alice.Token, nil), http.StatusBadRequest, "BAD_REQUEST")
	assertStatus(t, env.do(http.MethodGet, withQuery("/api/v1/priority", map[string]string{"limit": "100"}), alice.Token, nil), http.StatusOK)

	// Isolation: bob has no data at all.
	resp = env.do(http.MethodGet, "/api/v1/priority", bob.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	bobPriority := decodeBody[model.PriorityResponse](t, resp.body)
	if len(bobPriority.Words) != 0 || len(bobPriority.Sentences) != 0 {
		t.Fatalf("bob priority should be empty: %+v", bobPriority)
	}
	if !strings.Contains(string(resp.body), `"words":[]`) || !strings.Contains(string(resp.body), `"sentences":[]`) {
		t.Fatalf("empty priority should encode as arrays: %s", resp.body)
	}
	// bob's own sentence counts only his data.
	_, _ = env.syncPassages(bob.Token, map[string]any{
		"collectWords": false, "clientId": "b1", "kind": "sentence", "text": "They abandoned the plan yesterday.", "translation": "他们昨天放弃了这个计划。",
	})
	resp = env.do(http.MethodGet, "/api/v1/priority", bob.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	bobPriority = decodeBody[model.PriorityResponse](t, resp.body)
	if len(bobPriority.Words) != 3 {
		t.Fatalf("bob priority words = %+v", bobPriority.Words)
	}
	for _, w := range bobPriority.Words {
		if w.Occurrences != 1 || w.SentenceCount != 1 {
			t.Fatalf("bob word counts should be 1: %+v", w)
		}
		if w.WordbookID != nil {
			t.Fatalf("bob wordbookId should be nil: %+v", w)
		}
	}
	if len(bobPriority.Sentences) != 1 || bobPriority.Sentences[0].Occurrences != 1 {
		t.Fatalf("bob priority sentences = %+v", bobPriority.Sentences)
	}
	// Alice's counts are unaffected by bob's data.
	resp = env.do(http.MethodGet, "/api/v1/priority", alice.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	alicePriority := decodeBody[model.PriorityResponse](t, resp.body)
	if alicePriority.Words[0].Word != "plan" || alicePriority.Words[0].Occurrences != 4 || alicePriority.Sentences[0].Occurrences != 3 {
		t.Fatalf("alice priority changed after bob's data: %+v", alicePriority)
	}
}

func TestPriorityFilters(t *testing.T) {
	env := newTestEnv(t, nil)
	alice := env.register("alice", "Alice")

	// Sentences: abandon x2, plan x2, and one occurrence each of hope, absorb,
	// water, accomplish, task, adapt, admire, courage, advertise, new, product.
	_, p1 := env.syncPassages(alice.Token, map[string]any{
		"collectWords": false, "clientId": "p1", "kind": "article", "title": "Mixed article",
		"segments": []any{
			sentenceInput("We abandon the plan.", "我们放弃这个计划。"),
			sentenceInput("We abandon hope.", "我们放弃希望。"),
		},
	})
	if len(p1.Items) != 1 || p1.Items[0].ID <= 0 {
		t.Fatalf("article sync = %+v", p1)
	}
	for i, text := range []string{
		"We absorb water.",
		"We accomplish the task.",
		"We adapt the plan.",
		"I admire her courage.",
		"They advertise a new product.",
	} {
		resp, synced := env.syncPassages(alice.Token, map[string]any{
			"collectWords": false, "clientId": "p" + strconv.Itoa(i+2), "kind": "sentence", "text": text,
		})
		assertStatus(t, resp, http.StatusOK)
		if len(synced.Items) != 1 || synced.Items[0].ID <= 0 {
			t.Fatalf("sentence sync %q = %+v", text, synced)
		}
	}

	// Wordbook: abandon is mastered; absorb is snoozed into the future.
	resp := env.do(http.MethodPost, "/api/v1/wordbook/sync", alice.Token, map[string]any{"items": []any{
		map[string]any{"clientId": "w-abandon", "word": "abandon", "translation": "放弃（单词本）", "source": "extension"},
		map[string]any{"clientId": "w-absorb", "word": "absorb", "translation": "吸收", "source": "extension"},
	}})
	assertStatus(t, resp, http.StatusOK)
	abandonWbID := env.wordbookID(alice.Token, "abandon")
	absorbWbID := env.wordbookID(alice.Token, "absorb")
	resp = env.do(http.MethodPatch, idPath("/api/v1/wordbook/", abandonWbID), alice.Token, map[string]any{"status": "mastered"})
	assertStatus(t, resp, http.StatusOK)
	resp = env.do(http.MethodPatch, idPath("/api/v1/wordbook/", absorbWbID), alice.Token, map[string]any{"snoozedUntil": "2027-01-01T00:00:00Z"})
	assertStatus(t, resp, http.StatusOK)

	// Progress: accomplish is not due yet, advertise is mastered, adapt is
	// overdue (visible), admire is new with a future due date (visible).
	ids := env.wordIDs("accomplish", "advertise", "adapt", "admire")
	for _, w := range []string{"accomplish", "advertise", "adapt", "admire"} {
		if len(ids[w]) == 0 {
			t.Fatalf("seed word %s not found", w)
		}
	}
	future := time.Now().UTC().Add(24 * time.Hour).Format(time.RFC3339)
	past := time.Now().UTC().Add(-24 * time.Hour).Format(time.RFC3339)
	resp = env.do(http.MethodPost, "/api/v1/progress/sync", alice.Token, map[string]any{"items": []any{
		map[string]any{"wordId": ids["accomplish"][0], "state": "learning", "dueAt": future},
		map[string]any{"wordId": ids["advertise"][0], "state": "mastered", "dueAt": past},
		map[string]any{"wordId": ids["adapt"][0], "state": "learning", "dueAt": past},
		map[string]any{"wordId": ids["admire"][0], "state": "new", "dueAt": future},
	}})
	assertStatus(t, resp, http.StatusOK)

	readPriority := func() model.PriorityResponse {
		t.Helper()
		resp := env.do(http.MethodGet, "/api/v1/priority", alice.Token, nil)
		assertStatus(t, resp, http.StatusOK)
		return decodeBody[model.PriorityResponse](t, resp.body)
	}
	byWord := func(p model.PriorityResponse) map[string]model.PriorityWord {
		out := map[string]model.PriorityWord{}
		for _, w := range p.Words {
			out[w.Word] = w
		}
		return out
	}

	priority := readPriority()
	words := byWord(priority)
	for _, hidden := range []string{"abandon", "absorb", "accomplish", "advertise"} {
		if _, ok := words[hidden]; ok {
			t.Fatalf("word %q should be filtered out: %+v", hidden, priority.Words)
		}
	}
	wantVisible := []string{"plan", "adapt", "admire", "courage", "hope", "new", "product", "task", "water"}
	if len(priority.Words) != len(wantVisible) {
		t.Fatalf("visible words = %d, want %d: %+v", len(priority.Words), len(wantVisible), priority.Words)
	}
	for _, want := range wantVisible {
		if _, ok := words[want]; !ok {
			t.Fatalf("word %q missing from priority: %+v", want, priority.Words)
		}
	}
	if priority.Words[0].Word != "plan" || priority.Words[0].Occurrences != 2 {
		t.Fatalf("plan should be first with 2 occurrences: %+v", priority.Words[0])
	}
	if words["plan"].WordID != nil || words["plan"].WordbookID != nil {
		t.Fatalf("plan ids = %v/%v, want nil/nil", words["plan"].WordID, words["plan"].WordbookID)
	}
	adapt := words["adapt"]
	if adapt.WordID == nil || *adapt.WordID != ids["adapt"][0] || adapt.Occurrences != 1 {
		t.Fatalf("adapt word = %+v", adapt)
	}
	if adapt.Translation != "适应；使适应" || adapt.Phonetic != "/əˈdæpt/" || adapt.PartOfSpeech != "v." {
		t.Fatalf("adapt display fields = %+v", adapt)
	}
	// Sentences are never filtered.
	if len(priority.Sentences) != 7 {
		t.Fatalf("priority sentences = %d, want 7", len(priority.Sentences))
	}

	// Un-mastering abandon brings it back with its wordbook fields.
	resp = env.do(http.MethodPatch, idPath("/api/v1/wordbook/", abandonWbID), alice.Token, map[string]any{"status": "learning"})
	assertStatus(t, resp, http.StatusOK)
	priority = readPriority()
	words = byWord(priority)
	abandon, ok := words["abandon"]
	if !ok {
		t.Fatalf("abandon should be visible after un-mastering: %+v", priority.Words)
	}
	if abandon.Occurrences != 2 || abandon.SentenceCount != 2 {
		t.Fatalf("abandon counts = %d/%d, want 2/2", abandon.Occurrences, abandon.SentenceCount)
	}
	if abandon.WordbookID == nil || *abandon.WordbookID != abandonWbID {
		t.Fatalf("abandon wordbookId = %v, want %d", abandon.WordbookID, abandonWbID)
	}
	if abandon.Translation != "放弃（单词本）" || abandon.Phonetic != "/əˈbændən/" || abandon.PartOfSpeech != "v." {
		t.Fatalf("abandon display fields = %+v", abandon)
	}
	if len(priority.Words) != 10 {
		t.Fatalf("visible words = %d, want 10", len(priority.Words))
	}

	// Moving absorb's snooze into the past brings it back.
	resp = env.do(http.MethodPatch, idPath("/api/v1/wordbook/", absorbWbID), alice.Token, map[string]any{"snoozedUntil": past})
	assertStatus(t, resp, http.StatusOK)
	priority = readPriority()
	words = byWord(priority)
	if _, ok := words["absorb"]; !ok {
		t.Fatalf("absorb should be visible after its snooze expired: %+v", priority.Words)
	}
	if len(priority.Words) != 11 {
		t.Fatalf("visible words = %d, want 11", len(priority.Words))
	}

	// adapt becomes due in the future -> hidden; due in the past -> visible.
	resp = env.do(http.MethodPost, "/api/v1/progress/sync", alice.Token, map[string]any{"items": []any{
		map[string]any{"wordId": ids["adapt"][0], "state": "learning", "dueAt": future},
	}})
	assertStatus(t, resp, http.StatusOK)
	if _, ok := byWord(readPriority())["adapt"]; ok {
		t.Fatalf("adapt should be hidden while its due date is in the future")
	}
	resp = env.do(http.MethodPost, "/api/v1/progress/sync", alice.Token, map[string]any{"items": []any{
		map[string]any{"wordId": ids["adapt"][0], "state": "learning", "dueAt": past},
	}})
	assertStatus(t, resp, http.StatusOK)
	if _, ok := byWord(readPriority())["adapt"]; !ok {
		t.Fatalf("adapt should be visible when overdue")
	}

	// A future progress snooze hides admire even though its state is "new".
	resp = env.do(http.MethodPost, "/api/v1/progress/sync", alice.Token, map[string]any{"items": []any{
		map[string]any{"wordId": ids["admire"][0], "state": "new", "dueAt": future, "snoozedUntil": "2027-01-01T00:00:00Z"},
	}})
	assertStatus(t, resp, http.StatusOK)
	if _, ok := byWord(readPriority())["admire"]; ok {
		t.Fatalf("admire should be hidden while snoozed")
	}
	resp = env.do(http.MethodPost, "/api/v1/progress/sync", alice.Token, map[string]any{"items": []any{
		map[string]any{"wordId": ids["admire"][0], "state": "new", "dueAt": future, "snoozedUntil": past},
	}})
	assertStatus(t, resp, http.StatusOK)
	if _, ok := byWord(readPriority())["admire"]; !ok {
		t.Fatalf("admire should be visible after its snooze expired")
	}
}

func TestWordbookFrequencyAndSnooze(t *testing.T) {
	env := newTestEnv(t, nil)
	alice := env.register("alice", "Alice")
	bob := env.register("bob", "Bob")

	resp := env.do(http.MethodPost, "/api/v1/wordbook/sync", alice.Token, map[string]any{"items": []any{
		map[string]any{"clientId": "w1", "word": "abandon", "translation": "放弃；抛弃", "source": "extension"},
		map[string]any{"clientId": "w2", "word": "ability", "translation": "能力", "source": "extension"},
	}})
	assertStatus(t, resp, http.StatusOK)
	// Two sentences contain "abandon"; none contain "ability".
	resp, synced := env.syncPassages(alice.Token, map[string]any{
		"collectWords": false, "clientId": "p1", "kind": "article", "title": "Abandon article",
		"segments": []any{
			sentenceInput("We abandon the plan.", "我们放弃这个计划。"),
			sentenceInput("Never abandon hope.", "永远不要放弃希望。"),
		},
	})
	assertStatus(t, resp, http.StatusOK)
	if len(synced.Items) != 1 || synced.Items[0].ID <= 0 {
		t.Fatalf("passage sync = %+v", synced)
	}

	list := env.listWordbookV2(alice.Token)
	if len(list.Items) != 2 {
		t.Fatalf("wordbook items = %d, want 2: %+v", len(list.Items), list.Items)
	}
	byWord := map[string]wordbookItemV2{}
	for _, it := range list.Items {
		byWord[it.Word] = it
		if it.SnoozedUntil != nil {
			t.Fatalf("snoozedUntil should be nil initially: %+v", it)
		}
	}
	if byWord["abandon"].Frequency != 2 {
		t.Fatalf("abandon frequency = %d, want 2", byWord["abandon"].Frequency)
	}
	if byWord["ability"].Frequency != 0 {
		t.Fatalf("ability frequency = %d, want 0", byWord["ability"].Frequency)
	}
	abandonID := byWord["abandon"].ID

	// PATCH sets status and snoozedUntil together.
	resp = env.do(http.MethodPatch, idPath("/api/v1/wordbook/", abandonID), alice.Token, map[string]any{
		"status": "learning", "snoozedUntil": "2027-01-01T00:00:00Z",
	})
	assertStatus(t, resp, http.StatusOK)
	patched := decodeBody[wordbookItemV2](t, resp.body)
	if patched.Status != "learning" || patched.SnoozedUntil == nil || *patched.SnoozedUntil != "2027-01-01T00:00:00Z" || patched.Frequency != 2 {
		t.Fatalf("patched item = %+v", patched)
	}
	// The list reflects it.
	list = env.listWordbookV2(alice.Token)
	for _, it := range list.Items {
		if it.Word == "abandon" {
			if it.SnoozedUntil == nil || *it.SnoozedUntil != "2027-01-01T00:00:00Z" {
				t.Fatalf("list snoozedUntil = %v", it.SnoozedUntil)
			}
		}
	}

	// An explicit null clears snoozedUntil and keeps the status.
	resp = env.do(http.MethodPatch, idPath("/api/v1/wordbook/", abandonID), alice.Token, map[string]any{"snoozedUntil": nil})
	assertStatus(t, resp, http.StatusOK)
	cleared := decodeBody[wordbookItemV2](t, resp.body)
	if cleared.SnoozedUntil != nil || cleared.Status != "learning" {
		t.Fatalf("cleared item = %+v", cleared)
	}

	// Setting snoozedUntil again and then patching only the status keeps it.
	resp = env.do(http.MethodPatch, idPath("/api/v1/wordbook/", abandonID), alice.Token, map[string]any{"snoozedUntil": "2027-02-01T00:00:00Z"})
	assertStatus(t, resp, http.StatusOK)
	resp = env.do(http.MethodPatch, idPath("/api/v1/wordbook/", abandonID), alice.Token, map[string]any{"status": "mastered"})
	assertStatus(t, resp, http.StatusOK)
	statusOnly := decodeBody[wordbookItemV2](t, resp.body)
	if statusOnly.Status != "mastered" || statusOnly.SnoozedUntil == nil || *statusOnly.SnoozedUntil != "2027-02-01T00:00:00Z" {
		t.Fatalf("status-only patch lost snoozedUntil: %+v", statusOnly)
	}

	// A timezone offset is normalized to UTC.
	resp = env.do(http.MethodPatch, idPath("/api/v1/wordbook/", abandonID), alice.Token, map[string]any{"snoozedUntil": "2027-01-01T08:00:00+08:00"})
	assertStatus(t, resp, http.StatusOK)
	normalized := decodeBody[wordbookItemV2](t, resp.body)
	if normalized.SnoozedUntil == nil || *normalized.SnoozedUntil != "2027-01-01T00:00:00Z" {
		t.Fatalf("normalized snoozedUntil = %v", normalized.SnoozedUntil)
	}

	// Validation and ownership.
	assertErrorCode(t, env.do(http.MethodPatch, idPath("/api/v1/wordbook/", abandonID), alice.Token, map[string]any{"snoozedUntil": "not-a-time"}), http.StatusBadRequest, "BAD_REQUEST")
	assertErrorCode(t, env.do(http.MethodPatch, idPath("/api/v1/wordbook/", abandonID), alice.Token, map[string]any{"snoozedUntil": 123}), http.StatusBadRequest, "BAD_REQUEST")
	assertErrorCode(t, env.do(http.MethodPatch, idPath("/api/v1/wordbook/", abandonID), alice.Token, map[string]any{}), http.StatusBadRequest, "BAD_REQUEST")
	assertErrorCode(t, env.do(http.MethodPatch, idPath("/api/v1/wordbook/", abandonID), alice.Token, map[string]any{"status": "bogus"}), http.StatusBadRequest, "BAD_REQUEST")
	assertErrorCode(t, env.doRaw(http.MethodPatch, idPath("/api/v1/wordbook/", abandonID), alice.Token, strings.NewReader("{")), http.StatusBadRequest, "BAD_REQUEST")
	assertErrorCode(t, env.do(http.MethodPatch, "/api/v1/wordbook/999999", alice.Token, map[string]any{"status": "new"}), http.StatusNotFound, "NOT_FOUND")
	assertErrorCode(t, env.do(http.MethodPatch, "/api/v1/wordbook/abc", alice.Token, map[string]any{"status": "new"}), http.StatusBadRequest, "BAD_REQUEST")
	assertErrorCode(t, env.do(http.MethodPatch, idPath("/api/v1/wordbook/", abandonID), bob.Token, map[string]any{"status": "new"}), http.StatusNotFound, "NOT_FOUND")
	// bob sees none of alice's wordbook items.
	if bobList := env.listWordbookV2(bob.Token); len(bobList.Items) != 0 {
		t.Fatalf("bob wordbook = %+v", bobList.Items)
	}
}

func TestExamplesOccurrencesOrder(t *testing.T) {
	env := newTestEnv(t, nil)
	alice := env.register("alice", "Alice")
	bob := env.register("bob", "Bob")

	// "They abandoned the plan." appears twice inside one article.
	resp, synced := env.syncPassages(alice.Token, map[string]any{
		"collectWords": false, "clientId": "p1", "kind": "article", "title": "Plan article",
		"segments": []any{
			sentenceInput("They abandoned the plan.", "他们放弃了这个计划。"),
			sentenceInput("The plan is good.", "这个计划很好。"),
			sentenceInput("They abandoned the plan.", "他们放弃了这个计划。"),
		},
	})
	assertStatus(t, resp, http.StatusOK)
	if len(synced.Items) != 1 || synced.Items[0].SentenceCount != 3 {
		t.Fatalf("article sync = %+v", synced)
	}
	resp, synced = env.syncPassages(alice.Token, map[string]any{
		"collectWords": false, "clientId": "p2", "kind": "sentence", "text": "We plan ahead.", "translation": "我们提前计划。",
	})
	assertStatus(t, resp, http.StatusOK)
	if len(synced.Items) != 1 || synced.Items[0].ID <= 0 {
		t.Fatalf("sentence sync = %+v", synced)
	}

	resp = env.do(http.MethodGet, withQuery("/api/v1/examples", map[string]string{"word": "plan"}), alice.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	examples := decodeBody[examplesResp](t, resp.body)
	if len(examples.Items) != 4 {
		t.Fatalf("plan examples = %d, want 4: %+v", len(examples.Items), examples.Items)
	}
	wantOccurrences := []int{2, 2, 1, 1}
	for i, want := range wantOccurrences {
		if examples.Items[i].Occurrences != want {
			t.Fatalf("example[%d] occurrences = %d, want %d (%+v)", i, examples.Items[i].Occurrences, want, examples.Items[i])
		}
	}
	// The two repeated sentences come first (newest id first); the single
	// occurrences follow, newest first.
	if examples.Items[0].Text != "They abandoned the plan." || examples.Items[1].Text != "They abandoned the plan." {
		t.Fatalf("repeated examples should come first: %+v", examples.Items)
	}
	if examples.Items[2].Text != "We plan ahead." || examples.Items[3].Text != "The plan is good." {
		t.Fatalf("single-occurrence order is wrong: %+v", examples.Items)
	}
	if examples.Items[0].PassageID != examples.Items[1].PassageID {
		t.Fatalf("repeated examples should share a passage: %+v", examples.Items[:2])
	}
	if len(examples.Items[0].Grammar) != 1 || examples.Items[0].Grammar[0].Code != "past_simple" {
		t.Fatalf("repeated example grammar = %+v", examples.Items[0].Grammar)
	}
	// The limit keeps the most repeated entries.
	resp = env.do(http.MethodGet, withQuery("/api/v1/examples", map[string]string{"word": "plan", "limit": "2"}), alice.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	limited := decodeBody[examplesResp](t, resp.body)
	if len(limited.Items) != 2 || limited.Items[0].Occurrences != 2 || limited.Items[1].Occurrences != 2 {
		t.Fatalf("limited examples = %+v", limited.Items)
	}
	// abandon appears in the two repeated sentences.
	resp = env.do(http.MethodGet, withQuery("/api/v1/examples", map[string]string{"word": "abandon"}), alice.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	abandonExamples := decodeBody[examplesResp](t, resp.body)
	if len(abandonExamples.Items) != 2 {
		t.Fatalf("abandon examples = %d, want 2", len(abandonExamples.Items))
	}
	for _, ex := range abandonExamples.Items {
		if ex.Occurrences != 2 {
			t.Fatalf("abandon example occurrences = %d, want 2", ex.Occurrences)
		}
	}
	// bob has no examples of his own.
	resp = env.do(http.MethodGet, withQuery("/api/v1/examples", map[string]string{"word": "plan"}), bob.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	if bobExamples := decodeBody[examplesResp](t, resp.body); len(bobExamples.Items) != 0 {
		t.Fatalf("bob examples = %+v", bobExamples.Items)
	}
}

func TestProgressSnoozedUntil(t *testing.T) {
	env := newTestEnv(t, nil)
	alice := env.register("alice", "Alice")
	bob := env.register("bob", "Bob")

	ids := env.wordIDs("abandon")
	if len(ids["abandon"]) == 0 {
		t.Fatalf("seed word abandon not found")
	}
	wordID := ids["abandon"][0]
	due := "2026-12-20T00:00:00Z"

	// snoozedUntil is accepted and normalized to UTC.
	resp := env.do(http.MethodPost, "/api/v1/progress/sync", alice.Token, map[string]any{"items": []any{
		map[string]any{
			"wordId": wordID, "state": "review", "dueAt": due,
			"lastReviewedAt": "2026-12-22T00:00:00Z", "snoozedUntil": "2027-01-01T08:00:00+08:00", "ease": 2.5,
		},
	}})
	assertStatus(t, resp, http.StatusOK)
	if accepted := decodeBody[struct {
		Accepted int `json:"accepted"`
	}](t, resp.body); accepted.Accepted != 1 {
		t.Fatalf("accepted = %d, want 1", accepted.Accepted)
	}

	readProgress := func() []model.Progress {
		t.Helper()
		resp := env.do(http.MethodGet, "/api/v1/progress", alice.Token, nil)
		assertStatus(t, resp, http.StatusOK)
		return decodeBody[progressListResponse](t, resp.body).Items
	}
	items := readProgress()
	if len(items) != 1 {
		t.Fatalf("progress items = %d, want 1", len(items))
	}
	if items[0].SnoozedUntil == nil || *items[0].SnoozedUntil != "2027-01-01T00:00:00Z" {
		t.Fatalf("snoozedUntil = %v, want 2027-01-01T00:00:00Z", items[0].SnoozedUntil)
	}
	if items[0].State != "review" || items[0].LastReviewedAt == nil || *items[0].LastReviewedAt != "2026-12-22T00:00:00Z" {
		t.Fatalf("progress item = %+v", items[0])
	}

	// Omitting snoozedUntil clears it (sync replaces the row state).
	resp = env.do(http.MethodPost, "/api/v1/progress/sync", alice.Token, map[string]any{"items": []any{
		map[string]any{"wordId": wordID, "state": "review", "dueAt": due, "ease": 2.5},
	}})
	assertStatus(t, resp, http.StatusOK)
	if items := readProgress(); len(items) != 1 || items[0].SnoozedUntil != nil {
		t.Fatalf("snoozedUntil should be cleared: %+v", items)
	}

	// An empty string is treated as null.
	resp = env.do(http.MethodPost, "/api/v1/progress/sync", alice.Token, map[string]any{"items": []any{
		map[string]any{"wordId": wordID, "state": "review", "dueAt": due, "ease": 2.5, "snoozedUntil": ""},
	}})
	assertStatus(t, resp, http.StatusOK)
	if items := readProgress(); len(items) != 1 || items[0].SnoozedUntil != nil {
		t.Fatalf("empty snoozedUntil should clear: %+v", items)
	}

	// A future snooze is stored.
	resp = env.do(http.MethodPost, "/api/v1/progress/sync", alice.Token, map[string]any{"items": []any{
		map[string]any{"wordId": wordID, "state": "review", "dueAt": due, "ease": 2.5, "snoozedUntil": "2027-03-01T00:00:00Z"},
	}})
	assertStatus(t, resp, http.StatusOK)
	if items := readProgress(); len(items) != 1 || items[0].SnoozedUntil == nil || *items[0].SnoozedUntil != "2027-03-01T00:00:00Z" {
		t.Fatalf("snoozedUntil should be stored: %+v", items)
	}

	// Invalid snoozedUntil is rejected.
	assertErrorCode(t, env.do(http.MethodPost, "/api/v1/progress/sync", alice.Token, map[string]any{"items": []any{
		map[string]any{"wordId": wordID, "state": "review", "dueAt": due, "snoozedUntil": "tomorrow"},
	}}), http.StatusBadRequest, "BAD_REQUEST")

	// Isolation: bob's progress is empty and his snooze does not affect alice.
	resp = env.do(http.MethodGet, "/api/v1/progress", bob.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	if bobItems := decodeBody[progressListResponse](t, resp.body).Items; len(bobItems) != 0 {
		t.Fatalf("bob progress = %+v", bobItems)
	}
	resp = env.do(http.MethodPost, "/api/v1/progress/sync", bob.Token, map[string]any{"items": []any{
		map[string]any{"wordId": wordID, "state": "new", "dueAt": due, "ease": 2.5},
	}})
	assertStatus(t, resp, http.StatusOK)
	if items := readProgress(); len(items) != 1 || items[0].SnoozedUntil == nil || *items[0].SnoozedUntil != "2027-03-01T00:00:00Z" {
		t.Fatalf("bob's sync changed alice's progress: %+v", items)
	}
}
