package httpapi_test

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/kesry-mobile/snow-english/server/internal/dict"
	"github.com/kesry-mobile/snow-english/server/internal/httpapi"
	"github.com/kesry-mobile/snow-english/server/internal/model"
)

// knowledgeText is used by the import tests. Its sentences are:
//   - "Zephyr winds bring quasar light." (5 words, short)
//   - "Nebula clouds bring zephyr rain above the quiet galaxy tonight." (10 words, long)
//   - "They abandon the plan." (5 words, short)
//
// "abandon" exists in the seed content and is reused; "quiet" fails the mock
// dictionary lookup and is skipped.
const knowledgeText = "Zephyr winds bring quasar light. Nebula clouds bring zephyr rain above the quiet galaxy tonight. They abandon the plan."

type mockDict struct {
	mu    sync.Mutex
	calls []string
}

func (m *mockDict) lookup(ctx context.Context, word string) (dict.Result, error) {
	m.mu.Lock()
	m.calls = append(m.calls, word)
	m.mu.Unlock()
	if word == "quiet" {
		return dict.Result{}, dict.ErrNoResult
	}
	return dict.Result{
		Translation: "释义-" + word,
		PhoneticUk:  "uk-" + word,
		Source:      dict.SourceYoudao,
	}, nil
}

func (m *mockDict) called(word string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, c := range m.calls {
		if c == word {
			return true
		}
	}
	return false
}

type knowledgeListResp struct {
	Items      []model.KnowledgeImport `json:"items"`
	NextCursor string                  `json:"nextCursor"`
}

type knowledgeSentencesResp struct {
	Items      []model.KnowledgeSentence `json:"items"`
	NextCursor string                    `json:"nextCursor"`
}

type knowledgeWordsResp struct {
	Items      []model.KnowledgeWord `json:"items"`
	NextCursor string                `json:"nextCursor"`
}

func newKnowledgeEnv(t *testing.T) (*testEnv, *mockDict, string, string) {
	t.Helper()
	mock := &mockDict{}
	env := newTestEnvWithOptions(t, nil, func(opts *httpapi.Options) {
		opts.Lookup = mock.lookup
	})
	admin := env.createAdmin("admin", testPassword)
	user := env.register("alice", "")
	return env, mock, admin.Token, user.Token
}

// doMultipart performs a multipart/form-data POST. fileName is only added
// when non-empty.
func (e *testEnv) doMultipart(path, token string, fields map[string]string, fileName string, fileData []byte) apiResponse {
	e.t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for k, v := range fields {
		if err := mw.WriteField(k, v); err != nil {
			e.t.Fatalf("write field %s: %v", k, err)
		}
	}
	if fileName != "" {
		fw, err := mw.CreateFormFile("file", fileName)
		if err != nil {
			e.t.Fatalf("create form file: %v", err)
		}
		if _, err := fw.Write(fileData); err != nil {
			e.t.Fatalf("write form file: %v", err)
		}
	}
	if err := mw.Close(); err != nil {
		e.t.Fatalf("close multipart: %v", err)
	}
	req, err := http.NewRequest(http.MethodPost, e.server.URL+path, &body)
	if err != nil {
		e.t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatalf("POST %s: %v", path, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		e.t.Fatalf("read response body: %v", err)
	}
	return apiResponse{status: resp.StatusCode, body: raw, header: resp.Header}
}

func (e *testEnv) createKnowledgeImport(token, title, level, text string) model.KnowledgeImport {
	e.t.Helper()
	resp := e.doMultipart("/api/v1/admin/imports", token, map[string]string{
		"title": title,
		"level": level,
		"text":  text,
	}, "", nil)
	assertStatus(e.t, resp, http.StatusCreated)
	return decodeBody[model.KnowledgeImport](e.t, resp.body)
}

func findKnowledgeWord(items []model.KnowledgeWord, headword string) (model.KnowledgeWord, bool) {
	for _, it := range items {
		if it.Headword == headword {
			return it, true
		}
	}
	return model.KnowledgeWord{}, false
}

func TestAdminKnowledgeImportLifecycle(t *testing.T) {
	env, mock, adminToken, userToken := newKnowledgeEnv(t)

	// Regular users cannot use the admin import endpoints.
	resp := env.doMultipart("/api/v1/admin/imports", userToken, map[string]string{"title": "x", "level": "senior", "text": "Cats sleep."}, "", nil)
	assertErrorCode(t, resp, http.StatusForbidden, "FORBIDDEN")

	resp = env.doMultipart("/api/v1/admin/imports", adminToken, map[string]string{
		"title":       "科技英语精选",
		"level":       "senior",
		"domain":      "科技",
		"description": "科技英语阅读材料",
		"text":        knowledgeText,
	}, "", nil)
	assertStatus(t, resp, http.StatusCreated)
	created := decodeBody[model.KnowledgeImport](t, resp.body)
	if created.ID != 1 || created.PackCode != "knowledge-1" {
		t.Fatalf("created = %+v, want id 1 pack knowledge-1", created)
	}
	if created.Status != model.KnowledgeDraft || created.PublishedAt != "" {
		t.Fatalf("created status = %q publishedAt = %q, want draft/empty", created.Status, created.PublishedAt)
	}
	if created.SourceType != "text" || created.SourceName != "" {
		t.Fatalf("created source = %q/%q, want text/empty", created.SourceType, created.SourceName)
	}
	if created.Title != "科技英语精选" || created.Level != "senior" || created.Domain != "科技" || created.Description != "科技英语阅读材料" {
		t.Fatalf("created metadata = %+v", created)
	}
	if created.SentenceCount != 3 || created.ShortCount != 2 || created.LongCount != 1 || created.HardCount != 0 {
		t.Fatalf("sentence counts = %d/%d/%d/%d, want 3/2/1/0",
			created.SentenceCount, created.ShortCount, created.LongCount, created.HardCount)
	}
	if created.WordCount != 12 || created.SkippedWordCount != 1 {
		t.Fatalf("word counts = %d/%d, want 12/1", created.WordCount, created.SkippedWordCount)
	}
	if _, err := model.ParseTime(created.Version); err != nil {
		t.Fatalf("version %q is not RFC3339: %v", created.Version, err)
	}
	// The seed word "abandon" is reused without a dictionary lookup.
	if mock.called("abandon") {
		t.Fatalf("dictionary was called for the seed word abandon")
	}
	if !mock.called("zephyr") {
		t.Fatalf("dictionary was not called for zephyr")
	}

	// Admin summary.
	resp = env.do(http.MethodGet, "/api/v1/admin/imports/1", adminToken, nil)
	assertStatus(t, resp, http.StatusOK)
	got := decodeBody[model.KnowledgeImport](t, resp.body)
	if got.ID != created.ID || got.Title != created.Title || got.WordCount != created.WordCount {
		t.Fatalf("admin get = %+v, want %+v", got, created)
	}
	resp = env.do(http.MethodGet, "/api/v1/admin/imports/999", adminToken, nil)
	assertErrorCode(t, resp, http.StatusNotFound, "NOT_FOUND")

	// Sentences: order, kinds and pagination.
	resp = env.do(http.MethodGet, "/api/v1/admin/imports/1/sentences", adminToken, nil)
	assertStatus(t, resp, http.StatusOK)
	sentences := decodeBody[knowledgeSentencesResp](t, resp.body)
	if len(sentences.Items) != 3 {
		t.Fatalf("sentences = %d, want 3", len(sentences.Items))
	}
	if sentences.Items[0].Position != 0 || sentences.Items[0].Kind != "short" || sentences.Items[0].WordCount != 5 {
		t.Fatalf("first sentence = %+v", sentences.Items[0])
	}
	if sentences.Items[1].Position != 1 || sentences.Items[1].Kind != "long" {
		t.Fatalf("second sentence = %+v", sentences.Items[1])
	}
	if sentences.Items[2].Position != 2 || sentences.Items[2].Kind != "short" {
		t.Fatalf("third sentence = %+v", sentences.Items[2])
	}
	if len(sentences.Items[0].Words) == 0 || sentences.Items[0].Words[0] != "zephyr" {
		t.Fatalf("first sentence words = %v", sentences.Items[0].Words)
	}
	resp = env.do(http.MethodGet, "/api/v1/admin/imports/1/sentences?kind=long", adminToken, nil)
	assertStatus(t, resp, http.StatusOK)
	longOnly := decodeBody[knowledgeSentencesResp](t, resp.body)
	if len(longOnly.Items) != 1 || longOnly.Items[0].Position != 1 {
		t.Fatalf("long sentences = %+v", longOnly.Items)
	}
	resp = env.do(http.MethodGet, "/api/v1/admin/imports/1/sentences?kind=bogus", adminToken, nil)
	assertErrorCode(t, resp, http.StatusBadRequest, "BAD_REQUEST")

	// Words: frequency order, meanings and q filter.
	resp = env.do(http.MethodGet, "/api/v1/admin/imports/1/words", adminToken, nil)
	assertStatus(t, resp, http.StatusOK)
	words := decodeBody[knowledgeWordsResp](t, resp.body)
	if len(words.Items) != 12 {
		t.Fatalf("words = %d, want 12", len(words.Items))
	}
	if words.Items[0].Headword != "zephyr" || words.Items[0].Frequency != 2 {
		t.Fatalf("first word = %+v, want zephyr frequency 2", words.Items[0])
	}
	if words.Items[1].Headword != "bring" || words.Items[1].Frequency != 2 {
		t.Fatalf("second word = %+v, want bring frequency 2", words.Items[1])
	}
	zephyr := words.Items[0]
	if zephyr.WordID == 0 || zephyr.PhoneticUk != "uk-zephyr" || zephyr.PartOfSpeech != "" {
		t.Fatalf("zephyr details = %+v", zephyr)
	}
	if len(zephyr.Definitions) != 1 || zephyr.Definitions[0].Meaning != "释义-zephyr" ||
		zephyr.Definitions[0].Example != "Zephyr winds bring quasar light." {
		t.Fatalf("zephyr definitions = %+v", zephyr.Definitions)
	}
	if _, ok := findKnowledgeWord(words.Items, "quiet"); ok {
		t.Fatalf("quiet should have been skipped")
	}
	abandon, ok := findKnowledgeWord(words.Items, "abandon")
	if !ok {
		t.Fatalf("abandon missing from words: %+v", words.Items)
	}
	if abandon.PartOfSpeech != "v." || len(abandon.Definitions) == 0 || abandon.Definitions[0].Meaning != "放弃；抛弃" {
		t.Fatalf("abandon should reuse the seed entry: %+v", abandon)
	}
	resp = env.do(http.MethodGet, "/api/v1/admin/imports/1/words?q=ABAND", adminToken, nil)
	assertStatus(t, resp, http.StatusOK)
	filtered := decodeBody[knowledgeWordsResp](t, resp.body)
	if len(filtered.Items) != 1 || filtered.Items[0].Headword != "abandon" {
		t.Fatalf("q filter = %+v, want abandon", filtered.Items)
	}
	// Word pagination uses an opaque (frequency, id) cursor.
	resp = env.do(http.MethodGet, "/api/v1/admin/imports/1/words?limit=1", adminToken, nil)
	assertStatus(t, resp, http.StatusOK)
	page := decodeBody[knowledgeWordsResp](t, resp.body)
	if len(page.Items) != 1 || page.Items[0].Headword != "zephyr" || page.NextCursor == "" {
		t.Fatalf("word page 1 = %+v", page)
	}
	resp = env.do(http.MethodGet, withQuery("/api/v1/admin/imports/1/words", map[string]string{"limit": "1", "cursor": page.NextCursor}), adminToken, nil)
	assertStatus(t, resp, http.StatusOK)
	page2 := decodeBody[knowledgeWordsResp](t, resp.body)
	if len(page2.Items) != 1 || page2.Items[0].Headword != "bring" {
		t.Fatalf("word page 2 = %+v", page2)
	}

	// Draft imports are hidden from regular users and from public pack
	// downloads.
	resp = env.do(http.MethodGet, "/api/v1/content/manifest", userToken, nil)
	assertStatus(t, resp, http.StatusOK)
	manifest := decodeBody[manifestResponse](t, resp.body)
	for _, p := range manifest.Packs {
		if p.Code == "knowledge-1" {
			t.Fatalf("draft pack knowledge-1 is listed in the public manifest")
		}
	}
	resp = env.do(http.MethodGet, "/api/v1/packs/knowledge-1/words", userToken, nil)
	assertErrorCode(t, resp, http.StatusNotFound, "NOT_FOUND")
	// Words of a draft import are not readable one by one either.
	resp = env.do(http.MethodGet, "/api/v1/words/"+strconv.FormatInt(zephyr.WordID, 10), userToken, nil)
	assertErrorCode(t, resp, http.StatusNotFound, "NOT_FOUND")
	resp = env.do(http.MethodGet, "/api/v1/knowledge", userToken, nil)
	assertStatus(t, resp, http.StatusOK)
	if list := decodeBody[knowledgeListResp](t, resp.body); len(list.Items) != 0 {
		t.Fatalf("public knowledge list before publish = %+v, want empty", list.Items)
	}
	resp = env.do(http.MethodGet, "/api/v1/knowledge/1/sentences", userToken, nil)
	assertErrorCode(t, resp, http.StatusNotFound, "NOT_FOUND")

	// Publish: the import and its pack become visible, version stays stable.
	resp = env.do(http.MethodPost, "/api/v1/admin/imports/1/publish", adminToken, nil)
	assertStatus(t, resp, http.StatusOK)
	published := decodeBody[model.KnowledgeImport](t, resp.body)
	if published.Status != model.KnowledgePublished || published.PublishedAt == "" {
		t.Fatalf("published = %+v", published)
	}
	if published.Version != created.Version {
		t.Fatalf("version changed on publish: %q -> %q", created.Version, published.Version)
	}
	resp = env.do(http.MethodPost, "/api/v1/admin/imports/1/publish", adminToken, nil)
	assertStatus(t, resp, http.StatusOK)
	if again := decodeBody[model.KnowledgeImport](t, resp.body); again.PublishedAt != published.PublishedAt || again.Version != published.Version {
		t.Fatalf("idempotent publish changed fields: %+v -> %+v", published, again)
	}

	resp = env.do(http.MethodGet, "/api/v1/knowledge", userToken, nil)
	assertStatus(t, resp, http.StatusOK)
	list := decodeBody[knowledgeListResp](t, resp.body)
	if len(list.Items) != 1 || list.Items[0].ID != 1 || list.Items[0].Status != model.KnowledgePublished {
		t.Fatalf("public knowledge list = %+v", list.Items)
	}
	resp = env.do(http.MethodGet, "/api/v1/knowledge?level=senior", userToken, nil)
	assertStatus(t, resp, http.StatusOK)
	if l := decodeBody[knowledgeListResp](t, resp.body); len(l.Items) != 1 {
		t.Fatalf("level=senior = %+v, want 1 item", l.Items)
	}
	resp = env.do(http.MethodGet, "/api/v1/knowledge?level=primary", userToken, nil)
	assertStatus(t, resp, http.StatusOK)
	if l := decodeBody[knowledgeListResp](t, resp.body); len(l.Items) != 0 {
		t.Fatalf("level=primary = %+v, want empty", l.Items)
	}
	resp = env.do(http.MethodGet, "/api/v1/knowledge?level=bogus", userToken, nil)
	assertErrorCode(t, resp, http.StatusBadRequest, "BAD_REQUEST")

	resp = env.do(http.MethodGet, "/api/v1/knowledge/1/sentences", userToken, nil)
	assertStatus(t, resp, http.StatusOK)
	publicSentences := decodeBody[knowledgeSentencesResp](t, resp.body)
	if len(publicSentences.Items) != 3 || publicSentences.Items[0].Text != "Zephyr winds bring quasar light." {
		t.Fatalf("public sentences = %+v", publicSentences.Items)
	}
	resp = env.do(http.MethodGet, "/api/v1/knowledge/1/sentences?kind=short", userToken, nil)
	assertStatus(t, resp, http.StatusOK)
	if l := decodeBody[knowledgeSentencesResp](t, resp.body); len(l.Items) != 2 {
		t.Fatalf("public short sentences = %+v, want 2", l.Items)
	}
	resp = env.do(http.MethodGet, "/api/v1/knowledge/999/sentences", userToken, nil)
	assertErrorCode(t, resp, http.StatusNotFound, "NOT_FOUND")

	// The published pack is downloadable and reports its own version.
	resp = env.do(http.MethodGet, "/api/v1/packs/knowledge-1/words", userToken, nil)
	assertStatus(t, resp, http.StatusOK)
	packWords := decodeBody[wordsPage](t, resp.body)
	if packWords.Version != created.Version {
		t.Fatalf("pack words version = %q, want import version %q", packWords.Version, created.Version)
	}
	if len(packWords.Items) != 12 {
		t.Fatalf("pack words = %d, want 12", len(packWords.Items))
	}
	// Once published the words are also readable individually.
	resp = env.do(http.MethodGet, "/api/v1/words/"+strconv.FormatInt(zephyr.WordID, 10), userToken, nil)
	assertStatus(t, resp, http.StatusOK)
	if w := decodeBody[model.Word](t, resp.body); w.ID != zephyr.WordID || w.Headword != "zephyr" {
		t.Fatalf("published import word = %+v, want zephyr (id %d)", w, zephyr.WordID)
	}
	resp = env.do(http.MethodGet, "/api/v1/content/manifest", userToken, nil)
	assertStatus(t, resp, http.StatusOK)
	manifest = decodeBody[manifestResponse](t, resp.body)
	foundPack := false
	for _, p := range manifest.Packs {
		if p.Code == "knowledge-1" {
			foundPack = true
			if p.Version != created.Version {
				t.Fatalf("manifest pack version = %q, want %q", p.Version, created.Version)
			}
		}
	}
	if !foundPack {
		t.Fatalf("published pack knowledge-1 missing from manifest")
	}

	// Unpublish hides everything again.
	resp = env.do(http.MethodPost, "/api/v1/admin/imports/1/unpublish", adminToken, nil)
	assertStatus(t, resp, http.StatusOK)
	unpublished := decodeBody[model.KnowledgeImport](t, resp.body)
	if unpublished.Status != model.KnowledgeDraft || unpublished.PublishedAt != "" {
		t.Fatalf("unpublished = %+v", unpublished)
	}
	resp = env.do(http.MethodGet, "/api/v1/knowledge", userToken, nil)
	assertStatus(t, resp, http.StatusOK)
	if l := decodeBody[knowledgeListResp](t, resp.body); len(l.Items) != 0 {
		t.Fatalf("public knowledge list after unpublish = %+v, want empty", l.Items)
	}
	resp = env.do(http.MethodGet, "/api/v1/packs/knowledge-1/words", userToken, nil)
	assertErrorCode(t, resp, http.StatusNotFound, "NOT_FOUND")
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/words/"+strconv.FormatInt(zephyr.WordID, 10), userToken, nil), http.StatusNotFound, "NOT_FOUND")
	resp = env.do(http.MethodGet, "/api/v1/knowledge/1/sentences", userToken, nil)
	assertErrorCode(t, resp, http.StatusNotFound, "NOT_FOUND")

	// Delete removes the import and its pack.
	resp = env.do(http.MethodDelete, "/api/v1/admin/imports/1", adminToken, nil)
	assertStatus(t, resp, http.StatusNoContent)
	resp = env.do(http.MethodGet, "/api/v1/admin/imports/1", adminToken, nil)
	assertErrorCode(t, resp, http.StatusNotFound, "NOT_FOUND")
	resp = env.do(http.MethodDelete, "/api/v1/admin/imports/1", adminToken, nil)
	assertErrorCode(t, resp, http.StatusNotFound, "NOT_FOUND")
}

func TestAdminKnowledgeImportValidationAndFiles(t *testing.T) {
	env, _, adminToken, _ := newKnowledgeEnv(t)

	// File upload (.txt) with a competing text field: the file wins.
	resp := env.doMultipart("/api/v1/admin/imports", adminToken, map[string]string{
		"title":      "文件导入",
		"level":      "junior",
		"text":       "This text field must be ignored completely.",
		"sourceName": "ignored.txt",
	}, "notes.txt", []byte("Only cats sleep here."))
	assertStatus(t, resp, http.StatusCreated)
	fileImport := decodeBody[model.KnowledgeImport](t, resp.body)
	if fileImport.SourceType != "txt" || fileImport.SourceName != "notes.txt" {
		t.Fatalf("file import source = %q/%q, want txt/notes.txt", fileImport.SourceType, fileImport.SourceName)
	}
	if fileImport.SentenceCount != 1 {
		t.Fatalf("file import sentences = %d, want 1", fileImport.SentenceCount)
	}

	// Pasted text keeps sourceName.
	resp = env.doMultipart("/api/v1/admin/imports", adminToken, map[string]string{
		"title":      "粘贴文本",
		"level":      "primary",
		"text":       "Cats sleep here.",
		"sourceName": "课堂笔记",
	}, "", nil)
	assertStatus(t, resp, http.StatusCreated)
	textImport := decodeBody[model.KnowledgeImport](t, resp.body)
	if textImport.SourceType != "text" || textImport.SourceName != "课堂笔记" {
		t.Fatalf("text import source = %q/%q, want text/课堂笔记", textImport.SourceType, textImport.SourceName)
	}

	// Validation errors.
	cases := []struct {
		name     string
		fields   map[string]string
		fileName string
		fileData []byte
		wantMsg  string
	}{
		{
			name:    "missing title",
			fields:  map[string]string{"level": "senior", "text": "Cats sleep."},
			wantMsg: "缺少标题",
		},
		{
			name:    "invalid level",
			fields:  map[string]string{"title": "x", "level": "bogus", "text": "Cats sleep."},
			wantMsg: "无效的级别",
		},
		{
			name:    "domain level without domain",
			fields:  map[string]string{"title": "x", "level": "domain", "text": "Cats sleep."},
			wantMsg: "领域",
		},
		{
			name:    "no file or text",
			fields:  map[string]string{"title": "x", "level": "senior"},
			wantMsg: "请上传文件或粘贴文本",
		},
		{
			name:     "legacy doc",
			fields:   map[string]string{"title": "x", "level": "senior"},
			fileName: "old.doc",
			fileData: []byte("legacy"),
			wantMsg:  "请另存为 .docx",
		},
		{
			name:     "unsupported extension",
			fields:   map[string]string{"title": "x", "level": "senior"},
			fileName: "picture.png",
			fileData: []byte("png"),
			wantMsg:  "不支持的文件格式",
		},
		{
			name:    "only stopwords",
			fields:  map[string]string{"title": "x", "level": "senior", "text": "The and of to."},
			wantMsg: "未提取到可用的单词",
		},
		{
			name:    "text too long",
			fields:  map[string]string{"title": "x", "level": "senior", "text": strings.Repeat("word ", 40001)},
			wantMsg: "200000",
		},
		{
			// 1.25 MB body: the middleware allows up to 12 MiB on the import
			// endpoint, so this must reach the handler and fail on the text
			// length instead of being rejected as a too-large body.
			name:    "text over one mebibyte",
			fields:  map[string]string{"title": "x", "level": "senior", "text": strings.Repeat("word ", 250000)},
			wantMsg: "200000",
		},
		{
			name:     "file too large",
			fields:   map[string]string{"title": "x", "level": "senior"},
			fileName: "big.txt",
			fileData: bytes.Repeat([]byte("a"), (10<<20)+1),
			wantMsg:  "10 MiB",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp := env.doMultipart("/api/v1/admin/imports", adminToken, tc.fields, tc.fileName, tc.fileData)
			assertErrorCode(t, resp, http.StatusBadRequest, "BAD_REQUEST")
			body := decodeBody[errorResponse](t, resp.body)
			if !strings.Contains(body.Error.Message, tc.wantMsg) {
				t.Fatalf("message = %q, want it to contain %q", body.Error.Message, tc.wantMsg)
			}
		})
	}
}

func TestAdminKnowledgeImportPagination(t *testing.T) {
	env, _, adminToken, userToken := newKnowledgeEnv(t)

	first := env.createKnowledgeImport(adminToken, "First", "senior", knowledgeText)
	second := env.createKnowledgeImport(adminToken, "Second", "primary", "Cats sleep here.")
	third := env.createKnowledgeImport(adminToken, "Third", "senior", "Dogs run quickly.")

	// Admin list: id descending with cursor pagination.
	resp := env.do(http.MethodGet, "/api/v1/admin/imports?limit=1", adminToken, nil)
	assertStatus(t, resp, http.StatusOK)
	page := decodeBody[knowledgeListResp](t, resp.body)
	if len(page.Items) != 1 || page.Items[0].ID != third.ID || page.NextCursor == "" {
		t.Fatalf("admin list page 1 = %+v", page)
	}
	resp = env.do(http.MethodGet, withQuery("/api/v1/admin/imports", map[string]string{"limit": "1", "cursor": page.NextCursor}), adminToken, nil)
	assertStatus(t, resp, http.StatusOK)
	page2 := decodeBody[knowledgeListResp](t, resp.body)
	if len(page2.Items) != 1 || page2.Items[0].ID != second.ID || page2.NextCursor == "" {
		t.Fatalf("admin list page 2 = %+v", page2)
	}
	resp = env.do(http.MethodGet, withQuery("/api/v1/admin/imports", map[string]string{"limit": "1", "cursor": page2.NextCursor}), adminToken, nil)
	assertStatus(t, resp, http.StatusOK)
	page3 := decodeBody[knowledgeListResp](t, resp.body)
	if len(page3.Items) != 1 || page3.Items[0].ID != first.ID || page3.NextCursor != "" {
		t.Fatalf("admin list page 3 = %+v", page3)
	}
	// Level and status filters.
	resp = env.do(http.MethodGet, "/api/v1/admin/imports?level=primary", adminToken, nil)
	assertStatus(t, resp, http.StatusOK)
	if l := decodeBody[knowledgeListResp](t, resp.body); len(l.Items) != 1 || l.Items[0].ID != second.ID {
		t.Fatalf("level filter = %+v", l.Items)
	}
	resp = env.do(http.MethodGet, "/api/v1/admin/imports?status=bogus", adminToken, nil)
	assertErrorCode(t, resp, http.StatusBadRequest, "BAD_REQUEST")
	resp = env.do(http.MethodGet, "/api/v1/admin/imports?limit=0", adminToken, nil)
	assertErrorCode(t, resp, http.StatusBadRequest, "BAD_REQUEST")
	resp = env.do(http.MethodGet, "/api/v1/admin/imports?cursor=not-a-cursor", adminToken, nil)
	assertErrorCode(t, resp, http.StatusBadRequest, "BAD_REQUEST")

	// Sentence pagination by position.
	resp = env.do(http.MethodGet, "/api/v1/admin/imports/1/sentences?limit=1", adminToken, nil)
	assertStatus(t, resp, http.StatusOK)
	s1 := decodeBody[knowledgeSentencesResp](t, resp.body)
	if len(s1.Items) != 1 || s1.Items[0].Position != 0 || s1.NextCursor == "" {
		t.Fatalf("sentence page 1 = %+v", s1)
	}
	resp = env.do(http.MethodGet, withQuery("/api/v1/admin/imports/1/sentences", map[string]string{"limit": "1", "cursor": s1.NextCursor}), adminToken, nil)
	assertStatus(t, resp, http.StatusOK)
	s2 := decodeBody[knowledgeSentencesResp](t, resp.body)
	if len(s2.Items) != 1 || s2.Items[0].Position != 1 || s2.NextCursor == "" {
		t.Fatalf("sentence page 2 = %+v", s2)
	}
	resp = env.do(http.MethodGet, withQuery("/api/v1/admin/imports/1/sentences", map[string]string{"limit": "1", "cursor": s2.NextCursor}), adminToken, nil)
	assertStatus(t, resp, http.StatusOK)
	s3 := decodeBody[knowledgeSentencesResp](t, resp.body)
	if len(s3.Items) != 1 || s3.Items[0].Position != 2 || s3.NextCursor != "" {
		t.Fatalf("sentence page 3 = %+v", s3)
	}

	// Publish the first two imports and page through the public list.
	for _, id := range []int64{first.ID, second.ID} {
		resp = env.do(http.MethodPost, "/api/v1/admin/imports/"+strconvID(id)+"/publish", adminToken, nil)
		assertStatus(t, resp, http.StatusOK)
	}
	resp = env.do(http.MethodGet, "/api/v1/knowledge?limit=1", userToken, nil)
	assertStatus(t, resp, http.StatusOK)
	p1 := decodeBody[knowledgeListResp](t, resp.body)
	if len(p1.Items) != 1 || p1.Items[0].ID != second.ID || p1.NextCursor == "" {
		t.Fatalf("public list page 1 = %+v", p1)
	}
	resp = env.do(http.MethodGet, withQuery("/api/v1/knowledge", map[string]string{"limit": "1", "cursor": p1.NextCursor}), userToken, nil)
	assertStatus(t, resp, http.StatusOK)
	p2 := decodeBody[knowledgeListResp](t, resp.body)
	if len(p2.Items) != 1 || p2.Items[0].ID != first.ID || p2.NextCursor != "" {
		t.Fatalf("public list page 2 = %+v", p2)
	}
	resp = env.do(http.MethodGet, "/api/v1/knowledge?limit=0", userToken, nil)
	assertErrorCode(t, resp, http.StatusBadRequest, "BAD_REQUEST")
	resp = env.do(http.MethodGet, "/api/v1/knowledge?cursor=bad", userToken, nil)
	assertErrorCode(t, resp, http.StatusBadRequest, "BAD_REQUEST")
}

func TestKnowledgePermissions(t *testing.T) {
	env, _, adminToken, userToken := newKnowledgeEnv(t)
	env.createKnowledgeImport(adminToken, "Draft", "senior", "Cats sleep here.")

	// Authentication is required for the public knowledge endpoints.
	resp := env.do(http.MethodGet, "/api/v1/knowledge", "", nil)
	assertErrorCode(t, resp, http.StatusUnauthorized, "UNAUTHORIZED")
	resp = env.do(http.MethodGet, "/api/v1/knowledge/1/sentences", "", nil)
	assertErrorCode(t, resp, http.StatusUnauthorized, "UNAUTHORIZED")

	// Admin endpoints require the admin role.
	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/v1/admin/imports"},
		{http.MethodGet, "/api/v1/admin/imports/1"},
		{http.MethodGet, "/api/v1/admin/imports/1/sentences"},
		{http.MethodGet, "/api/v1/admin/imports/1/words"},
		{http.MethodPost, "/api/v1/admin/imports/1/publish"},
		{http.MethodPost, "/api/v1/admin/imports/1/unpublish"},
		{http.MethodDelete, "/api/v1/admin/imports/1"},
	} {
		resp := env.do(tc.method, tc.path, userToken, nil)
		assertErrorCode(t, resp, http.StatusForbidden, "FORBIDDEN")
	}
	resp = env.do(http.MethodGet, "/api/v1/admin/imports", "", nil)
	assertErrorCode(t, resp, http.StatusUnauthorized, "UNAUTHORIZED")
	// Admins can also read the public list (any role may use it).
	resp = env.do(http.MethodGet, "/api/v1/knowledge", adminToken, nil)
	assertStatus(t, resp, http.StatusOK)
}

func strconvID(id int64) string {
	return strconv.FormatInt(id, 10)
}
