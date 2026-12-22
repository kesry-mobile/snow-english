package dict_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/kesry-mobile/snow-english/server/internal/dict"
)

func TestParseYoudao(t *testing.T) {
	body := `{
	  "ec": {
	    "word": [
	      {
	        "ukphone": "juːz",
	        "usphone": "juːz",
	        "trs": [
	          {"tr": [{"l": {"i": ["n. 有效运用；部署，调动"]}}]},
	          {"tr": [{"l": {"i": ["v. 部署；调动"]}}]}
	        ]
	      }
	    ]
	  }
	}`
	res, err := dict.ParseYoudao([]byte(body))
	if err != nil {
		t.Fatalf("ParseYoudao: %v", err)
	}
	if res.Translation != "n. 有效运用；部署，调动；v. 部署；调动" {
		t.Fatalf("translation = %q", res.Translation)
	}
	if res.PhoneticUk != "juːz" || res.PhoneticUs != "juːz" {
		t.Fatalf("phonetics = %q/%q", res.PhoneticUk, res.PhoneticUs)
	}
	if res.Source != dict.SourceYoudao {
		t.Fatalf("source = %q, want %q", res.Source, dict.SourceYoudao)
	}

	// Multiple i entries inside one tr are joined and de-duplicated; blank
	// entries and trailing separators are dropped.
	body = `{"ec":{"word":[{"ukphone":"  ","usphone":"ˈæpl","trs":[{"tr":[{"l":{"i":["使用；","用途","使用；",""]}}]}]}]}}`
	res, err = dict.ParseYoudao([]byte(body))
	if err != nil {
		t.Fatalf("ParseYoudao(multi): %v", err)
	}
	if res.Translation != "使用；用途" {
		t.Fatalf("multi translation = %q, want 使用；用途", res.Translation)
	}
	if res.PhoneticUk != "" || res.PhoneticUs != "ˈæpl" {
		t.Fatalf("multi phonetics = %q/%q", res.PhoneticUk, res.PhoneticUs)
	}
}

func TestParseYoudaoNoResult(t *testing.T) {
	cases := []string{
		`{}`,
		`{"ec":{}}`,
		`{"ec":{"word":[]}}`,
		`{"ec":{"word":[{"trs":[]}]}}`,
		`{"ec":{"word":[{"trs":[{"tr":[{"l":{"i":[""," "]}}]}]}]}}`,
	}
	for _, body := range cases {
		if _, err := dict.ParseYoudao([]byte(body)); !errors.Is(err, dict.ErrNoResult) {
			t.Errorf("ParseYoudao(%s) error = %v, want ErrNoResult", body, err)
		}
	}
	if _, err := dict.ParseYoudao([]byte("{not json")); err == nil {
		t.Errorf("ParseYoudao(invalid) = nil error, want error")
	}
}

func TestParseMyMemory(t *testing.T) {
	body := `{"responseData":{"translatedText":"部署"},"responseStatus":200,"quotaFinished":false}`
	res, err := dict.ParseMyMemory([]byte(body))
	if err != nil {
		t.Fatalf("ParseMyMemory: %v", err)
	}
	if res.Translation != "部署" || res.Source != dict.SourceMyMemory || res.PhoneticUk != "" || res.PhoneticUs != "" {
		t.Fatalf("unexpected result: %+v", res)
	}

	// HTML entities are unescaped.
	res, err = dict.ParseMyMemory([]byte(`{"responseData":{"translatedText":" a &amp; b "}}`))
	if err != nil || res.Translation != "a & b" {
		t.Fatalf("entity result = %+v, %v", res, err)
	}

	if _, err := dict.ParseMyMemory([]byte(`{"responseData":{"translatedText":""}}`)); !errors.Is(err, dict.ErrNoResult) {
		t.Errorf("empty translation error = %v, want ErrNoResult", err)
	}
	if _, err := dict.ParseMyMemory([]byte(`{"responseData":{"translatedText":"x"},"quotaFinished":true}`)); err == nil {
		t.Errorf("quotaFinished response accepted")
	}
	if _, err := dict.ParseMyMemory([]byte("{not json")); err == nil {
		t.Errorf("ParseMyMemory(invalid) = nil error, want error")
	}
}

// lookupServer serves fake Youdao and MyMemory endpoints and records the
// requests it received.
type lookupServer struct {
	mu          sync.Mutex
	server      *httptest.Server
	youdaoCalls int
	memoryCalls int
	youdaoQ     string
	memoryQ     string
	memoryPair  string
}

func newLookupServer(t *testing.T, youdao, mymemory http.HandlerFunc) *lookupServer {
	t.Helper()
	ls := &lookupServer{}
	mux := http.NewServeMux()
	mux.HandleFunc("/jsonapi", func(w http.ResponseWriter, r *http.Request) {
		ls.mu.Lock()
		ls.youdaoCalls++
		ls.youdaoQ = r.URL.Query().Get("q")
		ls.mu.Unlock()
		youdao(w, r)
	})
	mux.HandleFunc("/get", func(w http.ResponseWriter, r *http.Request) {
		ls.mu.Lock()
		ls.memoryCalls++
		ls.memoryQ = r.URL.Query().Get("q")
		ls.memoryPair = r.URL.Query().Get("langpair")
		ls.mu.Unlock()
		mymemory(w, r)
	})
	ls.server = httptest.NewServer(mux)
	t.Cleanup(ls.server.Close)
	return ls
}

func (ls *lookupServer) client() *dict.Client {
	return &dict.Client{
		HTTP:        ls.server.Client(),
		YoudaoURL:   ls.server.URL + "/jsonapi",
		MyMemoryURL: ls.server.URL + "/get",
		UserAgent:   "test-agent",
	}
}

func youdaoOK(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ec": map[string]any{
			"word": []any{map[string]any{
				"ukphone": "dɪˈplɔɪ",
				"usphone": "dɪˈplɔɪ",
				"trs": []any{
					map[string]any{"tr": []any{map[string]any{"l": map[string]any{"i": []string{"v. 部署；调动"}}}}},
				},
			}},
		},
	})
}

func TestClientLookupUsesYoudaoFirst(t *testing.T) {
	ls := newLookupServer(t, youdaoOK, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("MyMemory must not be called when Youdao succeeds")
		w.WriteHeader(http.StatusInternalServerError)
	})
	res, err := ls.client().Lookup(context.Background(), "  Deploy ")
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if res.Translation != "v. 部署；调动" || res.PhoneticUk != "dɪˈplɔɪ" || res.PhoneticUs != "dɪˈplɔɪ" || res.Source != dict.SourceYoudao {
		t.Fatalf("unexpected result: %+v", res)
	}
	ls.mu.Lock()
	defer ls.mu.Unlock()
	if ls.youdaoCalls != 1 || ls.youdaoQ != "deploy" {
		t.Fatalf("youdao calls=%d q=%q, want 1 call with q=deploy", ls.youdaoCalls, ls.youdaoQ)
	}
	if ls.memoryCalls != 0 {
		t.Fatalf("mymemory calls = %d, want 0", ls.memoryCalls)
	}
}

func TestClientLookupFallsBackToMyMemory(t *testing.T) {
	cases := map[string]http.HandlerFunc{
		"youdao 500": func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		},
		"youdao no result": func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"ec":{}}`))
		},
		"youdao invalid json": func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`not json`))
		},
	}
	for name, youdao := range cases {
		t.Run(name, func(t *testing.T) {
			ls := newLookupServer(t, youdao, func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(`{"responseData":{"translatedText":"部署"},"responseStatus":200}`))
			})
			res, err := ls.client().Lookup(context.Background(), "Deployment")
			if err != nil {
				t.Fatalf("Lookup: %v", err)
			}
			if res.Translation != "部署" || res.Source != dict.SourceMyMemory || res.PhoneticUk != "" || res.PhoneticUs != "" {
				t.Fatalf("unexpected fallback result: %+v", res)
			}
			ls.mu.Lock()
			defer ls.mu.Unlock()
			if ls.youdaoCalls != 1 || ls.memoryCalls != 1 {
				t.Fatalf("calls = youdao %d / mymemory %d, want 1/1", ls.youdaoCalls, ls.memoryCalls)
			}
			if ls.memoryQ != "deployment" || ls.memoryPair != "en|zh-CN" {
				t.Fatalf("mymemory q=%q langpair=%q", ls.memoryQ, ls.memoryPair)
			}
		})
	}
}

func TestClientLookupBothSourcesFail(t *testing.T) {
	ls := newLookupServer(t,
		func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusBadGateway) },
		func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusTooManyRequests) },
	)
	_, err := ls.client().Lookup(context.Background(), "zephyr")
	if err == nil {
		t.Fatalf("Lookup = nil error, want error")
	}
	if !strings.Contains(err.Error(), "zephyr") {
		t.Fatalf("error should mention the word: %v", err)
	}
	ls.mu.Lock()
	defer ls.mu.Unlock()
	if ls.youdaoCalls != 1 || ls.memoryCalls != 1 {
		t.Fatalf("calls = youdao %d / mymemory %d, want 1/1", ls.youdaoCalls, ls.memoryCalls)
	}
}

func TestClientLookupEmptyWord(t *testing.T) {
	ls := newLookupServer(t, youdaoOK, youdaoOK)
	if _, err := ls.client().Lookup(context.Background(), "   "); err == nil {
		t.Fatalf("Lookup(blank) = nil error, want error")
	}
	ls.mu.Lock()
	defer ls.mu.Unlock()
	if ls.youdaoCalls != 0 || ls.memoryCalls != 0 {
		t.Fatalf("blank word must not issue requests: %d/%d", ls.youdaoCalls, ls.memoryCalls)
	}
}

func TestClientLookupRespectsContext(t *testing.T) {
	ls := newLookupServer(t, youdaoOK, youdaoOK)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ls.client().Lookup(ctx, "deploy"); err == nil {
		t.Fatalf("Lookup(cancelled ctx) = nil error, want error")
	}
}
