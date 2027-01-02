package postgres

import (
	"encoding/json"
	"time"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/habits"
)

type habitRow struct {
	ID         string    `db:"id"`
	Name       string    `db:"name"`
	Definition string    `db:"definition"`
	Instead    string    `db:"instead"`
	Signs      []byte    `db:"signs"`
	NotThis    []byte    `db:"not_this"`
	Position   int       `db:"position"`
	UpdatedAt  time.Time `db:"updated_at"`
}

type caseRow struct {
	ID            string     `db:"id"`
	Machine       string     `db:"machine"`
	Project       string     `db:"project"`
	Session       string     `db:"session"`
	At            time.Time  `db:"at"`
	Asked         string     `db:"asked"`
	Did           string     `db:"did"`
	Said          string     `db:"said"`
	User          string     `db:"user_message"`
	Afterward     string     `db:"afterward"`
	HabitID       *string    `db:"habit_id"`
	SecondHabitID *string    `db:"second_habit_id"`
	Verdict       string     `db:"verdict"`
	CreatedAt     time.Time  `db:"created_at"`
	DecidedAt     *time.Time `db:"decided_at"`
}

type weekRow struct {
	Start              string `db:"start"`
	Messages           int    `db:"messages"`
	Commands           int    `db:"commands"`
	CommandsWithErrors int    `db:"commands_with_errors"`
	Corrections        int    `db:"corrections"`
	WithoutHabit       int    `db:"without_habit"`
	Habits             []byte `db:"habits"`
}

type updateHabitArgs struct {
	ID         string `db:"id"`
	Name       string `db:"name"`
	Definition string `db:"definition"`
	Instead    string `db:"instead"`
	Signs      string `db:"signs"`
	NotThis    string `db:"not_this"`
}

type addCasesArgs struct {
	Cases string `db:"cases"`
}

type listCasesArgs struct {
	HabitID  *string    `db:"habit_id"`
	NoHabit  bool       `db:"no_habit"`
	Verdict  string     `db:"verdict"`
	Before   *time.Time `db:"before"`
	BeforeID *string    `db:"before_id"`
	Limit    int        `db:"limit"`
}

type decideArgs struct {
	ID      string  `db:"id"`
	HabitID *string `db:"habit_id"`
	Verdict string  `db:"verdict"`
}

type storeDaysArgs struct {
	Days string `db:"days"`
}

type deleteSessionDataArgs struct {
	Scopes string `db:"scopes"`
}

type listWeeksArgs struct {
	Weeks int `db:"weeks"`
}

func (r habitRow) toHabit() (habits.Habit, error) {
	signs := []string{}
	if err := json.Unmarshal(r.Signs, &signs); err != nil {
		return habits.Habit{}, domain.Error(err, "decode habit signs")
	}
	notThis := []string{}
	if err := json.Unmarshal(r.NotThis, &notThis); err != nil {
		return habits.Habit{}, domain.Error(err, "decode habit exclusions")
	}
	return habits.Habit{
		ID:         r.ID,
		Name:       r.Name,
		Definition: r.Definition,
		Instead:    r.Instead,
		Signs:      signs,
		NotThis:    notThis,
		Position:   r.Position,
		UpdatedAt:  r.UpdatedAt,
	}, nil
}

func (r caseRow) toCase() habits.Case {
	return habits.Case{
		NewCase: habits.NewCase{
			Moment: habits.Moment{
				Machine:   r.Machine,
				Project:   r.Project,
				Session:   r.Session,
				At:        r.At,
				Asked:     r.Asked,
				Did:       r.Did,
				Said:      r.Said,
				User:      r.User,
				Afterward: r.Afterward,
			},
			HabitID:       r.HabitID,
			SecondHabitID: r.SecondHabitID,
			Verdict:       habits.Verdict(r.Verdict),
		},
		ID:        r.ID,
		CreatedAt: r.CreatedAt,
		DecidedAt: r.DecidedAt,
	}
}

func (r weekRow) toWeek() (habits.Week, error) {
	counts := []habits.HabitCount{}
	if err := json.Unmarshal(r.Habits, &counts); err != nil {
		return habits.Week{}, domain.Error(err, "decode week habit counts")
	}
	return habits.Week{
		Start:              r.Start,
		Messages:           r.Messages,
		Commands:           r.Commands,
		CommandsWithErrors: r.CommandsWithErrors,
		Corrections:        r.Corrections,
		WithoutHabit:       r.WithoutHabit,
		Habits:             counts,
	}, nil
}

type deleteCaseArgs struct {
	ID string `db:"id"`
}
