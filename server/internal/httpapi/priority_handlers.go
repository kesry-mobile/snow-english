package httpapi

import (
	"net/http"

	"github.com/kesry-mobile/snow-english/server/internal/model"
)

const (
	defaultPriorityLimit = 20
	maxPriorityLimit     = 50
)

// handlePriority returns the user's most repeated words and sentences
// (GET /api/v1/priority).
func (s *Server) handlePriority(w http.ResponseWriter, r *http.Request) {
	userID, ok := userIDFrom(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, codeUnauthorized, "缺少或无效的访问令牌")
		return
	}
	limit, err := parseLimit(trimmedQuery(r, "limit"), defaultPriorityLimit, maxPriorityLimit)
	if err != nil {
		s.badRequest(w, err.Error())
		return
	}
	words, sentences, err := s.store.Priority(r.Context(), userID, limit, model.Now())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if words == nil {
		words = []model.PriorityWord{}
	}
	if sentences == nil {
		sentences = []model.PrioritySentence{}
	}
	writeJSON(w, http.StatusOK, model.PriorityResponse{Words: words, Sentences: sentences})
}
