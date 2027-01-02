package postgres

import (
	"encoding/json"
	"log/slog"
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
	CreatedAt  time.Time `db:"created_at"`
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
	SortedHabitID *string    `db:"sorted_habit_id"`
	SortedVerdict *string    `db:"sorted_verdict"`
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

type caseTotalsRow struct {
	WithoutHabit int    `db:"without_habit"`
	Habits       []byte `db:"habits"`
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

	ChangedAfter *time.Time `db:"changed_after"`
	ChangedUntil *time.Time `db:"changed_until"`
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
		CreatedAt:  r.CreatedAt,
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
		ID:            r.ID,
		CreatedAt:     r.CreatedAt,
		DecidedAt:     r.DecidedAt,
		SortedHabitID: r.SortedHabitID,
		SortedVerdict: (*habits.Verdict)(r.SortedVerdict),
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

type suggestionRow struct {
	ID            string     `db:"id"`
	Kind          string     `db:"kind"`
	HabitID       *string    `db:"habit_id"`
	Name          string     `db:"name"`
	Definition    string     `db:"definition"`
	Instead       string     `db:"instead"`
	Signs         []byte     `db:"signs"`
	NotThis       []byte     `db:"not_this"`
	Reason        string     `db:"reason"`
	CaseIDs       []byte     `db:"case_ids"`
	RunsFound     int        `db:"runs_found"`
	Status        string     `db:"status"`
	DecidedReason string     `db:"decided_reason"`
	CreatedAt     time.Time  `db:"created_at"`
	DecidedAt     *time.Time `db:"decided_at"`
	BasedOn       time.Time  `db:"based_on"`
}

type reviewStateRow struct {
	LastUntil *time.Time `db:"last_until"`
	Now       time.Time  `db:"now"`
}

type addReviewArgs struct {
	Until       time.Time `db:"until"`
	Suggestions string    `db:"suggestions"`
}

type listSuggestionsArgs struct {
	Status string `db:"status"`
}

type suggestionIDArgs struct {
	ID string `db:"id"`
}

type moveCasesArgs struct {
	HabitID      string `db:"habit_id"`
	SuggestionID string `db:"suggestion_id"`
}

type decideSuggestionArgs struct {
	updateHabitArgs
	Status        string `db:"status"`
	DecidedReason string `db:"decided_reason"`
}

func habitArgs(id string, text habits.HabitText) (updateHabitArgs, error) {
	signs, err := json.Marshal(text.Signs)
	if err != nil {
		return updateHabitArgs{}, domain.Error(err, "encode habit signs", slog.String("habit_id", id))
	}
	notThis, err := json.Marshal(text.NotThis)
	if err != nil {
		return updateHabitArgs{}, domain.Error(err, "encode habit exclusions", slog.String("habit_id", id))
	}
	return updateHabitArgs{
		ID:         id,
		Name:       text.Name,
		Definition: text.Definition,
		Instead:    text.Instead,
		Signs:      string(signs),
		NotThis:    string(notThis),
	}, nil
}

func (r suggestionRow) toSuggestion() (habits.Suggestion, error) {
	signs := []string{}
	if err := json.Unmarshal(r.Signs, &signs); err != nil {
		return habits.Suggestion{}, domain.Error(err, "decode suggestion signs")
	}
	notThis := []string{}
	if err := json.Unmarshal(r.NotThis, &notThis); err != nil {
		return habits.Suggestion{}, domain.Error(err, "decode suggestion exclusions")
	}
	caseIDs := []string{}
	if err := json.Unmarshal(r.CaseIDs, &caseIDs); err != nil {
		return habits.Suggestion{}, domain.Error(err, "decode suggestion cases")
	}
	return habits.Suggestion{
		NewSuggestion: habits.NewSuggestion{
			Kind:    habits.SuggestionKind(r.Kind),
			HabitID: r.HabitID,
			HabitText: habits.HabitText{
				Name:       r.Name,
				Definition: r.Definition,
				Instead:    r.Instead,
				Signs:      signs,
				NotThis:    notThis,
			},
			Reason:    r.Reason,
			CaseIDs:   caseIDs,
			RunsFound: r.RunsFound,
		},
		ID:            r.ID,
		Status:        habits.SuggestionStatus(r.Status),
		DecidedReason: r.DecidedReason,
		CreatedAt:     r.CreatedAt,
		DecidedAt:     r.DecidedAt,
		BasedOn:       r.BasedOn,
	}, nil
}
