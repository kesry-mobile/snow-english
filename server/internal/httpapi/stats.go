package httpapi

import (
	"net/http"
	"sort"
	"time"

	"github.com/kesry-mobile/snow-english/server/internal/model"
)

// computeStreaks derives the current and longest check-in streaks from a list
// of YYYY-MM-DD dates (in any order, duplicates allowed).
//
// The current streak counts consecutive days ending today, or ending yesterday
// when today has no check-in yet (so a streak is not lost before the day is
// over). Dates in the future are ignored. The longest streak is the longest
// run of consecutive dates up to today.
//
// Check-in dates are the client's local calendar dates, so "today" is the
// calendar date of now in the zone of the given time (see clientNow), not the
// UTC date.
func computeStreaks(dates []string, now time.Time) (current, longest int) {
	if len(dates) == 0 {
		return 0, 0
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	set := make(map[string]struct{}, len(dates))
	parsed := make([]time.Time, 0, len(dates))
	for _, d := range dates {
		t, err := time.Parse(model.DateLayout, d)
		if err != nil {
			continue
		}
		t = t.UTC()
		if t.After(today) {
			continue
		}
		key := t.Format(model.DateLayout)
		if _, dup := set[key]; dup {
			continue
		}
		set[key] = struct{}{}
		parsed = append(parsed, t)
	}
	if len(set) == 0 {
		return 0, 0
	}

	start := today
	if _, ok := set[start.Format(model.DateLayout)]; !ok {
		start = today.AddDate(0, 0, -1)
	}
	if _, ok := set[start.Format(model.DateLayout)]; ok {
		for d := start; ; d = d.AddDate(0, 0, -1) {
			if _, ok := set[d.Format(model.DateLayout)]; !ok {
				break
			}
			current++
		}
	}

	sort.Slice(parsed, func(i, j int) bool { return parsed[i].Before(parsed[j]) })
	run := 0
	var prev time.Time
	for _, t := range parsed {
		if !prev.IsZero() && t.Equal(prev.AddDate(0, 0, 1)) {
			run++
		} else {
			run = 1
		}
		if run > longest {
			longest = run
		}
		prev = t
	}
	return current, longest
}

func (s *Server) handleStatsSummary(w http.ResponseWriter, r *http.Request) {
	user, err := s.currentUser(r)
	if err != nil {
		s.writeUserError(w, r, err)
		return
	}
	ctx := r.Context()
	// "Today" and the last-7-days window follow the client's calendar (see
	// X-Timezone-Offset); timestamps compared against stored values stay UTC.
	now := clientNow(r)
	today := now.Format(model.DateLayout)

	dates, err := s.store.CheckinDates(ctx, user.ID)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	current, longest := computeStreaks(dates, now)

	counts, err := s.store.CountProgress(ctx, user.ID, model.FormatTime(now))
	if err != nil {
		s.internalError(w, r, err)
		return
	}

	from := now.AddDate(0, 0, -6).Format(model.DateLayout)
	checkins, err := s.store.ListCheckins(ctx, user.ID, &from, &today)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	byDate := make(map[string]model.Checkin, len(checkins))
	for _, c := range checkins {
		c.GoalMet = c.GoalMetFor(user.DailyGoal)
		byDate[c.Date] = c
	}
	last7 := make([]model.DayStats, 0, 7)
	for i := 6; i >= 0; i-- {
		d := now.AddDate(0, 0, -i).Format(model.DateLayout)
		c := byDate[d]
		last7 = append(last7, model.DayStats{
			Date:        d,
			Learned:     c.LearnedCount,
			Reviewed:    c.ReviewedCount,
			Correct:     c.CorrectCount,
			Wrong:       c.WrongCount,
			DurationSec: c.DurationSec,
			GoalMet:     c.GoalMet,
		})
	}
	t := last7[len(last7)-1]
	summary := model.StatsSummary{
		Streak:        current,
		LongestStreak: longest,
		TotalLearned:  counts.Total,
		MasteredCount: counts.Mastered,
		Today: model.TodayStats{
			Learned:     t.Learned,
			Reviewed:    t.Reviewed,
			Correct:     t.Correct,
			Wrong:       t.Wrong,
			DurationSec: t.DurationSec,
			GoalMet:     t.GoalMet,
		},
		Last7Days: last7,
	}
	writeJSON(w, http.StatusOK, summary)
}
