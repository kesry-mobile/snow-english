package httpapi

import (
	"errors"
	"net/http"

	"github.com/kesry-mobile/snow-english/server/internal/model"
	"github.com/kesry-mobile/snow-english/server/internal/store"
)

// handleKnowledgeList handles GET /api/v1/knowledge: it lists published
// imports ordered by published_at descending and id descending.
func (s *Server) handleKnowledgeList(w http.ResponseWriter, r *http.Request) {
	level := trimmedQuery(r, "level")
	if level != "" && !model.ValidKnowledgeLevel(level) {
		s.badRequest(w, "无效的 level")
		return
	}
	limit, err := adminLimit(r)
	if err != nil {
		s.badRequest(w, err.Error())
		return
	}
	var cursor *store.Cursor
	if raw := trimmedQuery(r, "cursor"); raw != "" {
		c, cerr := decodeSyncCursor(raw)
		if cerr != nil {
			s.badRequest(w, "无效的 cursor")
			return
		}
		cursor = c
	}
	items, hasMore, err := s.store.ListPublishedKnowledge(r.Context(), level, cursor, limit)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	nextCursor := ""
	if hasMore && len(items) > 0 {
		last := items[len(items)-1]
		nextCursor = encodeSyncCursor(last.PublishedAt, last.ID)
	}
	writeJSON(w, http.StatusOK, knowledgeListResponse{Items: items, NextCursor: nextCursor})
}

// handleKnowledgeSentences handles GET /api/v1/knowledge/{id}/sentences. Only
// published imports are accessible to regular users.
func (s *Server) handleKnowledgeSentences(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		s.badRequest(w, "无效的资料 ID")
		return
	}
	item, err := s.store.GetKnowledgeImport(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, "资料不存在")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if item.Status != model.KnowledgePublished {
		writeError(w, http.StatusNotFound, codeNotFound, "资料不存在")
		return
	}
	s.writeKnowledgeSentences(w, r, id)
}
