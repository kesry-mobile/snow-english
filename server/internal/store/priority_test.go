package store_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/kesry-mobile/snow-english/server/internal/model"
	"github.com/kesry-mobile/snow-english/server/internal/store"
)

// addDictionaryWord inserts a pack word used by priority tests and returns its
// id.
func addDictionaryWord(t *testing.T, st *store.Store, headword, meaning, phonetic, pos string) int64 {
	t.Helper()
	ctx := context.Background()
	exists, err := st.PackExists(ctx, "cet4")
	if err != nil {
		t.Fatalf("PackExists: %v", err)
	}
	if !exists {
		if err := st.UpsertPack(ctx, model.WordPack{
			Code: "cet4", Name: "四级", Description: "d", Level: "cet4", SortOrder: 1, Version: "v1", UpdatedAt: t1,
		}); err != nil {
			t.Fatalf("UpsertPack: %v", err)
		}
	}
	if err := st.UpsertWord(ctx, model.Word{
		PackCode: "cet4", Headword: headword, PhoneticUk: phonetic, PhoneticUs: phonetic, PartOfSpeech: pos,
		Definitions: []model.Definition{{Pos: pos, Meaning: meaning}},
		Phrases:     []model.Phrase{}, Tags: []string{"cet4"}, Difficulty: 2, Version: "v1", UpdatedAt: t1,
	}); err != nil {
		t.Fatalf("UpsertWord(%s): %v", headword, err)
	}
	words, err := st.WordsByPack(ctx, "cet4")
	if err != nil {
		t.Fatalf("WordsByPack: %v", err)
	}
	w, ok := words[headword]
	if !ok {
		t.Fatalf("word %s not found after UpsertWord", headword)
	}
	return w.ID
}

func TestPriorityRankingAndFields(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	alice := mustUser(t, st, "alice")
	bob := mustUser(t, st, "bob")

	abandonID := addDictionaryWord(t, st, "abandon", "放弃；抛弃", "/əˈbændən/", "v.")
	planID := addDictionaryWord(t, st, "plan", "计划", "/plæn/", "n.")

	// Wordbook entries: abandon has custom translation/phonetic, plan has empty
	// fields (dictionary fallback expected).
	if _, _, _, err := st.SyncWordbook(ctx, alice.ID, []model.WordbookInput{
		{ClientID: "w1", Word: "abandon", Translation: "放弃（单词本）", Phonetic: "/wb/", Source: "extension"},
		{ClientID: "w2", Word: "plan", Source: "extension"},
	}, t1); err != nil {
		t.Fatalf("SyncWordbook: %v", err)
	}
	wbItems, _, err := st.ListWordbook(ctx, alice.ID, "", nil, nil, 50)
	if err != nil {
		t.Fatalf("ListWordbook: %v", err)
	}
	wbIDByWord := map[string]int64{}
	for _, it := range wbItems {
		wbIDByWord[it.Word] = it.ID
	}

	grammar := []model.GrammarHit{{Code: "past_simple", Label: "一般过去时", Explanation: "e", Evidence: "abandoned"}}
	mk := func(clientID string, now string, sentences []store.PassageSentenceInput) {
		t.Helper()
		rec := passageRec("article", "", "", "", len(sentences), 1, 0)
		if _, _, _, err := st.CreatePassage(ctx, alice.ID, clientID, rec, sentences, nil, now); err != nil {
			t.Fatalf("CreatePassage(%s): %v", clientID, err)
		}
	}
	mk("c1", "2026-01-01T00:00:00Z", []store.PassageSentenceInput{
		{Position: 1, Text: "They abandoned the plan yesterday.", Translation: "他们昨天放弃了这个计划。", Grammar: grammar, Words: []string{"abandon", "plan", "yesterday"}},
		{Position: 2, Text: "We should never abandon hope.", Translation: "我们绝不应该放弃希望。", Words: []string{"abandon", "hope"}},
		{Position: 3, Text: "They abandoned the plan yesterday.", Translation: "他们昨天放弃了这个计划。", Words: []string{"abandon", "plan", "yesterday"}},
	})
	mk("c2", "2026-01-02T00:00:00Z", []store.PassageSentenceInput{
		{Position: 1, Text: "They abandoned the plan yesterday.", Translation: "他们昨天放弃了这个计划。", Grammar: grammar, Words: []string{"abandon", "plan", "yesterday"}},
		{Position: 2, Text: "The plan is good.", Translation: "这个计划很好。", Words: []string{"plan", "good"}},
	})
	mk("c3", "2026-01-03T00:00:00Z", []store.PassageSentenceInput{
		{Position: 1, Text: "Abandon ship!", Translation: "弃船！", Words: []string{"abandon", "ship"}},
	})

	now := "2026-12-22T00:00:00Z"
	words, sentences, err := st.Priority(ctx, alice.ID, 20, now)
	if err != nil {
		t.Fatalf("Priority: %v", err)
	}

	// Words: occurrences desc, lastSeenAt desc, word asc.
	wantWords := []struct {
		word          string
		occurrences   int
		sentenceCount int
		lastSeenAt    string
	}{
		{"abandon", 5, 5, "2026-01-03T00:00:00Z"},
		{"plan", 4, 4, "2026-01-02T00:00:00Z"},
		{"yesterday", 3, 3, "2026-01-02T00:00:00Z"},
		{"ship", 1, 1, "2026-01-03T00:00:00Z"},
		{"good", 1, 1, "2026-01-02T00:00:00Z"},
		{"hope", 1, 1, "2026-01-01T00:00:00Z"},
	}
	if len(words) != len(wantWords) {
		t.Fatalf("priority words = %d, want %d: %+v", len(words), len(wantWords), words)
	}
	for i, want := range wantWords {
		got := words[i]
		if got.Word != want.word || got.Occurrences != want.occurrences || got.SentenceCount != want.sentenceCount || got.LastSeenAt != want.lastSeenAt {
			t.Fatalf("word[%d] = %+v, want %+v", i, got, want)
		}
	}

	// abandon: dictionary id + wordbook id + wordbook display fields.
	abandon := words[0]
	if abandon.WordID == nil || *abandon.WordID != abandonID {
		t.Fatalf("abandon wordId = %v, want %d", abandon.WordID, abandonID)
	}
	if abandon.WordbookID == nil || *abandon.WordbookID != wbIDByWord["abandon"] {
		t.Fatalf("abandon wordbookId = %v, want %d", abandon.WordbookID, wbIDByWord["abandon"])
	}
	if abandon.Translation != "放弃（单词本）" || abandon.Phonetic != "/wb/" || abandon.PartOfSpeech != "v." {
		t.Fatalf("abandon display fields = %+v", abandon)
	}
	// plan: empty wordbook fields fall back to the dictionary.
	plan := words[1]
	if plan.WordID == nil || *plan.WordID != planID {
		t.Fatalf("plan wordId = %v, want %d", plan.WordID, planID)
	}
	if plan.WordbookID == nil || *plan.WordbookID != wbIDByWord["plan"] {
		t.Fatalf("plan wordbookId = %v", plan.WordbookID)
	}
	if plan.Translation != "计划" || plan.Phonetic != "/plæn/" || plan.PartOfSpeech != "n." {
		t.Fatalf("plan display fields = %+v", plan)
	}
	// yesterday: no dictionary word and no wordbook entry.
	yesterday := words[2]
	if yesterday.WordID != nil || yesterday.WordbookID != nil {
		t.Fatalf("yesterday ids = %v/%v, want nil/nil", yesterday.WordID, yesterday.WordbookID)
	}
	if yesterday.Translation != "" || yesterday.Phonetic != "" || yesterday.PartOfSpeech != "" {
		t.Fatalf("yesterday display fields = %+v", yesterday)
	}

	// Sentences: occurrences desc, lastSeenAt desc, text asc.
	if len(sentences) != 4 {
		t.Fatalf("priority sentences = %d, want 4: %+v", len(sentences), sentences)
	}
	if sentences[0].Text != "They abandoned the plan yesterday." || sentences[0].Occurrences != 3 ||
		sentences[0].LastSeenAt != "2026-01-02T00:00:00Z" || sentences[0].Translation != "他们昨天放弃了这个计划。" {
		t.Fatalf("sentence[0] = %+v", sentences[0])
	}
	if len(sentences[0].Grammar) != 1 || sentences[0].Grammar[0].Code != "past_simple" {
		t.Fatalf("sentence[0] grammar = %+v", sentences[0].Grammar)
	}
	wantSentenceOrder := []string{"Abandon ship!", "The plan is good.", "We should never abandon hope."}
	for i, want := range wantSentenceOrder {
		got := sentences[i+1]
		if got.Text != want || got.Occurrences != 1 {
			t.Fatalf("sentence[%d] = %+v, want %q with 1 occurrence", i+1, got, want)
		}
	}

	// limit caps both lists.
	limitedWords, limitedSentences, err := st.Priority(ctx, alice.ID, 2, now)
	if err != nil {
		t.Fatalf("Priority(limit=2): %v", err)
	}
	if len(limitedWords) != 2 || limitedWords[0].Word != "abandon" || limitedWords[1].Word != "plan" {
		t.Fatalf("limited words = %+v", limitedWords)
	}
	if len(limitedSentences) != 2 || limitedSentences[0].Occurrences != 3 || limitedSentences[1].Text != "Abandon ship!" {
		t.Fatalf("limited sentences = %+v", limitedSentences)
	}

	// Isolation: bob has no data, then his own single occurrence.
	emptyWords, emptySentences, err := st.Priority(ctx, bob.ID, 20, now)
	if err != nil {
		t.Fatalf("Priority(bob): %v", err)
	}
	if len(emptyWords) != 0 || len(emptySentences) != 0 {
		t.Fatalf("bob priority should be empty: %+v / %+v", emptyWords, emptySentences)
	}
	rec := passageRec("sentence", "", "", "", 1, 1, 0)
	if _, _, _, err := st.CreatePassage(ctx, bob.ID, "b1", rec, []store.PassageSentenceInput{
		{Position: 1, Text: "They abandoned the plan yesterday.", Translation: "他们昨天放弃了这个计划。", Words: []string{"abandon", "plan", "yesterday"}},
	}, nil, "2026-01-05T00:00:00Z"); err != nil {
		t.Fatalf("CreatePassage(bob): %v", err)
	}
	bobWords, bobSentences, err := st.Priority(ctx, bob.ID, 20, now)
	if err != nil {
		t.Fatalf("Priority(bob after sync): %v", err)
	}
	if len(bobWords) != 3 {
		t.Fatalf("bob words = %+v", bobWords)
	}
	for _, w := range bobWords {
		if w.Occurrences != 1 || w.SentenceCount != 1 || w.LastSeenAt != "2026-01-05T00:00:00Z" {
			t.Fatalf("bob word = %+v, want single occurrence", w)
		}
		if w.WordbookID != nil {
			t.Fatalf("bob wordbookId should be nil: %+v", w)
		}
	}
	if len(bobSentences) != 1 || bobSentences[0].Occurrences != 1 || bobSentences[0].LastSeenAt != "2026-01-05T00:00:00Z" {
		t.Fatalf("bob sentences = %+v", bobSentences)
	}
	// Alice's counts are unchanged by bob's data.
	aliceWords, _, err := st.Priority(ctx, alice.ID, 20, now)
	if err != nil {
		t.Fatalf("Priority(alice again): %v", err)
	}
	if len(aliceWords) != len(wantWords) || aliceWords[0].Occurrences != 5 {
		t.Fatalf("alice words changed after bob's data: %+v", aliceWords)
	}
}

func TestPriorityFiltersMasteredSnoozedAndDue(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	alice := mustUser(t, st, "alice")
	now := "2026-12-22T00:00:00Z"

	abandonID := addDictionaryWord(t, st, "abandon", "放弃", "/əˈbændən/", "v.")
	planID := addDictionaryWord(t, st, "plan", "计划", "/plæn/", "n.")
	hopeID := addDictionaryWord(t, st, "hope", "希望", "/həʊp/", "n.")
	goodID := addDictionaryWord(t, st, "good", "好的", "/ɡʊd/", "adj.")
	shipID := addDictionaryWord(t, st, "ship", "船", "/ʃɪp/", "n.")
	yesterdayID := addDictionaryWord(t, st, "yesterday", "昨天", "/ˈjestədeɪ/", "adv.")

	rec := passageRec("article", "", "", "", 3, 1, 0)
	if _, _, _, err := st.CreatePassage(ctx, alice.ID, "c1", rec, []store.PassageSentenceInput{
		{Position: 1, Text: "We abandon the plan.", Words: []string{"abandon", "plan"}},
		{Position: 2, Text: "We abandon hope.", Words: []string{"abandon", "hope"}},
		{Position: 3, Text: "We abandon ship.", Words: []string{"abandon", "ship"}},
	}, nil, "2026-01-01T00:00:00Z"); err != nil {
		t.Fatalf("CreatePassage(c1): %v", err)
	}
	rec2 := passageRec("article", "", "", "", 3, 1, 0)
	if _, _, _, err := st.CreatePassage(ctx, alice.ID, "c2", rec2, []store.PassageSentenceInput{
		{Position: 1, Text: "It is good.", Words: []string{"good"}},
		{Position: 2, Text: "See you yesterday.", Words: []string{"yesterday"}},
		{Position: 3, Text: "We plan ahead.", Words: []string{"plan"}},
	}, nil, "2026-01-02T00:00:00Z"); err != nil {
		t.Fatalf("CreatePassage(c2): %v", err)
	}

	// Wordbook entries: abandon mastered, plan snoozed into the future.
	if _, _, _, err := st.SyncWordbook(ctx, alice.ID, []model.WordbookInput{
		{ClientID: "w1", Word: "abandon", Translation: "放弃", Source: "extension"},
		{ClientID: "w2", Word: "plan", Translation: "计划", Source: "extension"},
	}, t1); err != nil {
		t.Fatalf("SyncWordbook: %v", err)
	}
	wbItems, _, err := st.ListWordbook(ctx, alice.ID, "", nil, nil, 50)
	if err != nil {
		t.Fatalf("ListWordbook: %v", err)
	}
	wbID := map[string]int64{}
	for _, it := range wbItems {
		wbID[it.Word] = it.ID
	}
	abandonStatus := "mastered"
	if _, err := st.UpdateWordbookStatus(ctx, alice.ID, wbID["abandon"], abandonStatus, t2); err != nil {
		t.Fatalf("UpdateWordbookStatus(abandon): %v", err)
	}
	planSnooze := "2027-01-01T00:00:00Z"
	if _, err := st.UpdateWordbook(ctx, alice.ID, wbID["plan"], store.WordbookUpdate{SnoozedUntilSet: true, SnoozedUntil: &planSnooze}, t2); err != nil {
		t.Fatalf("UpdateWordbook(plan): %v", err)
	}

	// Progress rows: hope mastered, good due in the future, ship overdue,
	// yesterday new with a future due date.
	future := "2026-12-23T00:00:00Z"
	past := "2026-12-21T00:00:00Z"
	if _, err := st.SyncProgress(ctx, alice.ID, []model.ProgressInput{
		{WordID: hopeID, State: "mastered", DueAt: future, Ease: 2.5},
		{WordID: goodID, State: "learning", DueAt: future, Ease: 2.5},
		{WordID: shipID, State: "learning", DueAt: past, Ease: 2.5},
		{WordID: yesterdayID, State: "new", DueAt: future, Ease: 2.5},
	}, t2); err != nil {
		t.Fatalf("SyncProgress: %v", err)
	}

	words, sentences, err := st.Priority(ctx, alice.ID, 20, now)
	if err != nil {
		t.Fatalf("Priority: %v", err)
	}
	gotWords := map[string]bool{}
	for _, w := range words {
		gotWords[w.Word] = true
	}
	for _, hidden := range []string{"abandon", "plan", "hope", "good"} {
		if gotWords[hidden] {
			t.Fatalf("word %q should be filtered out, got %+v", hidden, words)
		}
	}
	for _, visible := range []string{"ship", "yesterday"} {
		if !gotWords[visible] {
			t.Fatalf("word %q should be present, got %+v", visible, words)
		}
	}
	if len(words) != 2 || words[0].Word != "yesterday" || words[1].Word != "ship" {
		t.Fatalf("filtered word order = %+v, want [yesterday ship]", words)
	}
	if words[0].WordID == nil || *words[0].WordID != yesterdayID || words[1].WordID == nil || *words[1].WordID != shipID {
		t.Fatalf("filtered word ids = %+v", words)
	}
	// Sentences are never filtered.
	if len(sentences) != 6 {
		t.Fatalf("sentences = %d, want 6", len(sentences))
	}

	// Un-mastering abandon brings it back at the top (3 occurrences).
	learning := "learning"
	if _, err := st.UpdateWordbook(ctx, alice.ID, wbID["abandon"], store.WordbookUpdate{Status: &learning}, t3); err != nil {
		t.Fatalf("UpdateWordbook(abandon learning): %v", err)
	}
	words, _, err = st.Priority(ctx, alice.ID, 20, now)
	if err != nil {
		t.Fatalf("Priority after unmask: %v", err)
	}
	if len(words) != 3 || words[0].Word != "abandon" || words[0].Occurrences != 3 {
		t.Fatalf("words after unmasking abandon = %+v", words)
	}
	if words[0].Translation != "放弃" {
		t.Fatalf("abandon translation = %q", words[0].Translation)
	}
	if words[0].WordID == nil || *words[0].WordID != abandonID {
		t.Fatalf("abandon wordId = %v, want %d", words[0].WordID, abandonID)
	}

	// Moving plan's snooze into the past brings plan back (2 occurrences).
	pastSnooze := "2026-12-21T00:00:00Z"
	if _, err := st.UpdateWordbook(ctx, alice.ID, wbID["plan"], store.WordbookUpdate{SnoozedUntilSet: true, SnoozedUntil: &pastSnooze}, t3); err != nil {
		t.Fatalf("UpdateWordbook(plan past snooze): %v", err)
	}
	words, _, err = st.Priority(ctx, alice.ID, 20, now)
	if err != nil {
		t.Fatalf("Priority after plan snooze expiry: %v", err)
	}
	if len(words) != 4 || words[0].Word != "abandon" || words[1].Word != "plan" || words[2].Word != "yesterday" || words[3].Word != "ship" {
		t.Fatalf("words after plan snooze expiry = %+v", words)
	}
	if words[1].WordID == nil || *words[1].WordID != planID {
		t.Fatalf("plan wordId = %v, want %d", words[1].WordID, planID)
	}

	// A future progress snooze hides ship even though its due date is past.
	progressSnooze := "2027-01-01T00:00:00Z"
	if _, err := st.SyncProgress(ctx, alice.ID, []model.ProgressInput{
		{WordID: shipID, State: "learning", DueAt: past, Ease: 2.5, SnoozedUntil: &progressSnooze},
	}, t3); err != nil {
		t.Fatalf("SyncProgress(ship snooze): %v", err)
	}
	words, _, err = st.Priority(ctx, alice.ID, 20, now)
	if err != nil {
		t.Fatalf("Priority after ship progress snooze: %v", err)
	}
	for _, w := range words {
		if w.Word == "ship" {
			t.Fatalf("ship should be filtered by progress snooze: %+v", words)
		}
	}
	// A past progress snooze does not hide it.
	progressPast := "2026-12-21T00:00:00Z"
	if _, err := st.SyncProgress(ctx, alice.ID, []model.ProgressInput{
		{WordID: shipID, State: "learning", DueAt: past, Ease: 2.5, SnoozedUntil: &progressPast},
	}, t3); err != nil {
		t.Fatalf("SyncProgress(ship past snooze): %v", err)
	}
	words, _, err = st.Priority(ctx, alice.ID, 20, now)
	if err != nil {
		t.Fatalf("Priority after ship past snooze: %v", err)
	}
	foundShip := false
	for _, w := range words {
		if w.Word == "ship" {
			foundShip = true
		}
	}
	if !foundShip {
		t.Fatalf("ship should be visible after its snooze expired: %+v", words)
	}
}

func TestTextHashBackfillAndExamplesOccurrences(t *testing.T) {
	path := filepath.Join(t.TempDir(), "priority-hash.db")
	st, err := store.Open(path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	ctx := context.Background()
	user, err := st.CreateUser(ctx, "alice", "hash", "Alice")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	rec := passageRec("article", "", "", "", 5, 1, 0)
	_, sentenceIDs, _, err := st.CreatePassage(ctx, user.ID, "c1", rec, []store.PassageSentenceInput{
		{Position: 1, Text: "They abandoned the plan.", Translation: "他们放弃了这个计划。", Words: []string{"abandon", "plan"}},
		{Position: 2, Text: "  they   abandoned the plan  ", Translation: "他们放弃了这个计划。", Words: []string{"abandon", "plan"}},
		{Position: 3, Text: "They abandoned the plan!", Translation: "他们放弃了这个计划。", Words: []string{"abandon", "plan"}},
		{Position: 4, Text: "The plan is good.", Translation: "这个计划很好。", Words: []string{"plan", "good"}},
		{Position: 5, Text: "We plan ahead.", Translation: "我们提前计划。", Words: []string{"plan"}},
	}, nil, "2026-01-01T00:00:00Z")
	if err != nil {
		t.Fatalf("CreatePassage: %v", err)
	}
	if len(sentenceIDs) != 5 {
		t.Fatalf("sentence ids = %v", sentenceIDs)
	}

	readHashes := func(t *testing.T, db *store.Store) []string {
		t.Helper()
		rows, err := db.DB().QueryContext(ctx, `SELECT text_hash FROM sentences WHERE user_id = ? ORDER BY id ASC`, user.ID)
		if err != nil {
			t.Fatalf("select text_hash: %v", err)
		}
		defer rows.Close()
		var hashes []string
		for rows.Next() {
			var h string
			if err := rows.Scan(&h); err != nil {
				t.Fatalf("scan text_hash: %v", err)
			}
			hashes = append(hashes, h)
		}
		if err := rows.Err(); err != nil {
			t.Fatalf("iterate text_hash: %v", err)
		}
		return hashes
	}

	wantHash := model.TextHash("They abandoned the plan.")
	hashes := readHashes(t, st)
	if len(hashes) != 5 {
		t.Fatalf("hashes = %d, want 5", len(hashes))
	}
	for i, h := range hashes {
		if h == "" {
			t.Fatalf("hash[%d] is empty", i)
		}
	}
	if hashes[0] != wantHash || hashes[1] != wantHash || hashes[2] != wantHash {
		t.Fatalf("normalized variants should share a hash: %v, want %q", hashes[:3], wantHash)
	}
	if hashes[3] != model.TextHash("The plan is good.") || hashes[4] != model.TextHash("We plan ahead.") {
		t.Fatalf("unexpected hashes for distinct sentences: %q / %q", hashes[3], hashes[4])
	}
	if model.TextHash("They abandoned the plan.") != model.TextHash("  they abandoned the plan!  ") {
		t.Fatalf("TextHash normalization is not stable")
	}

	// Examples: most repeated first, then newest first, with occurrences.
	examples, err := st.ListExamples(ctx, user.ID, "plan", 10)
	if err != nil {
		t.Fatalf("ListExamples(plan): %v", err)
	}
	if len(examples) != 5 {
		t.Fatalf("plan examples = %d, want 5", len(examples))
	}
	wantTexts := []string{
		"They abandoned the plan!",
		"  they   abandoned the plan  ",
		"They abandoned the plan.",
		"We plan ahead.",
		"The plan is good.",
	}
	wantOccurrences := []int{3, 3, 3, 1, 1}
	for i := range wantTexts {
		if examples[i].Text != wantTexts[i] || examples[i].Occurrences != wantOccurrences[i] {
			t.Fatalf("example[%d] = %q (occurrences %d), want %q (%d)", i, examples[i].Text, examples[i].Occurrences, wantTexts[i], wantOccurrences[i])
		}
	}
	// A limit keeps the most repeated entries.
	limited, err := st.ListExamples(ctx, user.ID, "plan", 2)
	if err != nil || len(limited) != 2 || limited[0].Text != "They abandoned the plan!" || limited[1].Text != "  they   abandoned the plan  " {
		t.Fatalf("limited examples = %+v, %v", limited, err)
	}
	abandonExamples, err := st.ListExamples(ctx, user.ID, "abandon", 10)
	if err != nil || len(abandonExamples) != 3 {
		t.Fatalf("abandon examples = %+v, %v", abandonExamples, err)
	}
	for _, ex := range abandonExamples {
		if ex.Occurrences != 3 {
			t.Fatalf("abandon example occurrences = %d, want 3", ex.Occurrences)
		}
	}

	// Wordbook frequency and snoozedUntil.
	if _, _, _, err := st.SyncWordbook(ctx, user.ID, []model.WordbookInput{
		{ClientID: "w1", Word: "plan", Translation: "计划", Source: "extension"},
		{ClientID: "w2", Word: "abandon", Translation: "放弃", Source: "extension"},
		{ClientID: "w3", Word: "unknown", Translation: "未知", Source: "extension"},
	}, t1); err != nil {
		t.Fatalf("SyncWordbook: %v", err)
	}
	items, _, err := st.ListWordbook(ctx, user.ID, "", nil, nil, 50)
	if err != nil {
		t.Fatalf("ListWordbook: %v", err)
	}
	freq := map[string]int{}
	idByWord := map[string]int64{}
	for _, it := range items {
		freq[it.Word] = it.Frequency
		idByWord[it.Word] = it.ID
		if it.SnoozedUntil != nil {
			t.Fatalf("snoozedUntil should be nil initially: %+v", it)
		}
	}
	if freq["plan"] != 5 || freq["abandon"] != 3 || freq["unknown"] != 0 {
		t.Fatalf("frequencies = %+v, want plan 5, abandon 3, unknown 0", freq)
	}

	snooze := "2027-01-01T00:00:00Z"
	snoozed, err := st.UpdateWordbook(ctx, user.ID, idByWord["plan"], store.WordbookUpdate{SnoozedUntilSet: true, SnoozedUntil: &snooze}, t2)
	if err != nil {
		t.Fatalf("UpdateWordbook(snooze): %v", err)
	}
	if snoozed.SnoozedUntil == nil || *snoozed.SnoozedUntil != snooze || snoozed.Status != "new" || snoozed.Frequency != 5 {
		t.Fatalf("snoozed item = %+v", snoozed)
	}
	// A status-only update keeps the snooze.
	statusOnly, err := st.UpdateWordbookStatus(ctx, user.ID, idByWord["plan"], "learning", t2)
	if err != nil {
		t.Fatalf("UpdateWordbookStatus: %v", err)
	}
	if statusOnly.Status != "learning" || statusOnly.SnoozedUntil == nil || *statusOnly.SnoozedUntil != snooze {
		t.Fatalf("status-only update lost snoozedUntil: %+v", statusOnly)
	}
	// An explicit null clears it.
	cleared, err := st.UpdateWordbook(ctx, user.ID, idByWord["plan"], store.WordbookUpdate{SnoozedUntilSet: true}, t3)
	if err != nil {
		t.Fatalf("UpdateWordbook(clear snooze): %v", err)
	}
	if cleared.SnoozedUntil != nil || cleared.Status != "learning" {
		t.Fatalf("cleared item = %+v", cleared)
	}
	// UpdateWordbook for another user's item returns ErrNotFound.
	if _, err := st.UpdateWordbook(ctx, user.ID+1, idByWord["plan"], store.WordbookUpdate{SnoozedUntilSet: true, SnoozedUntil: &snooze}, t3); err == nil {
		t.Fatalf("UpdateWordbook for another user should fail")
	}

	// Old rows without text_hash are backfilled at startup.
	if _, err := st.DB().ExecContext(ctx, `UPDATE sentences SET text_hash = ''`); err != nil {
		t.Fatalf("clear text_hash: %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}
	reopened, err := store.Open(path)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	t.Cleanup(func() {
		if err := reopened.Close(); err != nil {
			t.Errorf("close reopened store: %v", err)
		}
	})
	backfilled := readHashes(t, reopened)
	if len(backfilled) != 5 {
		t.Fatalf("backfilled hashes = %d, want 5", len(backfilled))
	}
	for i, h := range backfilled {
		if h != hashes[i] {
			t.Fatalf("backfilled hash[%d] = %q, want %q", i, h, hashes[i])
		}
	}
	// Reopening again is idempotent.
	if err := reopened.Close(); err != nil {
		t.Fatalf("close reopened store: %v", err)
	}
	again, err := store.Open(path)
	if err != nil {
		t.Fatalf("reopen store again: %v", err)
	}
	defer func() { _ = again.Close() }()
	if got := readHashes(t, again); len(got) != 5 || got[0] != wantHash {
		t.Fatalf("hashes changed after a second reopen: %v", got)
	}
}
