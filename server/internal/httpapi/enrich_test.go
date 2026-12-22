package httpapi_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kesry-mobile/snow-english/server/internal/dict"
	"github.com/kesry-mobile/snow-english/server/internal/enrich"
	"github.com/kesry-mobile/snow-english/server/internal/httpapi"
	"github.com/kesry-mobile/snow-english/server/internal/model"
	"github.com/kesry-mobile/snow-english/server/internal/store"
)

type enricherCall struct {
	userID int64
	words  []string
}

// recordingEnricher records the EnqueueEmpty calls made by the HTTP handlers.
type recordingEnricher struct {
	mu    sync.Mutex
	calls []enricherCall
}

func (r *recordingEnricher) EnqueueEmpty(ctx context.Context, userID int64, words []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, enricherCall{userID: userID, words: append([]string(nil), words...)})
}

func (r *recordingEnricher) snapshot() []enricherCall {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]enricherCall, len(r.calls))
	copy(out, r.calls)
	return out
}

// testLookup is a mock dict.LookupFunc.
type testLookup struct {
	mu sync.Mutex
	fn func(ctx context.Context, word string) (dict.Result, error)
}

func (l *testLookup) lookup(ctx context.Context, word string) (dict.Result, error) {
	l.mu.Lock()
	fn := l.fn
	l.mu.Unlock()
	return fn(ctx, word)
}

func waitForCondition(t *testing.T, timeout time.Duration, cond func() bool, what string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func wordbookItems(t *testing.T, st *store.Store, userID int64) map[string]model.WordbookItem {
	t.Helper()
	items, _, err := st.ListWordbook(context.Background(), userID, "", nil, nil, 100)
	if err != nil {
		t.Fatalf("ListWordbook: %v", err)
	}
	out := make(map[string]model.WordbookItem, len(items))
	for _, it := range items {
		out[it.Word] = it
	}
	return out
}

func TestPassageSyncEnqueuesWordsNeedingTranslation(t *testing.T) {
	rec := &recordingEnricher{}
	env := newTestEnvWithOptions(t, nil, func(o *httpapi.Options) {
		o.Enrich = rec
	})
	alice := env.register("alice", "Alice")

	// None of zephyr/wind/blow is in the seeded dictionary, so the
	// auto-collected wordbook entries have an empty translation.
	resp, synced := env.syncPassages(alice.Token, map[string]any{
		"clientId": "p1", "kind": "sentence", "text": "The zephyr winds blow.", "translation": "和风吹拂。",
	})
	assertStatus(t, resp, http.StatusOK)
	if len(synced.Items) != 1 || synced.Items[0].CollectedWords != 3 {
		t.Fatalf("sync result = %+v", synced)
	}
	calls := rec.snapshot()
	if len(calls) != 1 {
		t.Fatalf("enricher calls = %d, want 1", len(calls))
	}
	if calls[0].userID != alice.User.ID {
		t.Fatalf("enricher userID = %d, want %d", calls[0].userID, alice.User.ID)
	}
	wantWords := []string{"zephyr", "wind", "blow"}
	if strings.Join(calls[0].words, ",") != strings.Join(wantWords, ",") {
		t.Fatalf("enqueued words = %v, want %v", calls[0].words, wantWords)
	}
	items := wordbookItems(t, env.store, alice.User.ID)
	for _, w := range wantWords {
		it, ok := items[w]
		if !ok {
			t.Fatalf("wordbook entry %q was not auto-collected", w)
		}
		if it.Translation != "" {
			t.Fatalf("wordbook entry %q already has translation %q", w, it.Translation)
		}
	}

	// A duplicate sync does not enqueue again.
	resp, _ = env.syncPassages(alice.Token, map[string]any{
		"clientId": "p1", "kind": "sentence", "text": "The zephyr winds blow.", "translation": "和风吹拂。",
	})
	assertStatus(t, resp, http.StatusOK)
	if got := len(rec.snapshot()); got != 1 {
		t.Fatalf("duplicate sync enqueued words: calls = %d, want 1", got)
	}
	// collectWords=false skips auto-collection and therefore the enqueue.
	resp, synced = env.syncPassages(alice.Token, map[string]any{
		"collectWords": false, "clientId": "p2", "kind": "sentence", "text": "The zephyr winds blow again.", "translation": "和风再次吹拂。",
	})
	assertStatus(t, resp, http.StatusOK)
	if len(synced.Items) != 1 || synced.Items[0].Status != "created" {
		t.Fatalf("second sync result = %+v", synced)
	}
	if got := len(rec.snapshot()); got != 1 {
		t.Fatalf("collectWords=false enqueued words: calls = %d, want 1", got)
	}
}

func TestPassageSyncEnrichesWordbookInBackground(t *testing.T) {
	mock := &testLookup{fn: func(ctx context.Context, word string) (dict.Result, error) {
		if word == "zephyr" {
			return dict.Result{Translation: "n. 和风", PhoneticUk: "ˈzefə", Source: dict.SourceYoudao}, nil
		}
		return dict.Result{}, dict.ErrNoResult
	}}
	var worker *enrich.Worker
	env := newTestEnvWithOptions(t, nil, func(o *httpapi.Options) {
		worker = enrich.New(enrich.Options{Store: o.Store, Lookup: mock.lookup})
		worker.Start()
		o.Enrich = worker
	})
	t.Cleanup(worker.Close)

	alice := env.register("alice", "Alice")
	resp, synced := env.syncPassages(alice.Token, map[string]any{
		"clientId": "p1", "kind": "sentence", "text": "The zephyr winds blow.", "translation": "和风吹拂。",
	})
	assertStatus(t, resp, http.StatusOK)
	if len(synced.Items) != 1 || synced.Items[0].CollectedWords != 3 {
		t.Fatalf("sync result = %+v", synced)
	}

	waitForCondition(t, 3*time.Second, func() bool {
		items := wordbookItems(t, env.store, alice.User.ID)
		z, ok := items["zephyr"]
		return ok && z.Translation == "n. 和风" && z.Phonetic == "/ˈzefə/"
	}, "wordbook entry zephyr to be enriched")

	ctx := context.Background()
	cached, err := env.store.GetTranslation(ctx, "zephyr")
	if err != nil {
		t.Fatalf("GetTranslation(zephyr): %v", err)
	}
	if cached.Translation != "n. 和风" || cached.PhoneticUk != "ˈzefə" || cached.Source != dict.SourceYoudao {
		t.Fatalf("cached translation = %+v", cached)
	}
	// The sync response is not blocked by lookups, and words without a
	// dictionary result stay empty without a cache entry.
	items := wordbookItems(t, env.store, alice.User.ID)
	for _, w := range []string{"wind", "blow"} {
		if items[w].Translation != "" || items[w].Phonetic != "" {
			t.Fatalf("wordbook entry %q should stay empty: %+v", w, items[w])
		}
		if _, err := env.store.GetTranslation(ctx, w); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("%q should not be cached: %v", w, err)
		}
	}
}

func TestPassageSyncWithoutEnricher(t *testing.T) {
	// The default test environment has no Enricher (SNOW_ENRICH=false): the
	// sync still succeeds and leaves empty translations untouched.
	env := newTestEnv(t, nil)
	alice := env.register("alice", "Alice")
	resp, synced := env.syncPassages(alice.Token, map[string]any{
		"clientId": "p1", "kind": "sentence", "text": "The zephyr winds blow.", "translation": "和风吹拂。",
	})
	assertStatus(t, resp, http.StatusOK)
	if len(synced.Items) != 1 || synced.Items[0].CollectedWords != 3 {
		t.Fatalf("sync result = %+v", synced)
	}
	items := wordbookItems(t, env.store, alice.User.ID)
	if z := items["zephyr"]; z.Translation != "" || z.Phonetic != "" {
		t.Fatalf("zephyr should stay empty without an enricher: %+v", z)
	}
}
