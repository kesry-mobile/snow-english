// Package dict looks up English→Chinese word translations from free online
// dictionaries: Youdao's jsonapi endpoint first, MyMemory as a fallback.
package dict

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Translation sources recorded in word_translations.source.
const (
	SourceYoudao   = "youdao"
	SourceMyMemory = "mymemory"
)

// Default endpoints.
const (
	DefaultYoudaoURL   = "https://dict.youdao.com/jsonapi"
	DefaultMyMemoryURL = "https://api.mymemory.translated.net/get"
)

const (
	defaultTimeout = 8 * time.Second
	maxBodyBytes   = 1 << 20 // 1 MiB
)

// ErrNoResult is returned when a source responded but had no usable
// translation for the word.
var ErrNoResult = errors.New("dict: no result")

// Result is one dictionary lookup result.
type Result struct {
	// Translation is the Chinese translation, e.g. "n. 有效运用；部署，调动".
	Translation string
	// PhoneticUk and PhoneticUs are raw phonetics without surrounding slashes.
	PhoneticUk string
	PhoneticUs string
	// Source is SourceYoudao or SourceMyMemory.
	Source string
}

// LookupFunc resolves the translation of a normalized lowercase word. It is
// the injection point used by the enrichment worker and by tests.
type LookupFunc func(ctx context.Context, word string) (Result, error)

// Client queries the Youdao and MyMemory HTTP endpoints.
type Client struct {
	// HTTP is the client used for requests; nil uses a default client with a
	// bounded timeout.
	HTTP *http.Client
	// YoudaoURL and MyMemoryURL override the endpoints (used by tests).
	YoudaoURL   string
	MyMemoryURL string
	// UserAgent is sent with every request.
	UserAgent string
}

// NewClient returns a Client with the default endpoints and timeout.
func NewClient() *Client {
	return &Client{
		HTTP:        &http.Client{Timeout: defaultTimeout},
		YoudaoURL:   DefaultYoudaoURL,
		MyMemoryURL: DefaultMyMemoryURL,
		UserAgent:   "snow-english-server/0.4",
	}
}

// Lookup tries Youdao first and falls back to MyMemory. The word is
// normalized (trimmed, lowercased) before querying. It returns an error when
// both sources fail or yield no translation.
func (c *Client) Lookup(ctx context.Context, word string) (Result, error) {
	w := strings.ToLower(strings.TrimSpace(word))
	if w == "" {
		return Result{}, fmt.Errorf("dict: empty word")
	}
	youdaoRes, youdaoErr := c.lookupYoudao(ctx, w)
	if youdaoErr == nil && strings.TrimSpace(youdaoRes.Translation) != "" {
		youdaoRes.Source = SourceYoudao
		return youdaoRes, nil
	}
	if youdaoErr == nil {
		youdaoErr = ErrNoResult
	}
	memRes, memErr := c.lookupMyMemory(ctx, w)
	if memErr == nil && strings.TrimSpace(memRes.Translation) != "" {
		memRes.Source = SourceMyMemory
		return memRes, nil
	}
	if memErr == nil {
		memErr = ErrNoResult
	}
	return Result{}, fmt.Errorf("dict: lookup %q failed: youdao: %v; mymemory: %v", w, youdaoErr, memErr)
}

func (c *Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: defaultTimeout}
}

func (c *Client) get(ctx context.Context, endpoint string, params url.Values) ([]byte, error) {
	u := endpoint
	if len(params) > 0 {
		u += "?" + params.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	if c.UserAgent != "" {
		req.Header.Set("User-Agent", c.UserAgent)
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}
	return body, nil
}

func (c *Client) lookupYoudao(ctx context.Context, word string) (Result, error) {
	endpoint := c.YoudaoURL
	if endpoint == "" {
		endpoint = DefaultYoudaoURL
	}
	body, err := c.get(ctx, endpoint, url.Values{"q": {word}})
	if err != nil {
		return Result{}, err
	}
	return ParseYoudao(body)
}

func (c *Client) lookupMyMemory(ctx context.Context, word string) (Result, error) {
	endpoint := c.MyMemoryURL
	if endpoint == "" {
		endpoint = DefaultMyMemoryURL
	}
	body, err := c.get(ctx, endpoint, url.Values{"q": {word}, "langpair": {"en|zh-CN"}})
	if err != nil {
		return Result{}, err
	}
	return ParseMyMemory(body)
}

// youdaoResponse is the subset of the Youdao jsonapi response used here:
// ec.word[0].ukphone / usphone / trs[].tr[].l.i[].
type youdaoResponse struct {
	EC struct {
		Word []struct {
			UkPhone string `json:"ukphone"`
			UsPhone string `json:"usphone"`
			Trs     []struct {
				Tr []struct {
					L struct {
						I []string `json:"i"`
					} `json:"l"`
				} `json:"tr"`
			} `json:"trs"`
		} `json:"word"`
	} `json:"ec"`
}

// ParseYoudao extracts the translation and phonetics from a Youdao jsonapi
// response body. The translation joins every ec.word[0].trs[].tr[].l.i[]
// entry with "；".
func ParseYoudao(body []byte) (Result, error) {
	var doc youdaoResponse
	if err := json.Unmarshal(body, &doc); err != nil {
		return Result{}, fmt.Errorf("youdao: decode: %w", err)
	}
	if len(doc.EC.Word) == 0 {
		return Result{}, ErrNoResult
	}
	w := doc.EC.Word[0]
	seen := make(map[string]struct{})
	parts := make([]string, 0)
	for _, trs := range w.Trs {
		for _, tr := range trs.Tr {
			for _, item := range tr.L.I {
				item = strings.Trim(strings.TrimSpace(item), "；; ")
				if item == "" {
					continue
				}
				if _, ok := seen[item]; ok {
					continue
				}
				seen[item] = struct{}{}
				parts = append(parts, item)
			}
		}
	}
	translation := strings.Join(parts, "；")
	if translation == "" {
		return Result{}, ErrNoResult
	}
	return Result{
		Translation: translation,
		PhoneticUk:  strings.TrimSpace(w.UkPhone),
		PhoneticUs:  strings.TrimSpace(w.UsPhone),
		Source:      SourceYoudao,
	}, nil
}

// myMemoryResponse is the subset of the MyMemory response used here.
type myMemoryResponse struct {
	ResponseData struct {
		TranslatedText string `json:"translatedText"`
	} `json:"responseData"`
	QuotaFinished bool `json:"quotaFinished"`
}

// ParseMyMemory extracts translatedText from a MyMemory response body. The
// result carries a translation only (no phonetics).
func ParseMyMemory(body []byte) (Result, error) {
	var doc myMemoryResponse
	if err := json.Unmarshal(body, &doc); err != nil {
		return Result{}, fmt.Errorf("mymemory: decode: %w", err)
	}
	if doc.QuotaFinished {
		return Result{}, fmt.Errorf("mymemory: quota finished")
	}
	translation := strings.TrimSpace(html.UnescapeString(doc.ResponseData.TranslatedText))
	if translation == "" {
		return Result{}, ErrNoResult
	}
	return Result{Translation: translation, Source: SourceMyMemory}, nil
}
