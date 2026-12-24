package httpapi

import (
	"net/http"
	"strconv"
	"strings"
	"time"
)

// timezoneHeader is the optional request header carrying the client's UTC
// offset in minutes east of UTC (for example "X-Timezone-Offset: 480" for
// UTC+8). Check-in dates are the client's local calendar dates, so "today"
// must be derived in the client's zone rather than in UTC: for a UTC+8 user
// checking in between 00:00 and 08:00 local time the UTC date is still the
// previous day, which used to hide the new check-in from the streak.
const timezoneHeader = "X-Timezone-Offset"

// Accepted X-Timezone-Offset range: UTC-12 to UTC+14.
const (
	minTimezoneOffset = -720
	maxTimezoneOffset = 840
)

// timezoneOffset returns the client's UTC offset in minutes from the
// X-Timezone-Offset header. A missing, malformed or out-of-range value falls
// back to 0 (UTC).
func timezoneOffset(r *http.Request) int {
	raw := strings.TrimSpace(r.Header.Get(timezoneHeader))
	if raw == "" {
		return 0
	}
	offset, err := strconv.Atoi(raw)
	if err != nil || offset < minTimezoneOffset || offset > maxTimezoneOffset {
		return 0
	}
	return offset
}

// clientNow returns the current time in the client's timezone (see
// timezoneOffset), so that calendar dates derived from it (today, yesterday,
// the last-7-days window) match the dates the client uses for its check-ins.
func clientNow(r *http.Request) time.Time {
	return time.Now().In(time.FixedZone("", timezoneOffset(r)*60))
}
