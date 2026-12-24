// Package httpapi implements the Snow English HTTP API (docs/api.md).
package httpapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/kesry-mobile/snow-english/server/internal/config"
	"github.com/kesry-mobile/snow-english/server/internal/dict"
	"github.com/kesry-mobile/snow-english/server/internal/model"
	"github.com/kesry-mobile/snow-english/server/internal/store"
)

// Options configures a Server.
type Options struct {
	Store   *store.Store
	Config  *config.Config
	Logger  *slog.Logger
	Version string
	Commit  string
	BuiltAt string
	// Enrich queues words whose wordbook entry has no translation yet. It is
	// optional: when nil (for example when SNOW_ENRICH=false) nothing is
	// enqueued.
	Enrich Enricher
	// Lookup resolves a word's dictionary translation when an admin imports
	// knowledge material. It is optional: nil uses dict.NewClient().Lookup.
	// Tests inject a mock here to avoid network access.
	Lookup dict.LookupFunc
}

// Enricher queues words that need a dictionary translation. Implementations
// must not block the caller on network work.
type Enricher interface {
	EnqueueEmpty(ctx context.Context, userID int64, words []string)
}

// Server holds the dependencies of the HTTP handlers.
type Server struct {
	store   *store.Store
	cfg     *config.Config
	log     *slog.Logger
	version string
	commit  string
	builtAt string
	limiter *rateLimiter
	enrich  Enricher
	lookup  dict.LookupFunc
}

// New builds the fully wrapped HTTP handler.
func New(opts Options) http.Handler {
	if opts.Store == nil {
		panic("httpapi: Store is required")
	}
	if opts.Config == nil {
		panic("httpapi: Config is required")
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	version := opts.Version
	if version == "" {
		version = "dev"
	}
	s := &Server{
		store:   opts.Store,
		cfg:     opts.Config,
		log:     logger,
		version: version,
		commit:  opts.Commit,
		builtAt: opts.BuiltAt,
		limiter: newRateLimiter(opts.Config.LoginRate),
		enrich:  opts.Enrich,
		lookup:  opts.Lookup,
	}
	if s.lookup == nil {
		s.lookup = dict.NewClient().Lookup
	}
	return s.middleware(s.routes())
}

// routes registers every endpoint. Go 1.22 method patterns are used.
func (s *Server) routes() http.Handler {
	api := http.NewServeMux()
	api.HandleFunc("GET /version", s.handleVersion)

	api.HandleFunc("POST /auth/register", s.rateLimit(s.handleRegister))
	api.HandleFunc("POST /auth/login", s.rateLimit(s.handleLogin))
	// Authenticated first so that only identified callers spend rate-limit
	// tokens: guessing the current password is throttled per IP.
	api.HandleFunc("POST /auth/change-password", s.requireAuth(s.rateLimit(s.handleChangePassword)))
	api.HandleFunc("GET /me", s.requireAuth(s.handleGetMe))
	api.HandleFunc("PATCH /me", s.requireAuth(s.handlePatchMe))

	api.HandleFunc("GET /content/manifest", s.requireAuth(s.handleManifest))
	api.HandleFunc("GET /packs/{code}/words", s.requireAuth(s.handlePackWords))
	api.HandleFunc("GET /words/{id}", s.requireAuth(s.handleWord))
	api.HandleFunc("GET /grammar", s.requireAuth(s.handleGrammarList))
	api.HandleFunc("GET /grammar/{id}", s.requireAuth(s.handleGrammarDetail))

	api.HandleFunc("POST /wordbook/sync", s.requireAuth(s.handleWordbookSync))
	api.HandleFunc("GET /wordbook", s.requireAuth(s.handleWordbookList))
	api.HandleFunc("PATCH /wordbook/{id}", s.requireAuth(s.handleWordbookPatch))

	api.HandleFunc("POST /progress/sync", s.requireAuth(s.handleProgressSync))
	api.HandleFunc("GET /progress", s.requireAuth(s.handleProgressList))

	api.HandleFunc("POST /checkins", s.requireAuth(s.handleCheckinUpsert))
	api.HandleFunc("GET /checkins", s.requireAuth(s.handleCheckinList))
	api.HandleFunc("GET /stats/summary", s.requireAuth(s.handleStatsSummary))
	api.HandleFunc("GET /priority", s.requireAuth(s.handlePriority))

	api.HandleFunc("POST /passages/sync", s.requireAuth(s.handlePassageSync))
	api.HandleFunc("GET /passages", s.requireAuth(s.handlePassageList))
	api.HandleFunc("GET /passages/{id}", s.requireAuth(s.handlePassageDetail))
	api.HandleFunc("GET /examples", s.requireAuth(s.handleExamples))

	api.HandleFunc("GET /knowledge", s.requireAuth(s.handleKnowledgeList))
	api.HandleFunc("GET /knowledge/{id}/sentences", s.requireAuth(s.handleKnowledgeSentences))

	api.HandleFunc("GET /admin/overview", s.requireAdmin(s.handleAdminOverview))
	api.HandleFunc("GET /admin/users", s.requireAdmin(s.handleAdminUsersList))
	api.HandleFunc("POST /admin/users", s.requireAdmin(s.handleAdminCreateUser))
	api.HandleFunc("PATCH /admin/users/{id}", s.requireAdmin(s.handleAdminPatchUser))
	api.HandleFunc("DELETE /admin/users/{id}", s.requireAdmin(s.handleAdminDeleteUser))
	api.HandleFunc("GET /admin/passages", s.requireAdmin(s.handleAdminPassagesList))
	api.HandleFunc("DELETE /admin/passages/{id}", s.requireAdmin(s.handleAdminDeletePassage))
	api.HandleFunc("GET /admin/wordbook", s.requireAdmin(s.handleAdminWordbookList))
	api.HandleFunc("DELETE /admin/wordbook/{id}", s.requireAdmin(s.handleAdminDeleteWordbook))
	api.HandleFunc("GET /admin/packs", s.requireAdmin(s.handleAdminPacks))
	api.HandleFunc("GET /admin/words", s.requireAdmin(s.handleAdminWordsList))
	api.HandleFunc("POST /admin/words", s.requireAdmin(s.handleAdminCreateWord))
	api.HandleFunc("PUT /admin/words/{id}", s.requireAdmin(s.handleAdminUpdateWord))
	api.HandleFunc("DELETE /admin/words/{id}", s.requireAdmin(s.handleAdminDeleteWord))
	api.HandleFunc("GET /admin/grammar", s.requireAdmin(s.handleAdminGrammarList))
	api.HandleFunc("POST /admin/grammar", s.requireAdmin(s.handleAdminCreateGrammar))
	api.HandleFunc("PUT /admin/grammar/{id}", s.requireAdmin(s.handleAdminUpdateGrammar))
	api.HandleFunc("DELETE /admin/grammar/{id}", s.requireAdmin(s.handleAdminDeleteGrammar))
	api.HandleFunc("GET /admin/settings", s.requireAdmin(s.handleAdminGetSettings))
	api.HandleFunc("PATCH /admin/settings", s.requireAdmin(s.handleAdminPatchSettings))
	api.HandleFunc("POST /admin/imports", s.requireAdmin(s.handleAdminImportCreate))
	api.HandleFunc("GET /admin/imports", s.requireAdmin(s.handleAdminImportsList))
	api.HandleFunc("GET /admin/imports/{id}", s.requireAdmin(s.handleAdminImportGet))
	api.HandleFunc("GET /admin/imports/{id}/sentences", s.requireAdmin(s.handleAdminImportSentences))
	api.HandleFunc("GET /admin/imports/{id}/words", s.requireAdmin(s.handleAdminImportWords))
	api.HandleFunc("POST /admin/imports/{id}/publish", s.requireAdmin(s.handleAdminImportPublish))
	api.HandleFunc("POST /admin/imports/{id}/unpublish", s.requireAdmin(s.handleAdminImportUnpublish))
	api.HandleFunc("DELETE /admin/imports/{id}", s.requireAdmin(s.handleAdminImportDelete))

	api.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, codeNotFound, "接口不存在")
	})

	root := http.NewServeMux()
	root.HandleFunc("GET /healthz", s.handleHealthz)
	root.Handle("/api/v1/", http.StripPrefix("/api/v1", api))
	root.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/admin/", http.StatusFound)
	})
	root.HandleFunc("GET /admin", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/admin/", http.StatusFound)
	})
	// Both patterns carry a method and a more specific path so they do not
	// conflict with each other (a method-less "/admin/assets/" subtree would
	// conflict with "GET /admin/").
	root.HandleFunc("GET /admin/{$}", s.handleAdminIndex)
	root.Handle("GET /admin/assets/{path...}", s.adminAssetsHandler())
	root.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, codeNotFound, "接口不存在")
	})
	return root
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, struct {
		Status  string `json:"status"`
		Version string `json:"version"`
		Time    string `json:"time"`
	}{Status: "ok", Version: s.version, Time: model.Now()})
}

func (s *Server) handleVersion(w http.ResponseWriter, r *http.Request) {
	contentVersion, _ := s.contentVersions(r.Context())
	writeJSON(w, http.StatusOK, struct {
		Version        string `json:"version"`
		Commit         string `json:"commit"`
		BuiltAt        string `json:"builtAt"`
		ContentVersion string `json:"contentVersion"`
	}{
		Version:        s.version,
		Commit:         s.commit,
		BuiltAt:        s.builtAt,
		ContentVersion: contentVersion,
	})
}

// contentVersions returns the content version and grammar version recorded in
// content_meta. grammar_version falls back to content_version when absent.
func (s *Server) contentVersions(ctx context.Context) (contentVersion, grammarVersion string) {
	if v, err := s.store.GetContentMeta(ctx, "content_version"); err == nil {
		contentVersion = v
	}
	if v, err := s.store.GetContentMeta(ctx, "grammar_version"); err == nil && v != "" {
		grammarVersion = v
	}
	if grammarVersion == "" {
		grammarVersion = contentVersion
	}
	return contentVersion, grammarVersion
}

// currentUser loads the authenticated user from the context user id.
func (s *Server) currentUser(r *http.Request) (model.User, error) {
	if u, ok := userFromContext(r.Context()); ok {
		return u, nil
	}
	userID, ok := userIDFrom(r)
	if !ok {
		return model.User{}, errUnauthorized
	}
	user, err := s.store.GetUserByID(r.Context(), userID)
	if errors.Is(err, store.ErrNotFound) {
		return model.User{}, errUnauthorized
	}
	return user, err
}

// writeUserError maps user-loading failures to 401 or 500.
func (s *Server) writeUserError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, errUnauthorized) {
		writeError(w, http.StatusUnauthorized, codeUnauthorized, "缺少或无效的访问令牌")
		return
	}
	s.internalError(w, r, err)
}

// internalError logs the underlying error and returns a generic 500.
func (s *Server) internalError(w http.ResponseWriter, r *http.Request, err error) {
	s.log.Error("internal error", "method", r.Method, "path", r.URL.Path, "error", err.Error())
	writeError(w, http.StatusInternalServerError, codeInternal, "服务器内部错误")
}

// badRequest writes a 400 BAD_REQUEST response.
func (s *Server) badRequest(w http.ResponseWriter, message string) {
	writeError(w, http.StatusBadRequest, codeBadRequest, message)
}

// decodeBody decodes the JSON body, writing a 400 response on failure. It
// returns false when the handler should stop.
func (s *Server) decodeBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := decodeJSON(r, dst); err != nil {
		if isBodyTooLarge(err) {
			s.badRequest(w, "请求体过大")
			return false
		}
		s.badRequest(w, "请求体格式错误")
		return false
	}
	return true
}

// parseLimit parses the limit query parameter. It defaults to def, clamps to
// max, and rejects non-numeric or non-positive values.
func parseLimit(raw string, def, max int) (int, error) {
	if raw == "" {
		return def, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 {
		return 0, errors.New("limit must be a positive integer")
	}
	if n > max {
		n = max
	}
	return n, nil
}

// parseSince parses an RFC3339 timestamp and normalizes it to UTC RFC3339.
func parseSince(raw string) (*string, error) {
	if raw == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return nil, errors.New("since must be an RFC3339 timestamp")
	}
	normalized := model.FormatTime(t)
	return &normalized, nil
}

// parseDate validates a YYYY-MM-DD calendar date.
func parseDate(raw string) (string, error) {
	t, err := time.Parse(model.DateLayout, raw)
	if err != nil || t.Format(model.DateLayout) != raw {
		return "", errors.New("date must be YYYY-MM-DD")
	}
	return raw, nil
}

// parseID parses a positive integer path parameter.
func parseID(raw string) (int64, error) {
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("invalid id")
	}
	return id, nil
}

// encodeIDCursor encodes the content-style cursor {"id":N}.
func encodeIDCursor(id int64) string {
	b, err := json.Marshal(struct {
		ID int64 `json:"id"`
	}{ID: id})
	if err != nil {
		return ""
	}
	return base64.URLEncoding.EncodeToString(b)
}

// decodeIDCursor decodes a content-style cursor. It accepts padded and
// unpadded base64url.
func decodeIDCursor(raw string) (int64, error) {
	b, err := base64.URLEncoding.DecodeString(raw)
	if err != nil {
		b, err = base64.RawURLEncoding.DecodeString(raw)
		if err != nil {
			return 0, errors.New("invalid cursor")
		}
	}
	var c struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return 0, errors.New("invalid cursor")
	}
	if c.ID < 0 {
		return 0, errors.New("invalid cursor")
	}
	return c.ID, nil
}

// encodeSyncCursor encodes the sync-style cursor {"updatedAt":..., "id":N}.
func encodeSyncCursor(updatedAt string, id int64) string {
	b, err := json.Marshal(struct {
		UpdatedAt string `json:"updatedAt"`
		ID        int64  `json:"id"`
	}{UpdatedAt: updatedAt, ID: id})
	if err != nil {
		return ""
	}
	return base64.URLEncoding.EncodeToString(b)
}

// decodeSyncCursor decodes a sync-style cursor.
func decodeSyncCursor(raw string) (*store.Cursor, error) {
	b, err := base64.URLEncoding.DecodeString(raw)
	if err != nil {
		b, err = base64.RawURLEncoding.DecodeString(raw)
		if err != nil {
			return nil, errors.New("invalid cursor")
		}
	}
	var c struct {
		UpdatedAt string `json:"updatedAt"`
		ID        int64  `json:"id"`
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, errors.New("invalid cursor")
	}
	if c.UpdatedAt == "" || c.ID < 0 {
		return nil, errors.New("invalid cursor")
	}
	if _, err := time.Parse(time.RFC3339, c.UpdatedAt); err != nil {
		return nil, errors.New("invalid cursor")
	}
	return &store.Cursor{UpdatedAt: c.UpdatedAt, ID: c.ID}, nil
}

// trimmedQuery returns the trimmed value of a query parameter.
func trimmedQuery(r *http.Request, key string) string {
	return strings.TrimSpace(r.URL.Query().Get(key))
}
