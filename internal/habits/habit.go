package habits

import "time"

type Verdict string

const (
	VerdictCounted       Verdict = "counted"
	VerdictNotCorrection Verdict = "not_correction"
)

type Habit struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Definition string    `json:"definition"`
	Instead    string    `json:"instead"`
	Signs      []string  `json:"signs"`
	NotThis    []string  `json:"not_this"`
	Position   int       `json:"position"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type HabitText struct {
	Name       string   `json:"name"`
	Definition string   `json:"definition"`
	Instead    string   `json:"instead"`
	Signs      []string `json:"signs"`
	NotThis    []string `json:"not_this"`
}

type Moment struct {
	Machine   string    `json:"machine"`
	Project   string    `json:"project"`
	Session   string    `json:"session"`
	At        time.Time `json:"at"`
	Asked     string    `json:"asked"`
	Did       string    `json:"did"`
	Said      string    `json:"said"`
	User      string    `json:"user"`
	Afterward string    `json:"afterward"`
}

type NewCase struct {
	Moment
	HabitID       *string `json:"habit_id"`
	SecondHabitID *string `json:"second_habit_id"`
	Verdict       Verdict `json:"verdict"`
}

type Case struct {
	NewCase
	ID            string     `json:"id"`
	CreatedAt     time.Time  `json:"created_at"`
	SortedHabitID *string    `json:"sorted_habit_id"`
	SortedVerdict *Verdict   `json:"sorted_verdict"`
	DecidedAt     *time.Time `json:"decided_at"`
}

type Decision struct {
	HabitID *string `json:"habit_id"`
	Verdict Verdict `json:"verdict"`
}

type CaseCursor struct {
	At time.Time
	ID string
}

type CaseFilter struct {
	HabitID      *string
	NoHabit      bool
	Verdict      Verdict
	Before       *CaseCursor
	ChangedAfter *time.Time
	ChangedUntil *time.Time
	Limit        int
}

type SuggestionKind string

const (
	SuggestionNew        SuggestionKind = "new"
	SuggestionDefinition SuggestionKind = "definition"
)

type SuggestionStatus string

const (
	SuggestionPending  SuggestionStatus = "pending"
	SuggestionApproved SuggestionStatus = "approved"
	SuggestionRejected SuggestionStatus = "rejected"
)

type NewSuggestion struct {
	Kind    SuggestionKind `json:"kind"`
	HabitID *string        `json:"habit_id"`
	HabitText
	Reason    string   `json:"reason"`
	CaseIDs   []string `json:"case_ids"`
	RunsFound int      `json:"runs_found"`
}

type Suggestion struct {
	NewSuggestion
	ID            string           `json:"id"`
	Status        SuggestionStatus `json:"status"`
	DecidedReason string           `json:"decided_reason"`
	CreatedAt     time.Time        `json:"created_at"`
	DecidedAt     *time.Time       `json:"decided_at"`
	BasedOn       time.Time        `json:"based_on"`
}

type Review struct {
	Until       time.Time       `json:"until"`
	Suggestions []NewSuggestion `json:"suggestions"`
}

type ReviewState struct {
	LastUntil *time.Time `json:"last_until"`
	Now       time.Time  `json:"now"`
}

type SuggestionDecision struct {
	Approve bool       `json:"approve"`
	Text    *HabitText `json:"text" required:"false"`
	Reason  string     `json:"reason"`
}

type SessionScope struct {
	Machine string `json:"machine"`
	Project string `json:"project"`
	Session string `json:"session"`
}

type SessionDay struct {
	Machine            string `json:"machine"`
	Project            string `json:"project"`
	Session            string `json:"session"`
	Day                string `json:"day"`
	Messages           int    `json:"messages"`
	Commands           int    `json:"commands"`
	CommandsWithErrors int    `json:"commands_with_errors"`
}

type HabitCount struct {
	HabitID           string   `json:"habit_id"`
	Cases             int      `json:"cases"`
	Comparable        bool     `json:"comparable"`
	PerHundredMessage *float64 `json:"per_100_messages"`
}

type HabitTotal struct {
	HabitID string `json:"habit_id"`
	Cases   int    `json:"cases"`
}

type CaseTotals struct {
	Habits       []HabitTotal `json:"habits"`
	WithoutHabit int          `json:"without_habit"`
}

type Week struct {
	Start                        string       `json:"start"`
	Complete                     bool         `json:"complete"`
	Messages                     int          `json:"messages"`
	Commands                     int          `json:"commands"`
	CommandsWithErrors           int          `json:"commands_with_errors"`
	CommandsWithErrorsPerHundred *float64     `json:"commands_with_errors_per_100"`
	Corrections                  int          `json:"corrections"`
	WithoutHabit                 int          `json:"without_habit"`
	WithoutHabitPerHundred       *float64     `json:"without_habit_per_100_messages"`
	Habits                       []HabitCount `json:"habits"`
}
