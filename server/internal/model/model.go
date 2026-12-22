// Package model defines the domain types shared by the store, seed and HTTP
// layers. JSON tags mirror docs/api.md so responses are encoded exactly as the
// contract specifies.
package model

import "time"

const (
	// DefaultDailyGoal is the daily goal assigned to new users.
	DefaultDailyGoal = 20
	// MinDailyGoal and MaxDailyGoal bound the value accepted by PATCH /me.
	MinDailyGoal = 5
	MaxDailyGoal = 500
)

// TimeLayout is the canonical timestamp layout: UTC RFC3339 without fractional
// seconds. All timestamps are stored in SQLite as TEXT in this layout, which
// makes lexicographic comparisons equivalent to chronological comparisons.
const TimeLayout = time.RFC3339

// DateLayout is the layout used for check-in dates (YYYY-MM-DD).
const DateLayout = "2006-01-02"

// Now returns the current UTC time in the canonical storage layout.
func Now() string { return time.Now().UTC().Format(TimeLayout) }

// FormatTime renders t in the canonical storage layout (UTC RFC3339).
func FormatTime(t time.Time) string { return t.UTC().Format(TimeLayout) }

// ParseTime parses a canonical timestamp.
func ParseTime(s string) (time.Time, error) { return time.Parse(TimeLayout, s) }

// Today returns the current UTC date as YYYY-MM-DD.
func Today() string { return time.Now().UTC().Format(DateLayout) }

// Date formats t as a UTC calendar date (YYYY-MM-DD).
func Date(t time.Time) string { return t.UTC().Format(DateLayout) }

// User is an account. PasswordHash and UpdatedAt are never serialized.
type User struct {
	ID           int64  `json:"id"`
	Username     string `json:"username"`
	PasswordHash string `json:"-"`
	DisplayName  string `json:"displayName"`
	DailyGoal    int    `json:"dailyGoal"`
	CreatedAt    string `json:"createdAt"`
	UpdatedAt    string `json:"-"`
}

// Definition is one sense of a word.
type Definition struct {
	Pos       string `json:"pos"`
	Meaning   string `json:"meaning"`
	Example   string `json:"example"`
	ExampleZh string `json:"exampleZh"`
}

// Phrase is a fixed expression attached to a word.
type Phrase struct {
	Phrase  string `json:"phrase"`
	Meaning string `json:"meaning"`
}

// Word is a vocabulary entry belonging to a word pack.
type Word struct {
	ID           int64        `json:"id"`
	PackCode     string       `json:"packCode"`
	Headword     string       `json:"headword"`
	PhoneticUk   string       `json:"phoneticUk"`
	PhoneticUs   string       `json:"phoneticUs"`
	PartOfSpeech string       `json:"partOfSpeech"`
	Definitions  []Definition `json:"definitions"`
	Phrases      []Phrase     `json:"phrases"`
	Tags         []string     `json:"tags"`
	Difficulty   int          `json:"difficulty"`
	AudioURL     string       `json:"audioUrl"`
	Version      string       `json:"version"`
	UpdatedAt    string       `json:"updatedAt"`
}

// WordPack is a themed vocabulary pack. SortOrder is used internally for
// ordering and is not part of the API representation.
type WordPack struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Level       string `json:"level"`
	WordCount   int    `json:"wordCount"`
	Version     string `json:"version"`
	SortOrder   int    `json:"-"`
	UpdatedAt   string `json:"updatedAt"`
}

// GrammarSection is a titled block of a grammar point.
type GrammarSection struct {
	Heading string `json:"heading"`
	Body    string `json:"body"`
}

// GrammarExample is a bilingual example sentence.
type GrammarExample struct {
	En string `json:"en"`
	Zh string `json:"zh"`
}

// GrammarSummary is the list representation of a grammar point.
type GrammarSummary struct {
	ID        int64  `json:"id"`
	Level     string `json:"level"`
	Title     string `json:"title"`
	Summary   string `json:"summary"`
	UpdatedAt string `json:"updatedAt"`
}

// GrammarPoint is the full representation of a grammar point.
type GrammarPoint struct {
	ID        int64            `json:"id"`
	Level     string           `json:"level"`
	Title     string           `json:"title"`
	Summary   string           `json:"summary"`
	Sections  []GrammarSection `json:"sections"`
	Examples  []GrammarExample `json:"examples"`
	Tips      []string         `json:"tips"`
	SortOrder int              `json:"-"`
	Version   string           `json:"-"`
	UpdatedAt string           `json:"updatedAt"`
}

// WordbookItem is a saved word collected from the browser extension or app.
type WordbookItem struct {
	ID          int64  `json:"id"`
	ClientID    string `json:"clientId"`
	Word        string `json:"word"`
	Translation string `json:"translation"`
	Phonetic    string `json:"phonetic"`
	Context     string `json:"context"`
	SourceURL   string `json:"sourceUrl"`
	Source      string `json:"source"`
	Status      string `json:"status"`
	CreatedAt   string `json:"createdAt"`
	UpdatedAt   string `json:"updatedAt"`
}

// WordbookInput is one entry of a POST /wordbook/sync request.
type WordbookInput struct {
	ClientID    string `json:"clientId"`
	Word        string `json:"word"`
	Translation string `json:"translation"`
	Phonetic    string `json:"phonetic"`
	Context     string `json:"context"`
	SourceURL   string `json:"sourceUrl"`
	Source      string `json:"source"`
	CapturedAt  string `json:"capturedAt"`
}

// WordbookSyncResult reports the outcome for a single synced item.
type WordbookSyncResult struct {
	ClientID string `json:"clientId"`
	ID       int64  `json:"id"`
	Status   string `json:"status"`
}

// Progress is a user's SRS state for one word.
type Progress struct {
	WordID         int64   `json:"wordId"`
	State          string  `json:"state"`
	DueAt          string  `json:"dueAt"`
	IntervalDays   float64 `json:"intervalDays"`
	Ease           float64 `json:"ease"`
	Repetitions    int     `json:"repetitions"`
	Lapses         int     `json:"lapses"`
	LastReviewedAt *string `json:"lastReviewedAt"`
	UpdatedAt      string  `json:"updatedAt"`
}

// ProgressInput is one entry of a POST /progress/sync request.
type ProgressInput struct {
	WordID         int64   `json:"wordId"`
	State          string  `json:"state"`
	DueAt          string  `json:"dueAt"`
	IntervalDays   float64 `json:"intervalDays"`
	Ease           float64 `json:"ease"`
	Repetitions    int     `json:"repetitions"`
	Lapses         int     `json:"lapses"`
	LastReviewedAt *string `json:"lastReviewedAt"`
}

// Checkin is a daily training record. GoalMet is derived from the user's
// current daily goal and is not persisted.
type Checkin struct {
	Date          string `json:"date"`
	LearnedCount  int    `json:"learnedCount"`
	ReviewedCount int    `json:"reviewedCount"`
	CorrectCount  int    `json:"correctCount"`
	WrongCount    int    `json:"wrongCount"`
	DurationSec   int    `json:"durationSec"`
	GoalMet       bool   `json:"goalMet"`
}

// CheckinInput is the payload of POST /checkins.
type CheckinInput struct {
	Date          string `json:"date"`
	LearnedCount  int    `json:"learnedCount"`
	ReviewedCount int    `json:"reviewedCount"`
	CorrectCount  int    `json:"correctCount"`
	WrongCount    int    `json:"wrongCount"`
	DurationSec   int    `json:"durationSec"`
}

// GoalMetFor reports whether the check-in satisfies the given daily goal.
func (c Checkin) GoalMetFor(dailyGoal int) bool {
	return c.LearnedCount+c.ReviewedCount >= dailyGoal
}

// TodayStats is the "today" block of the stats summary.
type TodayStats struct {
	Learned     int  `json:"learned"`
	Reviewed    int  `json:"reviewed"`
	Correct     int  `json:"correct"`
	Wrong       int  `json:"wrong"`
	DurationSec int  `json:"durationSec"`
	GoalMet     bool `json:"goalMet"`
}

// DayStats is one entry of the "last7Days" trend.
type DayStats struct {
	Date        string `json:"date"`
	Learned     int    `json:"learned"`
	Reviewed    int    `json:"reviewed"`
	Correct     int    `json:"correct"`
	Wrong       int    `json:"wrong"`
	DurationSec int    `json:"durationSec"`
	GoalMet     bool   `json:"goalMet"`
}

// StatsSummary is the response of GET /stats/summary.
type StatsSummary struct {
	Streak        int        `json:"streak"`
	LongestStreak int        `json:"longestStreak"`
	TotalLearned  int        `json:"totalLearned"`
	MasteredCount int        `json:"masteredCount"`
	Today         TodayStats `json:"today"`
	Last7Days     []DayStats `json:"last7Days"`
}
