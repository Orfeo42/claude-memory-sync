package synthapi

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/extractstore"
	"claude-memory-sync/internal/habits"

	"github.com/danielgtaylor/huma/v2"
)

type Habits interface {
	ListHabits(ctx context.Context) ([]habits.Habit, error)
	UpdateHabit(ctx context.Context, id string, text habits.HabitText) (habits.Habit, error)
	ListCases(ctx context.Context, filter habits.CaseFilter) ([]habits.Case, error)
	DecideCase(ctx context.Context, id string, decision habits.Decision) (habits.Case, error)
	DeleteCase(ctx context.Context, id string) error
	DeleteSessionData(ctx context.Context, scopes []habits.SessionScope) (int, error)
	ListWeeks(ctx context.Context, weeks int) ([]habits.Week, error)
}

type listHabitsInput struct {
	Weeks int `query:"weeks" minimum:"1" maximum:"52" default:"12"`
}

type listHabitsOutput struct {
	Body struct {
		Habits []habitBody   `json:"habits"`
		Weeks  []habits.Week `json:"weeks"`
	}
}

type habitBody struct {
	habits.Habit
	Trend habits.Trend `json:"trend" enum:"better,worse,same,unknown"`
}

type habitTextBody struct {
	Name       string   `json:"name" maxLength:"100"`
	Definition string   `json:"definition" maxLength:"4000"`
	Instead    string   `json:"instead" maxLength:"2000"`
	Signs      []string `json:"signs" maxItems:"20" maxLength:"1000"`
	NotThis    []string `json:"not_this" maxItems:"20" maxLength:"1000"`
}

type updateHabitInput struct {
	ID   string `path:"id" pattern:"^[a-z0-9]+(-[a-z0-9]+)*$"`
	Body habitTextBody
}

type updateHabitOutput struct {
	Body habits.Habit
}

type listHabitCasesInput struct {
	HabitID  string    `query:"habit_id" pattern:"^[a-z0-9]+(-[a-z0-9]+)*$"`
	NoHabit  bool      `query:"no_habit"`
	Verdict  string    `query:"verdict" enum:"counted,not_correction"`
	Before   time.Time `query:"before" format:"date-time"`
	BeforeID string    `query:"before_id" format:"uuid"`
	Limit    int       `query:"limit" minimum:"1" maximum:"100" default:"20"`
}

type habitCaseBody struct {
	habits.Case
	SessionID string `json:"session_id"`
}

type listHabitCasesOutput struct {
	Body struct {
		Cases []habitCaseBody `json:"cases"`
	}
}

type decideHabitCaseInput struct {
	ID   string `path:"id" format:"uuid"`
	Body habits.Decision
}

type habitCaseInput struct {
	ID string `path:"id" format:"uuid"`
}

type decideHabitCaseOutput struct {
	Body habitCaseBody
}

func (s *server) registerHabits(api huma.API) {
	huma.Register(api, huma.Operation{OperationID: "list-habits", Method: http.MethodGet, Path: "/api/habits"}, s.listHabits)
	huma.Register(api, huma.Operation{OperationID: "update-habit", Method: http.MethodPut, Path: "/api/habits/{id}"}, s.updateHabit)
	huma.Register(api, huma.Operation{OperationID: "list-habit-cases", Method: http.MethodGet, Path: "/api/habit-cases"}, s.listHabitCases)
	huma.Register(api, huma.Operation{OperationID: "decide-habit-case", Method: http.MethodPost, Path: "/api/habit-cases/{id}/decision"}, s.decideHabitCase)
	huma.Register(api, huma.Operation{OperationID: "delete-habit-case", Method: http.MethodDelete, Path: "/api/habit-cases/{id}", DefaultStatus: http.StatusNoContent}, s.deleteHabitCase)
}

func withHabitLists(habit habits.Habit) habits.Habit {
	if habit.Signs == nil {
		habit.Signs = []string{}
	}
	if habit.NotThis == nil {
		habit.NotThis = []string{}
	}
	return habit
}

func withSessionID(found habits.Case) habitCaseBody {
	key := extractstore.Key{Machine: found.Machine, Project: found.Project, Session: found.Session}
	return habitCaseBody{Case: found, SessionID: key.ID()}
}

func (s *server) listHabits(ctx context.Context, in *listHabitsInput) (*listHabitsOutput, error) {
	list, err := s.Habits.ListHabits(ctx)
	if err != nil {
		return nil, toHumaError(ctx, err)
	}
	weeks, err := s.Habits.ListWeeks(ctx, in.Weeks)
	if err != nil {
		return nil, toHumaError(ctx, err)
	}
	if weeks == nil {
		weeks = []habits.Week{}
	}
	for i := range weeks {
		if weeks[i].Habits == nil {
			weeks[i].Habits = []habits.HabitCount{}
		}
	}
	out := &listHabitsOutput{}
	out.Body.Habits = make([]habitBody, 0, len(list))
	for _, habit := range list {
		out.Body.Habits = append(out.Body.Habits, habitBody{Habit: withHabitLists(habit), Trend: habits.TrendOf(habit.ID, weeks)})
	}
	out.Body.Weeks = weeks
	return out, nil
}

func (s *server) updateHabit(ctx context.Context, in *updateHabitInput) (*updateHabitOutput, error) {
	if strings.TrimSpace(in.Body.Name) == "" || strings.TrimSpace(in.Body.Definition) == "" {
		return nil, toHumaError(ctx, domain.Error(domain.ErrValidation, "the name and the definition must not be empty", slog.String("habit_id", in.ID)))
	}
	for _, entry := range slices.Concat(in.Body.Signs, in.Body.NotThis) {
		if strings.TrimSpace(entry) == "" {
			return nil, toHumaError(ctx, domain.Error(domain.ErrValidation, "signs and not_this hold no empty entry", slog.String("habit_id", in.ID)))
		}
	}
	habit, err := s.Habits.UpdateHabit(ctx, in.ID, habits.HabitText(in.Body))
	if err != nil {
		return nil, toHumaError(ctx, err)
	}
	return &updateHabitOutput{Body: withHabitLists(habit)}, nil
}

func (s *server) listHabitCases(ctx context.Context, in *listHabitCasesInput) (*listHabitCasesOutput, error) {
	if in.HabitID != "" && in.NoHabit {
		return nil, toHumaError(ctx, domain.Error(domain.ErrValidation, "habit_id and no_habit exclude each other"))
	}
	if in.Before.IsZero() != (in.BeforeID == "") {
		return nil, toHumaError(ctx, domain.Error(domain.ErrValidation, "before and before_id belong together"))
	}
	filter := habits.CaseFilter{NoHabit: in.NoHabit, Verdict: habits.Verdict(in.Verdict), Limit: in.Limit}
	if in.HabitID != "" {
		filter.HabitID = &in.HabitID
	}
	if !in.Before.IsZero() {
		filter.Before = &habits.CaseCursor{At: in.Before, ID: in.BeforeID}
	}
	list, err := s.Habits.ListCases(ctx, filter)
	if err != nil {
		return nil, toHumaError(ctx, err)
	}
	out := &listHabitCasesOutput{}
	out.Body.Cases = make([]habitCaseBody, 0, len(list))
	for _, found := range list {
		out.Body.Cases = append(out.Body.Cases, withSessionID(found))
	}
	return out, nil
}

func (s *server) decideHabitCase(ctx context.Context, in *decideHabitCaseInput) (*decideHabitCaseOutput, error) {
	if in.Body.Verdict != habits.VerdictCounted && in.Body.Verdict != habits.VerdictNotCorrection {
		return nil, toHumaError(ctx, domain.Error(domain.ErrValidation, "unknown verdict", slog.String("case_id", in.ID)))
	}
	decided, err := s.Habits.DecideCase(ctx, in.ID, in.Body)
	if err != nil {
		return nil, toHumaError(ctx, err)
	}
	return &decideHabitCaseOutput{Body: withSessionID(decided)}, nil
}

func (s *server) deleteHabitCase(ctx context.Context, in *habitCaseInput) (*noContentOutput, error) {
	if err := s.Habits.DeleteCase(ctx, in.ID); err != nil {
		return nil, toHumaError(ctx, err)
	}
	return &noContentOutput{}, nil
}
