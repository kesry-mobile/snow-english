package httpapi

import (
	"net/http"
	"time"

	"github.com/kesry-mobile/snow-english/server/internal/model"
)

const maxCheckinCount = 1_000_000

type checkinUpsertResponse struct {
	Checkin model.Checkin `json:"checkin"`
	Streak  int           `json:"streak"`
}

type checkinListResponse struct {
	Items  []model.Checkin `json:"items"`
	Streak int             `json:"streak"`
}

func (s *Server) handleCheckinUpsert(w http.ResponseWriter, r *http.Request) {
	user, err := s.currentUser(r)
	if err != nil {
		s.writeUserError(w, r, err)
		return
	}
	var req model.CheckinInput
	if !s.decodeBody(w, r, &req) {
		return
	}
	if _, err := parseDate(req.Date); err != nil {
		s.badRequest(w, "date 需为 YYYY-MM-DD")
		return
	}
	if req.LearnedCount < 0 || req.ReviewedCount < 0 || req.CorrectCount < 0 || req.WrongCount < 0 || req.DurationSec < 0 {
		s.badRequest(w, "训练数据不能为负数")
		return
	}
	if req.LearnedCount > maxCheckinCount || req.ReviewedCount > maxCheckinCount || req.CorrectCount > maxCheckinCount ||
		req.WrongCount > maxCheckinCount || req.DurationSec > 24*60*60 {
		s.badRequest(w, "训练数据超出范围")
		return
	}
	if err := s.store.UpsertCheckin(r.Context(), user.ID, req, model.Now()); err != nil {
		s.internalError(w, r, err)
		return
	}
	dates, err := s.store.CheckinDates(r.Context(), user.ID)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	streak, _ := computeStreaks(dates, time.Now().UTC())
	checkin := model.Checkin{
		Date:          req.Date,
		LearnedCount:  req.LearnedCount,
		ReviewedCount: req.ReviewedCount,
		CorrectCount:  req.CorrectCount,
		WrongCount:    req.WrongCount,
		DurationSec:   req.DurationSec,
		GoalMet:       model.Checkin{LearnedCount: req.LearnedCount, ReviewedCount: req.ReviewedCount}.GoalMetFor(user.DailyGoal),
	}
	writeJSON(w, http.StatusOK, checkinUpsertResponse{Checkin: checkin, Streak: streak})
}

func (s *Server) handleCheckinList(w http.ResponseWriter, r *http.Request) {
	user, err := s.currentUser(r)
	if err != nil {
		s.writeUserError(w, r, err)
		return
	}
	var from, to *string
	if raw := trimmedQuery(r, "from"); raw != "" {
		if _, err := parseDate(raw); err != nil {
			s.badRequest(w, "from 需为 YYYY-MM-DD")
			return
		}
		from = &raw
	}
	if raw := trimmedQuery(r, "to"); raw != "" {
		if _, err := parseDate(raw); err != nil {
			s.badRequest(w, "to 需为 YYYY-MM-DD")
			return
		}
		to = &raw
	}
	items, err := s.store.ListCheckins(r.Context(), user.ID, from, to)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	for i := range items {
		items[i].GoalMet = items[i].GoalMetFor(user.DailyGoal)
	}
	dates, err := s.store.CheckinDates(r.Context(), user.ID)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	streak, _ := computeStreaks(dates, time.Now().UTC())
	writeJSON(w, http.StatusOK, checkinListResponse{Items: items, Streak: streak})
}
