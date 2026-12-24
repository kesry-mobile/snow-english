// Package model defines the domain types shared by the store, seed and HTTP
// layers. JSON tags mirror docs/api.md so responses are encoded exactly as the
// contract specifies.
package model

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"
)

const (
	// DefaultDailyGoal is the daily goal assigned to new users.
	DefaultDailyGoal = 20
	// MinDailyGoal and MaxDailyGoal bound the value accepted by PATCH /me.
	MinDailyGoal = 5
	MaxDailyGoal = 500
)

// User roles.
const (
	RoleUser  = "user"
	RoleAdmin = "admin"
)

// User account statuses.
const (
	StatusActive   = "active"
	StatusPending  = "pending"
	StatusDisabled = "disabled"
)

// Registration modes stored in app_settings.
const (
	RegistrationOpen     = "open"
	RegistrationApproval = "approval"
	RegistrationClosed   = "closed"
)

// Content provenance markers (words.source / grammar_points.source).
const (
	SourceSeed  = "seed"
	SourceAdmin = "admin"
)

// ValidRole reports whether s is a known user role.
func ValidRole(s string) bool { return s == RoleUser || s == RoleAdmin }

// ValidUserStatus reports whether s is a known account status.
func ValidUserStatus(s string) bool {
	return s == StatusActive || s == StatusPending || s == StatusDisabled
}

// ValidRegistrationMode reports whether s is a known registration mode.
func ValidRegistrationMode(s string) bool {
	return s == RegistrationOpen || s == RegistrationApproval || s == RegistrationClosed
}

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

// textHashTrim is the set of leading/trailing punctuation removed before
// hashing a sentence's normalized text.
const textHashTrim = " .,!?;:。，！？；：、…\"'“”‘’()（）[]【】"

// TextHash returns the SHA-256 hex digest of a sentence's normalized text:
// lowercase, whitespace collapsed, and leading/trailing sentence punctuation
// removed. It is stored in sentences.text_hash so repeated sentences can be
// counted per user.
func TextHash(text string) string {
	normalized := strings.ToLower(strings.TrimSpace(text))
	normalized = strings.Join(strings.Fields(normalized), " ")
	normalized = strings.Trim(normalized, textHashTrim)
	sum := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(sum[:])
}

// User is an account. PasswordHash, TokenVersion and UpdatedAt are never
// serialized.
type User struct {
	ID           int64  `json:"id"`
	Username     string `json:"username"`
	PasswordHash string `json:"-"`
	DisplayName  string `json:"displayName"`
	Role         string `json:"role"`
	Status       string `json:"status"`
	DailyGoal    int    `json:"dailyGoal"`
	CreatedAt    string `json:"createdAt"`
	UpdatedAt    string `json:"-"`
	// TokenVersion is bumped whenever the password changes. A JWT is only
	// accepted while its "ver" claim equals this value, so tokens issued
	// before a password change stop working.
	TokenVersion int `json:"-"`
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
	// Source and Deleted are internal content-management columns. They are
	// never exposed by the public word endpoints (see AdminWord).
	Source  string `json:"-"`
	Deleted bool   `json:"-"`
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
	// Visible is false for imported knowledge packs until they are
	// published. It is an internal column and never serialized.
	Visible bool `json:"-"`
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
	// Source and Deleted are internal content-management columns.
	Source  string `json:"-"`
	Deleted bool   `json:"-"`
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
	// Frequency is the number of the user's sentences that contain the word.
	Frequency int `json:"frequency"`
	// SnoozedUntil is set while the user has marked the word as remembered;
	// the word is not pushed again before this time.
	SnoozedUntil *string `json:"snoozedUntil"`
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
	SnoozedUntil   *string `json:"snoozedUntil"`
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
	SnoozedUntil   *string `json:"snoozedUntil"`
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

// GrammarHit is one detected grammar point of a sentence.
type GrammarHit struct {
	Code        string `json:"code"`
	Label       string `json:"label"`
	Explanation string `json:"explanation"`
	Evidence    string `json:"evidence"`
}

// PassageSegment is one paragraph/block of a saved sentence or article.
type PassageSegment struct {
	Text        string `json:"text"`
	Translation string `json:"translation"`
}

// PassageInput is one entry of a POST /passages/sync request.
type PassageInput struct {
	ClientID     string           `json:"clientId"`
	Kind         string           `json:"kind"`
	Title        string           `json:"title"`
	SourceURL    string           `json:"sourceUrl"`
	Segments     []PassageSegment `json:"segments"`
	Text         string           `json:"text"`
	Translation  string           `json:"translation"`
	CollectWords *bool            `json:"collectWords"`
	CapturedAt   string           `json:"capturedAt"`
}

// SentenceDetail is a stored sentence with its analysis.
type SentenceDetail struct {
	ID             int64        `json:"id"`
	Text           string       `json:"text"`
	Translation    string       `json:"translation"`
	Grammar        []GrammarHit `json:"grammar"`
	Words          []string     `json:"words"`
	MatchedWordIDs []int64      `json:"matchedWordIds"`
}

// PassageSyncResult is the per-item result of POST /passages/sync.
type PassageSyncResult struct {
	ClientID       string           `json:"clientId"`
	ID             int64            `json:"id"`
	Status         string           `json:"status"`
	Kind           string           `json:"kind"`
	SentenceCount  int              `json:"sentenceCount"`
	WordCount      int              `json:"wordCount"`
	GrammarCount   int              `json:"grammarCount"`
	CollectedWords int              `json:"collectedWords"`
	Sentences      []SentenceDetail `json:"sentences"`
}

// PassageSummary is one entry of GET /passages.
type PassageSummary struct {
	ID            int64  `json:"id"`
	Kind          string `json:"kind"`
	Title         string `json:"title"`
	SourceURL     string `json:"sourceUrl"`
	Preview       string `json:"preview"`
	SentenceCount int    `json:"sentenceCount"`
	WordCount     int    `json:"wordCount"`
	GrammarCount  int    `json:"grammarCount"`
	CreatedAt     string `json:"createdAt"`
	UpdatedAt     string `json:"updatedAt"`
}

// PassageDetail is the full analysis returned by GET /passages/{id} and for
// duplicate items of POST /passages/sync.
type PassageDetail struct {
	ID            int64            `json:"id"`
	ClientID      string           `json:"clientId"`
	Kind          string           `json:"kind"`
	Title         string           `json:"title"`
	SourceURL     string           `json:"sourceUrl"`
	Translation   string           `json:"translation"`
	Preview       string           `json:"preview"`
	SentenceCount int              `json:"sentenceCount"`
	WordCount     int              `json:"wordCount"`
	GrammarCount  int              `json:"grammarCount"`
	CreatedAt     string           `json:"createdAt"`
	UpdatedAt     string           `json:"updatedAt"`
	Sentences     []SentenceDetail `json:"sentences"`
}

// ExampleItem is one entry of GET /examples.
type ExampleItem struct {
	SentenceID  int64        `json:"sentenceId"`
	PassageID   int64        `json:"passageId"`
	Text        string       `json:"text"`
	Translation string       `json:"translation"`
	Grammar     []GrammarHit `json:"grammar"`
	SourceURL   string       `json:"sourceUrl"`
	// Occurrences is the number of the user's sentences with the same
	// normalized text.
	Occurrences int    `json:"occurrences"`
	CreatedAt   string       `json:"createdAt"`
}

// AdminUserStats are the per-user counters shown in the admin user list.
type AdminUserStats struct {
	Wordbook int `json:"wordbook"`
	Passages int `json:"passages"`
	Checkins int `json:"checkins"`
}

// AdminUser is a user as seen by the admin API.
type AdminUser struct {
	ID          int64          `json:"id"`
	Username    string         `json:"username"`
	DisplayName string         `json:"displayName"`
	Role        string         `json:"role"`
	Status      string         `json:"status"`
	DailyGoal   int            `json:"dailyGoal"`
	CreatedAt   string         `json:"createdAt"`
	UpdatedAt   string         `json:"updatedAt"`
	Stats       AdminUserStats `json:"stats"`
}

// AdminUserCounts is the "users" block of the admin overview.
type AdminUserCounts struct {
	Total    int `json:"total"`
	Active   int `json:"active"`
	Pending  int `json:"pending"`
	Disabled int `json:"disabled"`
	Admins   int `json:"admins"`
}

// AdminContentCounts is the "content" block of the admin overview.
type AdminContentCounts struct {
	Packs   int `json:"packs"`
	Words   int `json:"words"`
	Grammar int `json:"grammar"`
}

// AdminSubmissionCounts is the "submissions" block of the admin overview.
type AdminSubmissionCounts struct {
	Passages  int `json:"passages"`
	Sentences int `json:"sentences"`
	Wordbook  int `json:"wordbook"`
}

// AdminCheckinCounts is the "checkins" block of the admin overview.
type AdminCheckinCounts struct {
	Total int `json:"total"`
	Today int `json:"today"`
}

// AdminOverview is the response of GET /api/v1/admin/overview.
type AdminOverview struct {
	Users            AdminUserCounts       `json:"users"`
	Content          AdminContentCounts    `json:"content"`
	Submissions      AdminSubmissionCounts `json:"submissions"`
	Checkins         AdminCheckinCounts    `json:"checkins"`
	RegistrationMode string                `json:"registrationMode"`
	ServerVersion    string                `json:"serverVersion"`
	ContentVersion   string                `json:"contentVersion"`
}

// AdminPack is a word pack as seen by the admin API (sortOrder exposed).
type AdminPack struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Level       string `json:"level"`
	SortOrder   int    `json:"sortOrder"`
	WordCount   int    `json:"wordCount"`
	Version     string `json:"version"`
	UpdatedAt   string `json:"updatedAt"`
	Visible     bool   `json:"-"`
}

// AdminWord is a word as seen by the admin API: the public fields plus the
// content source ("seed" or "admin").
type AdminWord struct {
	Word
	Source string `json:"source"`
}

// AdminGrammarSummary is a grammar list item with its content source.
type AdminGrammarSummary struct {
	GrammarSummary
	Source string `json:"source"`
}

// AdminGrammarPoint is a full grammar point with its content source.
type AdminGrammarPoint struct {
	GrammarPoint
	Source string `json:"source"`
}

// AdminPassageSummary is one saved passage as seen by the admin API.
type AdminPassageSummary struct {
	ID            int64  `json:"id"`
	UserID        int64  `json:"userId"`
	Username      string `json:"username"`
	Kind          string `json:"kind"`
	Title         string `json:"title"`
	SourceURL     string `json:"sourceUrl"`
	Preview       string `json:"preview"`
	SentenceCount int    `json:"sentenceCount"`
	WordCount     int    `json:"wordCount"`
	GrammarCount  int    `json:"grammarCount"`
	CreatedAt     string `json:"createdAt"`
	UpdatedAt     string `json:"updatedAt"`
}

// AdminWordbookItem is one wordbook entry as seen by the admin API.
type AdminWordbookItem struct {
	ID          int64  `json:"id"`
	UserID      int64  `json:"userId"`
	Username    string `json:"username"`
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

// PriorityWord is one repeated word in the priority study list
// (GET /api/v1/priority). WordID and WordbookID are null when the word is not
// in the dictionary or the user's wordbook.
type PriorityWord struct {
	Word          string `json:"word"`
	WordID        *int64 `json:"wordId"`
	WordbookID    *int64 `json:"wordbookId"`
	Translation   string `json:"translation"`
	Phonetic      string `json:"phonetic"`
	PartOfSpeech  string `json:"partOfSpeech"`
	Occurrences   int    `json:"occurrences"`
	SentenceCount int    `json:"sentenceCount"`
	LastSeenAt    string `json:"lastSeenAt"`
}

// PrioritySentence is one repeated sentence in the priority list.
type PrioritySentence struct {
	Text        string       `json:"text"`
	Translation string       `json:"translation"`
	Occurrences int          `json:"occurrences"`
	Grammar     []GrammarHit `json:"grammar"`
	LastSeenAt  string       `json:"lastSeenAt"`
}

// PriorityResponse is the response of GET /api/v1/priority.
type PriorityResponse struct {
	Words     []PriorityWord     `json:"words"`
	Sentences []PrioritySentence `json:"sentences"`
}

// Knowledge import statuses.
const (
	KnowledgeDraft     = "draft"
	KnowledgePublished = "published"
)

// Knowledge levels accepted by the import API.
const (
	KnowledgeLevelPrimary = "primary"
	KnowledgeLevelJunior  = "junior"
	KnowledgeLevelSenior  = "senior"
	KnowledgeLevelCollege = "college"
	KnowledgeLevelCET4    = "cet4"
	KnowledgeLevelDomain  = "domain"
)

// ValidKnowledgeLevel reports whether s is a known knowledge level.
func ValidKnowledgeLevel(s string) bool {
	switch s {
	case KnowledgeLevelPrimary, KnowledgeLevelJunior, KnowledgeLevelSenior,
		KnowledgeLevelCollege, KnowledgeLevelCET4, KnowledgeLevelDomain:
		return true
	}
	return false
}

// KnowledgeImport is an imported knowledge document (summary representation
// used by both the admin and public APIs). RawText and CreatedBy are internal
// columns and never serialized.
type KnowledgeImport struct {
	ID               int64  `json:"id"`
	Title            string `json:"title"`
	Level            string `json:"level"`
	Domain           string `json:"domain"`
	Description      string `json:"description"`
	SourceType       string `json:"sourceType"`
	SourceName       string `json:"sourceName"`
	Status           string `json:"status"`
	PackCode         string `json:"packCode"`
	SentenceCount    int    `json:"sentenceCount"`
	ShortCount       int    `json:"shortCount"`
	LongCount        int    `json:"longCount"`
	HardCount        int    `json:"hardCount"`
	WordCount        int    `json:"wordCount"`
	SkippedWordCount int    `json:"skippedWordCount"`
	Version          string `json:"version"`
	CreatedAt        string `json:"createdAt"`
	UpdatedAt        string `json:"updatedAt"`
	PublishedAt      string `json:"publishedAt"`
	RawText          string `json:"-"`
	CreatedBy        int64  `json:"-"`
}

// KnowledgeSentence is one classified sentence of an import.
type KnowledgeSentence struct {
	ID          int64        `json:"id"`
	Position    int          `json:"position"`
	Text        string       `json:"text"`
	Translation string       `json:"translation"`
	Kind        string       `json:"kind"`
	WordCount   int          `json:"wordCount"`
	Grammar     []GrammarHit `json:"grammar"`
	Words       []string     `json:"words"`
}

// KnowledgeWord is one word of an import's word pack together with its
// frequency and dictionary details. ID is the knowledge_words row id and is
// only used for pagination cursors.
type KnowledgeWord struct {
	ID            int64        `json:"-"`
	WordID        int64        `json:"wordId"`
	Headword      string       `json:"headword"`
	Frequency     int          `json:"frequency"`
	FirstSentence string       `json:"firstSentence"`
	PhoneticUk    string       `json:"phoneticUk"`
	PhoneticUs    string       `json:"phoneticUs"`
	PartOfSpeech  string       `json:"partOfSpeech"`
	Definitions   []Definition `json:"definitions"`
}
