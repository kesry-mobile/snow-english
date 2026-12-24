package httpapi

import (
	"testing"
	"time"
)

func dateUTC(y int, m time.Month, d int) string {
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
}

func TestComputeStreaks(t *testing.T) {
	now := time.Date(2026, 12, 22, 10, 30, 0, 0, time.UTC)
	cases := []struct {
		name        string
		dates       []string
		wantCurrent int
		wantLongest int
	}{
		{"empty", nil, 0, 0},
		{"today only", []string{"2026-12-22"}, 1, 1},
		{"today and yesterday", []string{"2026-12-21", "2026-12-22"}, 2, 2},
		{"yesterday keeps the streak alive", []string{"2026-12-21"}, 1, 1},
		{"gap breaks current streak", []string{"2026-12-19", "2026-12-20", "2026-12-22"}, 1, 2},
		{"longest streak is in the past", []string{"2026-12-01", "2026-12-02", "2026-12-03", "2026-12-04", "2026-12-21", "2026-12-22"}, 2, 4},
		{"duplicates are ignored", []string{"2026-12-21", "2026-12-21", "2026-12-22"}, 2, 2},
		{"future dates are ignored", []string{"2026-12-23", "2026-12-24", "2026-12-22"}, 1, 1},
		{"old streak only", []string{"2026-12-01", "2026-12-02"}, 0, 2},
		{"invalid dates are ignored", []string{"not-a-date", "2026-12-22"}, 1, 1},
		{"unsorted input", []string{"2026-12-22", "2026-12-20", "2026-12-21"}, 3, 3},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			current, longest := computeStreaks(tc.dates, now)
			if current != tc.wantCurrent || longest != tc.wantLongest {
				t.Fatalf("computeStreaks(%v) = (%d, %d), want (%d, %d)", tc.dates, current, longest, tc.wantCurrent, tc.wantLongest)
			}
		})
	}
}

func TestComputeStreaksAcrossMonthAndYearBoundaries(t *testing.T) {
	now := time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC)
	dates := []string{
		dateUTC(2026, time.November, 30),
		dateUTC(2026, time.December, 1),
		dateUTC(2026, time.December, 2),
	}
	current, longest := computeStreaks(dates, now)
	if current != 3 || longest != 3 {
		t.Fatalf("month boundary streak = (%d, %d), want (3, 3)", current, longest)
	}

	newYear := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	dates = []string{dateUTC(2026, time.December, 30), dateUTC(2026, time.December, 31), dateUTC(2027, time.January, 1)}
	current, longest = computeStreaks(dates, newYear)
	if current != 3 || longest != 3 {
		t.Fatalf("year boundary streak = (%d, %d), want (3, 3)", current, longest)
	}
}

func TestComputeStreaksUsesUTCDay(t *testing.T) {
	// 2026-12-22T23:30:00Z is still 2026-12-22 in UTC.
	now := time.Date(2026, 12, 22, 23, 30, 0, 0, time.UTC)
	current, longest := computeStreaks([]string{"2026-12-22"}, now)
	if current != 1 || longest != 1 {
		t.Fatalf("streak = (%d, %d), want (1, 1)", current, longest)
	}
}

func TestComputeStreaksUsesCalendarDateOfNow(t *testing.T) {
	// 2026-12-22T20:30:00Z is 2026-12-23 04:30 in UTC+8: the local date is
	// one day ahead of the UTC date, and a check-in made for that local
	// date must count as today's.
	utc8 := time.FixedZone("UTC+8", 8*60*60)
	now := time.Date(2026, 12, 22, 20, 30, 0, 0, time.UTC).In(utc8)

	current, longest := computeStreaks([]string{"2026-12-23"}, now)
	if current != 1 || longest != 1 {
		t.Fatalf("UTC+8 streak = (%d, %d), want (1, 1): the local-date check-in must count", current, longest)
	}

	// Yesterday's local check-in extends the streak to two days.
	current, longest = computeStreaks([]string{"2026-12-22", "2026-12-23"}, now)
	if current != 2 || longest != 2 {
		t.Fatalf("UTC+8 streak = (%d, %d), want (2, 2)", current, longest)
	}

	// A gap before yesterday leaves the current streak at two days.
	current, longest = computeStreaks([]string{"2026-12-20", "2026-12-22", "2026-12-23"}, now)
	if current != 2 || longest != 2 {
		t.Fatalf("UTC+8 streak with a gap = (%d, %d), want (2, 2)", current, longest)
	}

	// Seen from UTC the same instant is still 2026-12-22, where the local
	// date's check-in lies in the future and must be ignored.
	current, longest = computeStreaks([]string{"2026-12-23"}, now.UTC())
	if current != 0 || longest != 0 {
		t.Fatalf("UTC streak = (%d, %d), want (0, 0)", current, longest)
	}

	// West of UTC the local date can lag behind: 2026-12-23T02:00:00Z is
	// still 2026-12-22 in UTC-8, so a 2026-12-22 check-in counts as today.
	utcMinus8 := time.FixedZone("UTC-8", -8*60*60)
	now = time.Date(2026, 12, 23, 2, 0, 0, 0, time.UTC).In(utcMinus8)
	current, longest = computeStreaks([]string{"2026-12-22"}, now)
	if current != 1 || longest != 1 {
		t.Fatalf("UTC-8 streak = (%d, %d), want (1, 1)", current, longest)
	}
}
