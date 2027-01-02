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
	ID        string     `json:"id"`
	CreatedAt time.Time  `json:"created_at"`
	DecidedAt *time.Time `json:"decided_at"`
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
	HabitID *string
	NoHabit bool
	Verdict Verdict
	Before  *CaseCursor
	Limit   int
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
	PerHundredMessage *float64 `json:"per_100_messages"`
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
