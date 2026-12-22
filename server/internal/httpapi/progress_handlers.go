package httpapi

import (
	"fmt"
	"math"
	"net/http"
	"time"

	"github.com/kesry-mobile/snow-english/server/internal/model"
	"github.com/kesry-mobile/snow-english/server/internal/store"
)

const (
	maxProgressBatch = 500
	defaultEase      = 2.5
)

func validProgressState(state string) bool {
	switch state {
	case "new", "learning", "review", "relearning", "mastered":
		return true
	}
	return false
}

type progressSyncRequest struct {
	Items []model.ProgressInput `json:"items"`
}

type progressSyncResponse struct {
	Accepted  int    `json:"accepted"`
	UpdatedAt string `json:"updatedAt"`
}

type progressListResponse struct {
	Items      []model.Progress `json:"items"`
	NextCursor string           `json:"nextCursor"`
}

func (s *Server) handleProgressSync(w http.ResponseWriter, r *http.Request) {
	user, err := s.currentUser(r)
	if err != nil {
		s.writeUserError(w, r, err)
		return
	}
	var req progressSyncRequest
	if !s.decodeBody(w, r, &req) {
		return
	}
	if len(req.Items) > maxProgressBatch {
		s.badRequest(w, "单次最多同步 500 条")
		return
	}
	items := make([]model.ProgressInput, 0, len(req.Items))
	for i, in := range req.Items {
		n := i + 1
		if in.WordID <= 0 {
			s.badRequest(w, fmt.Sprintf("第 %d 条缺少有效的 wordId", n))
			return
		}
		if !validProgressState(in.State) {
			s.badRequest(w, fmt.Sprintf("第 %d 条 state 无效", n))
			return
		}
		if in.DueAt == "" {
			s.badRequest(w, fmt.Sprintf("第 %d 条缺少 dueAt", n))
			return
		}
		dueAt, err := time.Parse(time.RFC3339, in.DueAt)
		if err != nil {
			s.badRequest(w, fmt.Sprintf("第 %d 条 dueAt 需为 RFC3339 时间", n))
			return
		}
		in.DueAt = model.FormatTime(dueAt)
		if math.IsNaN(in.IntervalDays) || math.IsInf(in.IntervalDays, 0) || in.IntervalDays < 0 {
			s.badRequest(w, fmt.Sprintf("第 %d 条 intervalDays 无效", n))
			return
		}
		if math.IsNaN(in.Ease) || math.IsInf(in.Ease, 0) || in.Ease < 0 {
			s.badRequest(w, fmt.Sprintf("第 %d 条 ease 无效", n))
			return
		}
		if in.Ease == 0 {
			in.Ease = defaultEase
		}
		if in.Repetitions < 0 || in.Lapses < 0 {
			s.badRequest(w, fmt.Sprintf("第 %d 条 repetitions/lapses 不能为负数", n))
			return
		}
		if in.LastReviewedAt != nil {
			if *in.LastReviewedAt == "" {
				in.LastReviewedAt = nil
			} else {
				last, err := time.Parse(time.RFC3339, *in.LastReviewedAt)
				if err != nil {
					s.badRequest(w, fmt.Sprintf("第 %d 条 lastReviewedAt 需为 RFC3339 时间", n))
					return
				}
				normalized := model.FormatTime(last)
				in.LastReviewedAt = &normalized
			}
		}
		if in.SnoozedUntil != nil {
			if *in.SnoozedUntil == "" {
				in.SnoozedUntil = nil
			} else {
				snoozed, err := time.Parse(time.RFC3339, *in.SnoozedUntil)
				if err != nil {
					s.badRequest(w, fmt.Sprintf("第 %d 条 snoozedUntil 需为 RFC3339 时间", n))
					return
				}
				normalized := model.FormatTime(snoozed)
				in.SnoozedUntil = &normalized
			}
		}
		items = append(items, in)
	}
	now := model.Now()
	accepted, err := s.store.SyncProgress(r.Context(), user.ID, items, now)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, progressSyncResponse{Accepted: accepted, UpdatedAt: now})
}

func (s *Server) handleProgressList(w http.ResponseWriter, r *http.Request) {
	userID, ok := userIDFrom(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, codeUnauthorized, "缺少或无效的访问令牌")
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
	items, hasMore, err := s.store.ListProgress(r.Context(), userID, since, cursor, limit)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	nextCursor := ""
	if hasMore && len(items) > 0 {
		last := items[len(items)-1]
		nextCursor = encodeSyncCursor(last.UpdatedAt, last.WordID)
	}
	writeJSON(w, http.StatusOK, progressListResponse{Items: items, NextCursor: nextCursor})
}
