package enrich_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kesry-mobile/snow-english/server/internal/dict"
	"github.com/kesry-mobile/snow-english/server/internal/enrich"
	"github.com/kesry-mobile/snow-english/server/internal/model"
	"github.com/kesry-mobile/snow-english/server/internal/store"
)

const t1 = "2026-01-01T00:00:00Z"

func newEnrichStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "enrich-test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() {
		if err := st.Close(); err != nil {
			t.Errorf("close store: %v", err)
		}
	})
	return st
}

func createUser(t *testing.T, st *store.Store, username string) model.User {
	t.Helper()
	u, err := st.CreateUser(context.Background(), username, "hash", username)
	if err != nil {
		t.Fatalf("CreateUser(%s): %v", username, err)
	}
	return u
}

func addWordbook(t *testing.T, st *store.Store, userID int64, items ...model.WordbookInput) {
	t.Helper()
	if _, _, _, err := st.SyncWordbook(context.Background(), userID, items, t1); err != nil {
		t.Fatalf("SyncWordbook: %v", err)
	}
}

// mockLookup records lookups and delegates to fn.
type mockLookup struct {
	mu    sync.Mutex
	calls map[string]int
	fn    func(ctx context.Context, word string) (dict.Result, error)
}

func (m *mockLookup) lookup(ctx context.Context, word string) (dict.Result, error) {
	m.mu.Lock()
	if m.calls == nil {
		m.calls = map[string]int{}
	}
	m.calls[word]++
	fn := m.fn
	m.mu.Unlock()
	if fn == nil {
		return dict.Result{}, dict.ErrNoResult
	}
	return fn(ctx, word)
}

func (m *mockLookup) count(word string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.calls[word]
}

func waitFor(t *testing.T, timeout time.Duration, cond func() bool, what string) {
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

func wordbookByWord(t *testing.T, st *store.Store, userID int64) map[string]model.WordbookItem {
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

func TestWorkerBackfillFillsEmptyTranslations(t *testing.T) {
	st := newEnrichStore(t)
	ctx := context.Background()
	alice := createUser(t, st, "alice")
	addWordbook(t, st, alice.ID,
		model.WordbookInput{ClientID: "c1", Word: "Zephyr", Source: "extension"},
		model.WordbookInput{ClientID: "c2", Word: "deployment", Source: "extension"},
		model.WordbookInput{ClientID: "c3", Word: "already", Translation: "已有释义", Phonetic: "/x/", Source: "extension"},
	)

	mock := &mockLookup{fn: func(ctx context.Context, word string) (dict.Result, error) {
		switch word {
		case "zephyr":
			return dict.Result{Translation: "n. 和风", PhoneticUk: "ˈzefə", PhoneticUs: "ˈzefər", Source: dict.SourceYoudao}, nil
		case "deployment":
			return dict.Result{Translation: "n. 部署", PhoneticUs: "dɪˈplɔɪmənt", Source: dict.SourceMyMemory}, nil
		}
		return dict.Result{}, dict.ErrNoResult
	}}
	worker := enrich.New(enrich.Options{Store: st, Lookup: mock.lookup, Workers: 2})
	worker.Start()
	defer worker.Close()

	if err := worker.Backfill(ctx); err != nil {
		t.Fatalf("Backfill: %v", err)
	}
	waitFor(t, 3*time.Second, func() bool {
		items := wordbookByWord(t, st, alice.ID)
		return items["Zephyr"].Translation != "" && items["deployment"].Translation != ""
	}, "wordbook translations to be filled")

	items := wordbookByWord(t, st, alice.ID)
	z := items["Zephyr"]
	if z.Translation != "n. 和风" || z.Phonetic != "/ˈzefə/" {
		t.Fatalf("zephyr item = %+v", z)
	}
	if z.UpdatedAt == t1 {
		t.Fatalf("zephyr updatedAt was not bumped: %q", z.UpdatedAt)
	}
	// The US phone is used when the UK phone is missing; slashes are added.
	d := items["deployment"]
	if d.Translation != "n. 部署" || d.Phonetic != "/dɪˈplɔɪmənt/" {
		t.Fatalf("deployment item = %+v", d)
	}
	// A word with an existing translation is untouched and never looked up.
	a := items["already"]
	if a.Translation != "已有释义" || a.Phonetic != "/x/" || a.UpdatedAt != t1 {
		t.Fatalf("already-complete item changed: %+v", a)
	}
	if got := mock.count("already"); got != 0 {
		t.Fatalf("already translated word was looked up %d times", got)
	}

	// Results are cached in word_translations.
	cached, err := st.GetTranslation(ctx, "zephyr")
	if err != nil {
		t.Fatalf("GetTranslation(zephyr): %v", err)
	}
	if cached.Translation != "n. 和风" || cached.PhoneticUk != "ˈzefə" || cached.PhoneticUs != "ˈzefər" || cached.Source != dict.SourceYoudao {
		t.Fatalf("cached zephyr = %+v", cached)
	}
	cached, err = st.GetTranslation(ctx, "deployment")
	if err != nil {
		t.Fatalf("GetTranslation(deployment): %v", err)
	}
	if cached.Translation != "n. 部署" || cached.PhoneticUk != "" || cached.PhoneticUs != "dɪˈplɔɪmənt" || cached.Source != dict.SourceMyMemory {
		t.Fatalf("cached deployment = %+v", cached)
	}
	if got := mock.count("zephyr"); got != 1 {
		t.Fatalf("zephyr lookups = %d, want 1", got)
	}
	if got := mock.count("deployment"); got != 1 {
		t.Fatalf("deployment lookups = %d, want 1", got)
	}
}

func TestWorkerAppliesCachedTranslationWithoutLookup(t *testing.T) {
	st := newEnrichStore(t)
	ctx := context.Background()
	alice := createUser(t, st, "alice")
	addWordbook(t, st, alice.ID, model.WordbookInput{ClientID: "c1", Word: "zephyr", Source: "extension"})
	if err := st.UpsertTranslation(ctx, store.Translation{
		Word: "zephyr", Translation: "n. 和风", PhoneticUk: "ˈzefə", Source: dict.SourceYoudao, UpdatedAt: t1,
	}); err != nil {
		t.Fatalf("UpsertTranslation: %v", err)
	}

	mock := &mockLookup{fn: func(ctx context.Context, word string) (dict.Result, error) {
		t.Errorf("lookup must not be called for a cached word %q", word)
		return dict.Result{}, dict.ErrNoResult
	}}
	worker := enrich.New(enrich.Options{Store: st, Lookup: mock.lookup})
	worker.Start()
	defer worker.Close()

	if err := worker.Backfill(ctx); err != nil {
		t.Fatalf("Backfill: %v", err)
	}
	waitFor(t, 3*time.Second, func() bool {
		return wordbookByWord(t, st, alice.ID)["zephyr"].Translation == "n. 和风"
	}, "cached translation to fill the wordbook")
	item := wordbookByWord(t, st, alice.ID)["zephyr"]
	if item.Phonetic != "/ˈzefə/" {
		t.Fatalf("phonetic = %q, want /ˈzefə/", item.Phonetic)
	}
	if got := mock.count("zephyr"); got != 0 {
		t.Fatalf("cached word was looked up %d times", got)
	}
}

func TestWorkerRetriesAfterLookupFailure(t *testing.T) {
	st := newEnrichStore(t)
	ctx := context.Background()
	alice := createUser(t, st, "alice")
	addWordbook(t, st, alice.ID, model.WordbookInput{ClientID: "c1", Word: "zephyr", Source: "extension"})

	var attempts int32
	mock := &mockLookup{fn: func(ctx context.Context, word string) (dict.Result, error) {
		if atomic.AddInt32(&attempts, 1) == 1 {
			return dict.Result{}, errors.New("network down")
		}
		return dict.Result{Translation: "n. 和风", Source: dict.SourceYoudao}, nil
	}}
	worker := enrich.New(enrich.Options{Store: st, Lookup: mock.lookup, Workers: 1})
	worker.Start()
	defer worker.Close()

	if err := worker.Backfill(ctx); err != nil {
		t.Fatalf("Backfill: %v", err)
	}
	waitFor(t, 2*time.Second, func() bool { return atomic.LoadInt32(&attempts) >= 1 }, "first lookup attempt")
	if _, err := st.GetTranslation(ctx, "zephyr"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("failed lookup must not write the cache: %v", err)
	}
	// Re-enqueueing (a later startup or a later sync would do the same) retries
	// the word until it succeeds.
	waitFor(t, 3*time.Second, func() bool {
		worker.Enqueue("zephyr")
		return wordbookByWord(t, st, alice.ID)["zephyr"].Translation == "n. 和风"
	}, "wordbook translation after retry")
	if got := atomic.LoadInt32(&attempts); got != 2 {
		t.Fatalf("lookup attempts = %d, want 2", got)
	}
	if cached, err := st.GetTranslation(ctx, "zephyr"); err != nil || cached.Translation != "n. 和风" {
		t.Fatalf("cache after retry = %+v, %v", cached, err)
	}
}

func TestWorkerEmptyLookupResultIsNotCached(t *testing.T) {
	st := newEnrichStore(t)
	ctx := context.Background()
	alice := createUser(t, st, "alice")
	addWordbook(t, st, alice.ID, model.WordbookInput{ClientID: "c1", Word: "zephyr", Source: "extension"})

	mock := &mockLookup{fn: func(ctx context.Context, word string) (dict.Result, error) {
		return dict.Result{Translation: "   "}, nil
	}}
	worker := enrich.New(enrich.Options{Store: st, Lookup: mock.lookup, Workers: 1})
	worker.Start()
	defer worker.Close()

	worker.Enqueue("zephyr")
	waitFor(t, 2*time.Second, func() bool { return mock.count("zephyr") == 1 }, "lookup to run")
	time.Sleep(50 * time.Millisecond)
	if _, err := st.GetTranslation(ctx, "zephyr"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("empty translation was cached: %v", err)
	}
	if item := wordbookByWord(t, st, alice.ID)["zephyr"]; item.Translation != "" || item.Phonetic != "" {
		t.Fatalf("empty lookup result changed the wordbook: %+v", item)
	}
}

func TestWorkerEnqueueEmptyUsesWordbookRows(t *testing.T) {
	st := newEnrichStore(t)
	ctx := context.Background()
	alice := createUser(t, st, "alice")
	bob := createUser(t, st, "bob")
	addWordbook(t, st, alice.ID,
		model.WordbookInput{ClientID: "c1", Word: "zephyr", Source: "extension"},
		model.WordbookInput{ClientID: "c2", Word: "already", Translation: "已有", Source: "extension"},
	)
	addWordbook(t, st, bob.ID,
		model.WordbookInput{ClientID: "c3", Word: "zephyr", Source: "extension"},
		model.WordbookInput{ClientID: "c4", Word: "quasar", Source: "extension"},
	)

	mock := &mockLookup{fn: func(ctx context.Context, word string) (dict.Result, error) {
		switch word {
		case "zephyr":
			return dict.Result{Translation: "n. 和风", Source: dict.SourceYoudao}, nil
		case "quasar":
			return dict.Result{Translation: "n. 类星体", Source: dict.SourceYoudao}, nil
		}
		return dict.Result{}, dict.ErrNoResult
	}}
	worker := enrich.New(enrich.Options{Store: st, Lookup: mock.lookup})
	worker.Start()
	defer worker.Close()

	worker.EnqueueEmpty(ctx, alice.ID, []string{"zephyr", "already", "unknown"})
	waitFor(t, 3*time.Second, func() bool {
		return wordbookByWord(t, st, alice.ID)["zephyr"].Translation == "n. 和风"
	}, "alice's zephyr to be filled")
	// The fill is global per word: bob's empty row for the same word is filled
	// as well, while words that were not enqueued stay empty.
	waitFor(t, 3*time.Second, func() bool {
		return wordbookByWord(t, st, bob.ID)["zephyr"].Translation == "n. 和风"
	}, "bob's zephyr to be filled")
	time.Sleep(50 * time.Millisecond)
	if item := wordbookByWord(t, st, bob.ID)["quasar"]; item.Translation != "" || item.Phonetic != "" {
		t.Fatalf("quasar was not enqueued but got filled: %+v", item)
	}
	if _, err := st.GetTranslation(ctx, "quasar"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("quasar was not enqueued but got cached: %v", err)
	}
	if got := mock.count("already"); got != 0 {
		t.Fatalf("already-translated word was looked up %d times", got)
	}
	if got := mock.count("unknown"); got != 0 {
		t.Fatalf("word not in the wordbook was looked up %d times", got)
	}
}

func TestWorkerDeduplicatesQueuedWords(t *testing.T) {
	st := newEnrichStore(t)
	alice := createUser(t, st, "alice")
	addWordbook(t, st, alice.ID, model.WordbookInput{ClientID: "c1", Word: "zephyr", Source: "extension"})

	started := make(chan struct{}, 4)
	release := make(chan struct{})
	mock := &mockLookup{fn: func(ctx context.Context, word string) (dict.Result, error) {
		select {
		case started <- struct{}{}:
		default:
		}
		select {
		case <-release:
		case <-ctx.Done():
			return dict.Result{}, ctx.Err()
		}
		return dict.Result{Translation: "n. 和风", Source: dict.SourceYoudao}, nil
	}}
	worker := enrich.New(enrich.Options{Store: st, Lookup: mock.lookup, Workers: 2, QueueSize: 10})
	worker.Start()
	defer worker.Close()

	worker.Enqueue("zephyr", "ZEPHYR", " zephyr ", "zephyr")
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatalf("lookup did not start")
	}
	// Still queued/in flight: duplicates are dropped.
	worker.Enqueue("zephyr")
	close(release)
	waitFor(t, 3*time.Second, func() bool {
		return wordbookByWord(t, st, alice.ID)["zephyr"].Translation == "n. 和风"
	}, "zephyr to be filled")
	if got := mock.count("zephyr"); got != 1 {
		t.Fatalf("zephyr lookups = %d, want 1", got)
	}
}

func TestWorkerCloseCancelsInFlightLookups(t *testing.T) {
	st := newEnrichStore(t)
	started := make(chan struct{}, 1)
	mock := &mockLookup{fn: func(ctx context.Context, word string) (dict.Result, error) {
		select {
		case started <- struct{}{}:
		default:
		}
		<-ctx.Done()
		return dict.Result{}, ctx.Err()
	}}
	worker := enrich.New(enrich.Options{Store: st, Lookup: mock.lookup, Workers: 1})
	worker.Start()
	worker.Enqueue("zephyr")
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatalf("lookup did not start")
	}
	done := make(chan struct{})
	go func() {
		worker.Close()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatalf("Close did not return promptly")
	}
	// Enqueue after Close is a no-op and must not panic.
	worker.Enqueue("zephyr")
	// Close is idempotent.
	worker.Close()
}

// TestWorkerHourlyLookupBudget proves that the worker stops performing
// dictionary lookups once the hourly budget is spent, keeps serving cached
// translations, warns once per window and resumes in the next window.
func TestWorkerHourlyLookupBudget(t *testing.T) {
	st := newEnrichStore(t)
	ctx := context.Background()
	alice := createUser(t, st, "alice")
	addWordbook(t, st, alice.ID,
		model.WordbookInput{ClientID: "c1", Word: "one", Source: "extension"},
		model.WordbookInput{ClientID: "c2", Word: "two", Source: "extension"},
		model.WordbookInput{ClientID: "c3", Word: "three", Source: "extension"},
		model.WordbookInput{ClientID: "c4", Word: "cached", Source: "extension"},
	)
	// "cached" has a cached translation and therefore never needs a lookup.
	if err := st.UpsertTranslation(ctx, store.Translation{
		Word: "cached", Translation: "adj. 已缓存", Source: dict.SourceYoudao, UpdatedAt: t1,
	}); err != nil {
		t.Fatalf("UpsertTranslation: %v", err)
	}

	var logs bytes.Buffer
	var clockMu sync.Mutex
	current := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	advance := func(d time.Duration) {
		clockMu.Lock()
		current = current.Add(d)
		clockMu.Unlock()
	}
	mock := &mockLookup{fn: func(ctx context.Context, word string) (dict.Result, error) {
		return dict.Result{Translation: "n. " + word, Source: dict.SourceYoudao}, nil
	}}
	worker := enrich.New(enrich.Options{
		Store: st, Lookup: mock.lookup, Workers: 1, LookupBudget: 2,
		Logger: slog.New(slog.NewTextHandler(&logs, nil)),
		Now: func() time.Time {
			clockMu.Lock()
			defer clockMu.Unlock()
			return current
		},
	})
	worker.Start()
	defer worker.Close()

	worker.Enqueue("one", "two", "three", "cached")
	waitFor(t, 3*time.Second, func() bool {
		items := wordbookByWord(t, st, alice.ID)
		return items["one"].Translation != "" && items["two"].Translation != "" && items["cached"].Translation != ""
	}, "the budgeted and cached words to be filled")
	time.Sleep(50 * time.Millisecond)

	// The two lookups spent the budget; the third word was left alone while
	// the cached one was still filled without a lookup.
	items := wordbookByWord(t, st, alice.ID)
	if items["one"].Translation != "n. one" || items["two"].Translation != "n. two" {
		t.Fatalf("budgeted words = %+v / %+v", items["one"], items["two"])
	}
	if items["cached"].Translation != "adj. 已缓存" {
		t.Fatalf("cached word was not filled: %+v", items["cached"])
	}
	if items["three"].Translation != "" {
		t.Fatalf("word was enriched although the budget was exhausted: %+v", items["three"])
	}
	if got := mock.count("three") + mock.count("cached"); got != 0 {
		t.Fatalf("unexpected lookups: three=%d cached=%d", mock.count("three"), mock.count("cached"))
	}
	if got := mock.count("one") + mock.count("two"); got != 2 {
		t.Fatalf("lookups = %d, want exactly the budget of 2", got)
	}
	if n := strings.Count(logs.String(), "budget exhausted"); n != 1 {
		t.Fatalf("budget warnings = %d, want exactly one for the window; logs:\n%s", n, logs.String())
	}

	// Re-enqueueing inside the same window does not trigger a lookup or a
	// second warning.
	worker.Enqueue("three")
	time.Sleep(50 * time.Millisecond)
	if got := mock.count("three"); got != 0 {
		t.Fatalf("lookup ran although the budget was still exhausted: %d", got)
	}
	if n := strings.Count(logs.String(), "budget exhausted"); n != 1 {
		t.Fatalf("budget warnings = %d after re-enqueue, want still 1", n)
	}

	// The next window starts a fresh budget, so the word is enriched now.
	advance(61 * time.Minute)
	worker.Enqueue("three")
	waitFor(t, 3*time.Second, func() bool {
		return wordbookByWord(t, st, alice.ID)["three"].Translation != ""
	}, "the word to be filled in the next budget window")
	if got := mock.count("three"); got != 1 {
		t.Fatalf("three lookups = %d, want 1 in the new window", got)
	}
	if item := wordbookByWord(t, st, alice.ID)["three"]; item.Translation != "n. three" {
		t.Fatalf("three = %+v", item)
	}
}

func TestWorkerLookupBudgetUnlimited(t *testing.T) {
	st := newEnrichStore(t)
	alice := createUser(t, st, "alice")
	words := []string{"alpha", "bravo", "charlie", "delta", "echo", "foxtrot"}
	inputs := make([]model.WordbookInput, 0, len(words))
	for i, w := range words {
		inputs = append(inputs, model.WordbookInput{ClientID: "c" + strconv.Itoa(i+1), Word: w, Source: "extension"})
	}
	addWordbook(t, st, alice.ID, inputs...)

	var total int32
	mock := &mockLookup{fn: func(ctx context.Context, word string) (dict.Result, error) {
		atomic.AddInt32(&total, 1)
		return dict.Result{Translation: "n. " + word, Source: dict.SourceYoudao}, nil
	}}
	// LookupBudget 0 (the zero value) means unlimited.
	worker := enrich.New(enrich.Options{Store: st, Lookup: mock.lookup, Workers: 2})
	worker.Start()
	defer worker.Close()

	worker.Enqueue(words...)
	waitFor(t, 3*time.Second, func() bool {
		return atomic.LoadInt32(&total) == int32(len(words))
	}, "all words to be looked up")
}
