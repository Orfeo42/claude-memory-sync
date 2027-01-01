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
	Signs      []string  `json:"signs"`
	NotThis    []string  `json:"not_this"`
	Position   int       `json:"position"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type HabitText struct {
	Name       string   `json:"name"`
	Definition string   `json:"definition"`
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

type CaseFilter struct {
	HabitID *string
	NoHabit bool
	Verdict Verdict
	Before  *time.Time
	Limit   int
}

type SessionDay struct {
	Machine        string `json:"machine"`
	Project        string `json:"project"`
	Session        string `json:"session"`
	Day            string `json:"day"`
	Messages       int    `json:"messages"`
	Commands       int    `json:"commands"`
	FailedCommands int    `json:"failed_commands"`
}

type HabitCount struct {
	HabitID string `json:"habit_id"`
	Cases   int    `json:"cases"`
}

type Week struct {
	Start          string       `json:"start"`
	Messages       int          `json:"messages"`
	Commands       int          `json:"commands"`
	FailedCommands int          `json:"failed_commands"`
	Corrections    int          `json:"corrections"`
	WithoutHabit   int          `json:"without_habit"`
	Habits         []HabitCount `json:"habits"`
}
