package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/kesry-mobile/snow-english/server/internal/model"
	"github.com/kesry-mobile/snow-english/server/internal/store"
)

const (
	defaultContentLimit = 200
	maxWordLimit        = 500
	maxGrammarLimit     = 200
)

type manifestResponse struct {
	Packs          []model.WordPack `json:"packs"`
	GrammarVersion string           `json:"grammarVersion"`
	GrammarCount   int              `json:"grammarCount"`
	ContentVersion string           `json:"contentVersion"`
	ServerVersion  string           `json:"serverVersion"`
}

type wordsResponse struct {
	Items      []model.Word `json:"items"`
	NextCursor string       `json:"nextCursor"`
	Version    string       `json:"version"`
}

type grammarListResponse struct {
	Items      []model.GrammarSummary `json:"items"`
	NextCursor string                 `json:"nextCursor"`
	Version    string                 `json:"version"`
}

func (s *Server) handleManifest(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	packs, err := s.store.ListPacks(ctx)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	grammarCount, err := s.store.CountGrammar(ctx)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	contentVersion, grammarVersion := s.contentVersions(ctx)
	writeJSON(w, http.StatusOK, manifestResponse{
		Packs:          packs,
		GrammarVersion: grammarVersion,
		GrammarCount:   grammarCount,
		ContentVersion: contentVersion,
		ServerVersion:  s.version,
	})
}

func (s *Server) handlePackWords(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	code := strings.TrimSpace(r.PathValue("code"))
	if code == "" {
		s.badRequest(w, "缺少词库包代码")
		return
	}
	limit, err := parseLimit(trimmedQuery(r, "limit"), defaultContentLimit, maxWordLimit)
	if err != nil {
		s.badRequest(w, err.Error())
		return
	}
	since, err := parseSince(trimmedQuery(r, "since"))
	if err != nil {
		s.badRequest(w, err.Error())
		return
	}
	var afterID int64
	if raw := trimmedQuery(r, "cursor"); raw != "" {
		afterID, err = decodeIDCursor(raw)
		if err != nil {
			s.badRequest(w, "无效的 cursor")
			return
		}
	}
	pack, err := s.store.GetPack(ctx, code)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, "词库包不存在")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	// Hidden packs (draft knowledge imports) are not downloadable until they
	// are published.
	if !pack.Visible {
		writeError(w, http.StatusNotFound, codeNotFound, "词库包不存在")
		return
	}
	words, hasMore, err := s.store.ListWords(ctx, code, since, afterID, limit)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	nextCursor := ""
	if hasMore && len(words) > 0 {
		nextCursor = encodeIDCursor(words[len(words)-1].ID)
	}
	// Report the pack's own version so clients compare it against the version
	// of the pack they downloaded (seed packs share the global content
	// version; imported packs use their import timestamp).
	writeJSON(w, http.StatusOK, wordsResponse{Items: words, NextCursor: nextCursor, Version: pack.Version})
}

func (s *Server) handleWord(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		s.badRequest(w, "无效的单词 ID")
		return
	}
	word, err := s.store.GetWord(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, "单词不存在")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, word)
}

func validGrammarLevel(level string) bool {
	switch level {
	case "primary", "junior", "senior", "cet4":
		return true
	}
	return false
}

func (s *Server) handleGrammarList(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	level := trimmedQuery(r, "level")
	if level != "" && !validGrammarLevel(level) {
		s.badRequest(w, "无效的 level")
		return
	}
	limit, err := parseLimit(trimmedQuery(r, "limit"), defaultContentLimit, maxGrammarLimit)
	if err != nil {
		s.badRequest(w, err.Error())
		return
	}
	since, err := parseSince(trimmedQuery(r, "since"))
	if err != nil {
		s.badRequest(w, err.Error())
		return
	}
	var afterID int64
	if raw := trimmedQuery(r, "cursor"); raw != "" {
		afterID, err = decodeIDCursor(raw)
		if err != nil {
			s.badRequest(w, "无效的 cursor")
			return
		}
	}
	items, hasMore, err := s.store.ListGrammar(ctx, level, since, afterID, limit)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	nextCursor := ""
	if hasMore && len(items) > 0 {
		nextCursor = encodeIDCursor(items[len(items)-1].ID)
	}
	_, grammarVersion := s.contentVersions(ctx)
	writeJSON(w, http.StatusOK, grammarListResponse{Items: items, NextCursor: nextCursor, Version: grammarVersion})
}

func (s *Server) handleGrammarDetail(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		s.badRequest(w, "无效的语法点 ID")
		return
	}
	point, err := s.store.GetGrammar(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, "语法点不存在")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, point)
}
