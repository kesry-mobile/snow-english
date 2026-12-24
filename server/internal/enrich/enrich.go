// Package enrich fills missing wordbook translations from an online dictionary
// in the background, caching results in word_translations.
package enrich

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/kesry-mobile/snow-english/server/internal/dict"
	"github.com/kesry-mobile/snow-english/server/internal/model"
	"github.com/kesry-mobile/snow-english/server/internal/store"
)

const (
	// DefaultWorkers is the number of concurrent dictionary lookups.
	DefaultWorkers = 2
	// DefaultQueueSize is the capacity of the pending queue.
	DefaultQueueSize = 1024
	// lookupTimeout bounds one dictionary lookup.
	lookupTimeout = 15 * time.Second
	// budgetWindow is the length of the hourly lookup budget window.
	budgetWindow = time.Hour
)

// Options configures a Worker.
type Options struct {
	// Store is the persistence layer (required).
	Store *store.Store
	// Lookup resolves a word's translation; nil uses dict.NewClient().Lookup.
	// Tests inject a mock here to avoid network access.
	Lookup dict.LookupFunc
	// Logger receives progress and failure logs; nil discards them.
	Logger *slog.Logger
	// Workers is the number of concurrent lookups (default 2).
	Workers int
	// QueueSize is the pending queue capacity (default 1024).
	QueueSize int
	// LookupBudget is the maximum number of dictionary lookups (cache
	// misses) the worker performs per hour; 0, the zero value, means
	// unlimited. It bounds how many third-party requests word collection can
	// trigger. The server passes SNOW_ENRICH_RATE (default 600).
	LookupBudget int
	// Now is the clock used for the lookup budget window; nil uses time.Now.
	// Tests inject a fake clock.
	Now func() time.Time
}

// Worker enriches wordbook entries with translations fetched from the
// dictionary. Enqueue never blocks on network work: HTTP handlers only add
// words to the queue and a small pool of goroutines performs the lookups.
type Worker struct {
	store        *store.Store
	lookup       dict.LookupFunc
	log          *slog.Logger
	workers      int
	queue        chan string
	lookupBudget int
	now          func() time.Time

	baseCtx context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup

	mu      sync.Mutex
	pending map[string]struct{}
	closed  bool

	// budgetMu guards the lookup budget counters below.
	budgetMu     sync.Mutex
	windowStart  time.Time
	used         int
	windowWarned bool
}

// New builds a Worker. Call Start before Enqueue.
func New(opts Options) *Worker {
	w := &Worker{
		store:        opts.Store,
		lookup:       opts.Lookup,
		log:          opts.Logger,
		workers:      opts.Workers,
		queue:        make(chan string, opts.QueueSize),
		pending:      make(map[string]struct{}),
		lookupBudget: opts.LookupBudget,
		now:          opts.Now,
	}
	if w.lookup == nil {
		w.lookup = dict.NewClient().Lookup
	}
	if w.log == nil {
		w.log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	if w.workers <= 0 {
		w.workers = DefaultWorkers
	}
	if opts.QueueSize <= 0 {
		w.queue = make(chan string, DefaultQueueSize)
	}
	if w.now == nil {
		w.now = time.Now
	}
	w.baseCtx, w.cancel = context.WithCancel(context.Background())
	return w
}

// Start launches the worker goroutines.
func (w *Worker) Start() {
	for i := 0; i < w.workers; i++ {
		w.wg.Add(1)
		go w.run()
	}
}

// Close stops accepting new words, cancels in-flight lookups and waits for the
// worker goroutines to exit. Words that were not processed stay unfilled and
// are retried by the next Backfill at startup.
func (w *Worker) Close() {
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return
	}
	w.closed = true
	w.cancel()
	close(w.queue)
	w.mu.Unlock()
	w.wg.Wait()
}

// Enqueue schedules words for enrichment. Words are normalized (trimmed,
// lowercased) and deduplicated while queued or in flight. It never blocks: if
// the queue is full the word is dropped and can be retried later.
func (w *Worker) Enqueue(words ...string) {
	for _, raw := range words {
		word := strings.ToLower(strings.TrimSpace(raw))
		if word == "" {
			continue
		}
		w.mu.Lock()
		if w.closed {
			w.mu.Unlock()
			return
		}
		if _, ok := w.pending[word]; ok {
			w.mu.Unlock()
			continue
		}
		w.pending[word] = struct{}{}
		select {
		case w.queue <- word:
		default:
			// Queue full: forget the dedupe entry so a later call can retry.
			delete(w.pending, word)
			w.log.Warn("enrich: queue full, dropping word", "word", word)
		}
		w.mu.Unlock()
	}
}

// EnqueueEmpty looks up which of words have a wordbook entry with an empty
// translation for userID and enqueues them. It only touches the database, so
// calling it from a request handler never waits for a dictionary lookup.
func (w *Worker) EnqueueEmpty(ctx context.Context, userID int64, words []string) {
	if len(words) == 0 {
		return
	}
	empty, err := w.store.WordsWithEmptyTranslation(ctx, userID, words)
	if err != nil {
		w.log.Warn("enrich: list words with empty translation", "error", err)
		return
	}
	w.Enqueue(empty...)
}

// Backfill enqueues every wordbook word that still has an empty translation
// (across all users). Cached translations are applied without a network call.
func (w *Worker) Backfill(ctx context.Context) error {
	words, err := w.store.WordsWithEmptyTranslation(ctx, 0, nil)
	if err != nil {
		return err
	}
	if len(words) > 0 {
		w.log.Info("enrich: backfilling word translations", "words", len(words))
	}
	w.Enqueue(words...)
	return nil
}

func (w *Worker) run() {
	defer w.wg.Done()
	for word := range w.queue {
		if w.baseCtx.Err() == nil {
			w.process(word)
		}
		w.mu.Lock()
		delete(w.pending, word)
		w.mu.Unlock()
	}
}

// allowLookup consumes one unit of the hourly lookup budget. It reports false
// when the budget is exhausted for the current window, in which case the word
// stays un-enriched and is retried by a later enqueue or backfill. Each
// exhausted window logs a single warning. Cached translations never consume
// budget because they need no network request.
func (w *Worker) allowLookup() bool {
	w.budgetMu.Lock()
	defer w.budgetMu.Unlock()
	if w.lookupBudget <= 0 {
		return true
	}
	now := w.now()
	// Fixed windows anchored at the first lookup after the previous window
	// ended, so an idle worker starts a fresh budget when work arrives.
	if w.windowStart.IsZero() || now.Sub(w.windowStart) >= budgetWindow {
		w.windowStart = now
		w.used = 0
		w.windowWarned = false
	}
	if w.used >= w.lookupBudget {
		if !w.windowWarned {
			w.windowWarned = true
			w.log.Warn("enrich: hourly lookup budget exhausted, dictionary lookups pause until the next window",
				"budget", w.lookupBudget, "window", budgetWindow.String())
		}
		return false
	}
	w.used++
	return true
}

// process resolves and stores the translation of one normalized word: a cache
// hit is applied directly, otherwise the dictionary is queried, the result is
// cached and the matching wordbook rows are filled. Failures are logged and
// leave the word for a later retry.
func (w *Worker) process(word string) {
	ctx, cancel := context.WithTimeout(w.baseCtx, lookupTimeout)
	defer cancel()
	now := model.Now()

	cached, err := w.store.GetTranslation(ctx, word)
	switch {
	case err == nil:
		w.fill(ctx, word, cached.Translation, cached.PhoneticUk, cached.PhoneticUs, cached.Source, now)
		return
	case !errors.Is(err, store.ErrNotFound):
		if w.baseCtx.Err() == nil {
			w.log.Warn("enrich: load cached translation", "word", word, "error", err)
		}
		return
	}

	if !w.allowLookup() {
		return
	}
	res, err := w.lookup(ctx, word)
	if err != nil {
		if w.baseCtx.Err() == nil {
			w.log.Warn("enrich: lookup failed", "word", word, "error", err)
		}
		return
	}
	translation := strings.TrimSpace(res.Translation)
	if translation == "" {
		w.log.Warn("enrich: lookup returned no translation", "word", word)
		return
	}
	entry := store.Translation{
		Word:        word,
		Translation: translation,
		PhoneticUk:  strings.TrimSpace(res.PhoneticUk),
		PhoneticUs:  strings.TrimSpace(res.PhoneticUs),
		Source:      res.Source,
		UpdatedAt:   now,
	}
	if entry.Source == "" {
		entry.Source = dict.SourceYoudao
	}
	if err := w.store.UpsertTranslation(ctx, entry); err != nil {
		// The cache write failed but the wordbook can still be filled.
		w.log.Warn("enrich: cache translation", "word", word, "error", err)
	}
	w.fill(ctx, word, entry.Translation, entry.PhoneticUk, entry.PhoneticUs, entry.Source, now)
}

func (w *Worker) fill(ctx context.Context, word, translation, uk, us, source, now string) {
	n, err := w.store.FillWordbookTranslation(ctx, word, translation, uk, us, now)
	if err != nil {
		if w.baseCtx.Err() == nil {
			w.log.Warn("enrich: fill wordbook", "word", word, "error", err)
		}
		return
	}
	if n > 0 {
		w.log.Info("enrich: wordbook translation filled", "word", word, "rows", n, "source", source)
	}
}
