package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kesry-mobile/snow-english/server/internal/model"
	"github.com/kesry-mobile/snow-english/server/internal/store"
)

const (
	maxWordbookBatch = 100
	maxWordRunes     = 200
)

func validWordbookStatus(status string) bool {
	switch status {
	case "new", "learning", "mastered":
		return true
	}
	return false
}

type wordbookSyncRequest struct {
	Items []model.WordbookInput `json:"items"`
}

type wordbookSyncResponse struct {
	Accepted   int                        `json:"accepted"`
	Duplicates int                        `json:"duplicates"`
	Items      []model.WordbookSyncResult `json:"items"`
}

type wordbookListResponse struct {
	Items      []model.WordbookItem `json:"items"`
	NextCursor string               `json:"nextCursor"`
}

type wordbookPatchRequest struct {
	Status *string `json:"status"`
	// SnoozedUntil is either an RFC3339 string or null; a missing field leaves
	// the stored value untouched while null clears it.
	SnoozedUntil json.RawMessage `json:"snoozedUntil"`
}

func (s *Server) handleWordbookSync(w http.ResponseWriter, r *http.Request) {
	user, err := s.currentUser(r)
	if err != nil {
		s.writeUserError(w, r, err)
		return
	}
	var req wordbookSyncRequest
	if !s.decodeBody(w, r, &req) {
		return
	}
	if len(req.Items) > maxWordbookBatch {
		s.badRequest(w, "单次最多同步 100 条")
		return
	}
	items := make([]model.WordbookInput, 0, len(req.Items))
	for i, in := range req.Items {
		in.ClientID = strings.TrimSpace(in.ClientID)
		in.Word = strings.TrimSpace(in.Word)
		if in.ClientID == "" || len(in.ClientID) > 128 {
			s.badRequest(w, fmt.Sprintf("第 %d 条缺少有效的 clientId", i+1))
			return
		}
		if in.Word == "" || utf8.RuneCountInString(in.Word) > maxWordRunes {
			s.badRequest(w, fmt.Sprintf("第 %d 条缺少有效的 word（不超过 200 字符）", i+1))
			return
		}
		if utf8.RuneCountInString(in.Translation) > 2000 ||
			utf8.RuneCountInString(in.Phonetic) > 200 ||
			utf8.RuneCountInString(in.Context) > 5000 ||
			len(in.SourceURL) > 2048 {
			s.badRequest(w, fmt.Sprintf("第 %d 条字段过长", i+1))
			return
		}
		if in.Source == "" {
			in.Source = "extension"
		}
		if in.Source != "extension" && in.Source != "app" {
			s.badRequest(w, fmt.Sprintf("第 %d 条 source 只能是 extension 或 app", i+1))
			return
		}
		items = append(items, in)
	}
	accepted, duplicates, results, err := s.store.SyncWordbook(r.Context(), user.ID, items, model.Now())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if results == nil {
		results = []model.WordbookSyncResult{}
	}
	writeJSON(w, http.StatusOK, wordbookSyncResponse{Accepted: accepted, Duplicates: duplicates, Items: results})
}

func (s *Server) handleWordbookList(w http.ResponseWriter, r *http.Request) {
	userID, ok := userIDFrom(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, codeUnauthorized, "缺少或无效的访问令牌")
		return
	}
	status := trimmedQuery(r, "status")
	if status != "" && !validWordbookStatus(status) {
		s.badRequest(w, "无效的 status")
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
	var cursor *store.Cursor
	if raw := trimmedQuery(r, "cursor"); raw != "" {
		cursor, err = decodeSyncCursor(raw)
		if err != nil {
			s.badRequest(w, "无效的 cursor")
			return
		}
	}
	items, hasMore, err := s.store.ListWordbook(r.Context(), userID, status, since, cursor, limit)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	nextCursor := ""
	if hasMore && len(items) > 0 {
		last := items[len(items)-1]
		nextCursor = encodeSyncCursor(last.UpdatedAt, last.ID)
	}
	writeJSON(w, http.StatusOK, wordbookListResponse{Items: items, NextCursor: nextCursor})
}

func (s *Server) handleWordbookPatch(w http.ResponseWriter, r *http.Request) {
	userID, ok := userIDFrom(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, codeUnauthorized, "缺少或无效的访问令牌")
		return
	}
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		s.badRequest(w, "无效的单词本条目 ID")
		return
	}
	var req wordbookPatchRequest
	if !s.decodeBody(w, r, &req) {
		return
	}
	upd := store.WordbookUpdate{}
	if req.Status != nil {
		if !validWordbookStatus(*req.Status) {
			s.badRequest(w, "status 只能是 new、learning 或 mastered")
			return
		}
		upd.Status = req.Status
	}
	if len(req.SnoozedUntil) > 0 {
		upd.SnoozedUntilSet = true
		if raw := strings.TrimSpace(string(req.SnoozedUntil)); raw != "null" {
			var value string
			if err := json.Unmarshal(req.SnoozedUntil, &value); err != nil {
				s.badRequest(w, "snoozedUntil 需为 RFC3339 时间或 null")
				return
			}
			value = strings.TrimSpace(value)
			if value != "" {
				parsed, err := time.Parse(time.RFC3339, value)
				if err != nil {
					s.badRequest(w, "snoozedUntil 需为 RFC3339 时间或 null")
					return
				}
				normalized := model.FormatTime(parsed)
				upd.SnoozedUntil = &normalized
			}
		}
	}
	if upd.Status == nil && !upd.SnoozedUntilSet {
		s.badRequest(w, "缺少可更新的字段")
		return
	}
	item, err := s.store.UpdateWordbook(r.Context(), userID, id, upd, model.Now())
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, "单词本条目不存在")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}
