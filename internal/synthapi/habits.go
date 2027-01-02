package synthapi

import (
	"context"
	"errors"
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
	DeleteSessionData(ctx context.Context, scopes []habits.SessionScope) (int, error)
	ListWeeks(ctx context.Context, weeks int) ([]habits.Week, error)
	HabitCaseTotals(ctx context.Context) (habits.CaseTotals, error)
	HabitCases
	HabitSuggestions
}

type HabitCases interface {
	ListCases(ctx context.Context, filter habits.CaseFilter) ([]habits.Case, error)
	DecideCase(ctx context.Context, id string, decision habits.Decision) (habits.Case, error)
	DeleteCase(ctx context.Context, id string) error
}

type HabitSuggestions interface {
	ListHabitSuggestions(ctx context.Context, status habits.SuggestionStatus) ([]habits.Suggestion, error)
	GetHabitSuggestion(ctx context.Context, id string) (habits.Suggestion, error)
	ListHabitSuggestionCases(ctx context.Context, id string) ([]habits.Case, error)
	DecideHabitSuggestion(ctx context.Context, id string, decision habits.SuggestionDecision) (habits.Suggestion, error)
}

const (
	habitTrendWeeks         = 12
	habitSuggestionConflict = "another habit already has this name, or the suggestion was decided in the meantime; change the name and approve again"
)

type listHabitsInput struct {
	Weeks int `query:"weeks" minimum:"1" maximum:"52" default:"12"`
}

type listHabitsOutput struct {
	Body struct {
		Habits       []habitBody   `json:"habits"`
		Weeks        []habits.Week `json:"weeks"`
		WithoutHabit int           `json:"without_habit"`
	}
}

type habitBody struct {
	habits.Habit
	Trend habits.Trend `json:"trend" enum:"better,worse,same,unknown"`
	Cases int          `json:"cases"`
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

type listHabitSuggestionsInput struct {
	Status string `query:"status" enum:"pending,approved,rejected"`
}

type listHabitSuggestionsOutput struct {
	Body struct {
		Suggestions []habits.Suggestion `json:"suggestions"`
	}
}

type habitSuggestionInput struct {
	ID string `path:"id" format:"uuid"`
}

type getHabitSuggestionOutput struct {
	Body struct {
		Suggestion   habits.Suggestion `json:"suggestion"`
		Habit        *habits.Habit     `json:"habit"`
		Cases        []habitCaseBody   `json:"cases"`
		HabitChanged bool              `json:"habit_changed"`
	}
}

type decideHabitSuggestionInput struct {
	ID   string `path:"id" format:"uuid"`
	Body struct {
		Approve bool           `json:"approve"`
		Text    *habitTextBody `json:"text" required:"false"`
		Reason  string         `json:"reason" maxLength:"2000"`
	}
}

type decideHabitSuggestionOutput struct {
	Body habits.Suggestion
}

func (s *server) registerHabits(api huma.API) {
	huma.Register(api, huma.Operation{OperationID: "list-habits", Method: http.MethodGet, Path: "/api/habits"}, s.listHabits)
	huma.Register(api, huma.Operation{OperationID: "update-habit", Method: http.MethodPut, Path: "/api/habits/{id}"}, s.updateHabit)
	huma.Register(api, huma.Operation{OperationID: "list-habit-cases", Method: http.MethodGet, Path: "/api/habit-cases"}, s.listHabitCases)
	huma.Register(api, huma.Operation{OperationID: "decide-habit-case", Method: http.MethodPost, Path: "/api/habit-cases/{id}/decision"}, s.decideHabitCase)
	huma.Register(api, huma.Operation{OperationID: "delete-habit-case", Method: http.MethodDelete, Path: "/api/habit-cases/{id}", DefaultStatus: http.StatusNoContent}, s.deleteHabitCase)
	huma.Register(api, huma.Operation{OperationID: "list-habit-suggestions", Method: http.MethodGet, Path: "/api/habit-suggestions"}, s.listHabitSuggestions)
	huma.Register(api, huma.Operation{OperationID: "get-habit-suggestion", Method: http.MethodGet, Path: "/api/habit-suggestions/{id}"}, s.getHabitSuggestion)
	huma.Register(api, huma.Operation{OperationID: "decide-habit-suggestion", Method: http.MethodPost, Path: "/api/habit-suggestions/{id}/decide"}, s.decideHabitSuggestion)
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

func withSuggestionLists(suggestion habits.Suggestion) habits.Suggestion {
	if suggestion.Signs == nil {
		suggestion.Signs = []string{}
	}
	if suggestion.NotThis == nil {
		suggestion.NotThis = []string{}
	}
	if suggestion.CaseIDs == nil {
		suggestion.CaseIDs = []string{}
	}
	return suggestion
}

func validateHabitTextBody(body habitTextBody) error {
	if strings.TrimSpace(body.Name) == "" || strings.TrimSpace(body.Definition) == "" {
		return domain.Error(domain.ErrValidation, "the name and the definition must not be empty")
	}
	for _, entry := range slices.Concat(body.Signs, body.NotThis) {
		if strings.TrimSpace(entry) == "" {
			return domain.Error(domain.ErrValidation, "signs and not_this hold no empty entry")
		}
	}
	return nil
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
	weeks, err := s.Habits.ListWeeks(ctx, max(in.Weeks, habitTrendWeeks))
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
	totals, err := s.Habits.HabitCaseTotals(ctx)
	if err != nil {
		return nil, toHumaError(ctx, err)
	}
	cases := make(map[string]int, len(totals.Habits))
	for _, total := range totals.Habits {
		cases[total.HabitID] = total.Cases
	}
	trendWeeks := weeks[max(0, len(weeks)-habitTrendWeeks):]
	out := &listHabitsOutput{}
	out.Body.Habits = make([]habitBody, 0, len(list))
	for _, habit := range list {
		out.Body.Habits = append(out.Body.Habits, habitBody{Habit: withHabitLists(habit), Trend: habits.TrendOf(habit.ID, trendWeeks), Cases: cases[habit.ID]})
	}
	out.Body.Weeks = weeks[max(0, len(weeks)-in.Weeks):]
	out.Body.WithoutHabit = totals.WithoutHabit
	return out, nil
}

func (s *server) updateHabit(ctx context.Context, in *updateHabitInput) (*updateHabitOutput, error) {
	if err := validateHabitTextBody(in.Body); err != nil {
		return nil, toHumaError(ctx, domain.WrapError(err, slog.String("habit_id", in.ID)))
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

func (s *server) listHabitSuggestions(ctx context.Context, in *listHabitSuggestionsInput) (*listHabitSuggestionsOutput, error) {
	list, err := s.Habits.ListHabitSuggestions(ctx, habits.SuggestionStatus(in.Status))
	if err != nil {
		return nil, toHumaError(ctx, err)
	}
	out := &listHabitSuggestionsOutput{}
	out.Body.Suggestions = make([]habits.Suggestion, 0, len(list))
	for _, suggestion := range list {
		out.Body.Suggestions = append(out.Body.Suggestions, withSuggestionLists(suggestion))
	}
	return out, nil
}

func (s *server) getHabitSuggestion(ctx context.Context, in *habitSuggestionInput) (*getHabitSuggestionOutput, error) {
	suggestion, err := s.Habits.GetHabitSuggestion(ctx, in.ID)
	if err != nil {
		return nil, toHumaError(ctx, err)
	}
	found, err := s.Habits.ListHabitSuggestionCases(ctx, in.ID)
	if err != nil {
		return nil, toHumaError(ctx, err)
	}
	out := &getHabitSuggestionOutput{}
	out.Body.Suggestion = withSuggestionLists(suggestion)
	out.Body.Cases = make([]habitCaseBody, 0, len(found))
	for _, one := range found {
		out.Body.Cases = append(out.Body.Cases, withSessionID(one))
	}
	if suggestion.Kind != habits.SuggestionDefinition || suggestion.HabitID == nil {
		return out, nil
	}
	list, err := s.Habits.ListHabits(ctx)
	if err != nil {
		return nil, toHumaError(ctx, err)
	}
	index := slices.IndexFunc(list, func(habit habits.Habit) bool { return habit.ID == *suggestion.HabitID })
	if index >= 0 {
		current := withHabitLists(list[index])
		out.Body.Habit = &current
		out.Body.HabitChanged = suggestion.Status == habits.SuggestionPending && current.UpdatedAt.After(suggestion.CreatedAt)
	}
	return out, nil
}

func (s *server) decideHabitSuggestion(ctx context.Context, in *decideHabitSuggestionInput) (*decideHabitSuggestionOutput, error) {
	decision := habits.SuggestionDecision{Approve: in.Body.Approve, Reason: in.Body.Reason}
	if in.Body.Text != nil {
		if err := validateHabitTextBody(*in.Body.Text); err != nil {
			return nil, toHumaError(ctx, domain.WrapError(err, slog.String("suggestion_id", in.ID)))
		}
		text := habits.HabitText(*in.Body.Text)
		decision.Text = &text
	}
	decided, err := s.Habits.DecideHabitSuggestion(ctx, in.ID, decision)
	if errors.Is(err, domain.ErrConflict) {
		return nil, toHumaError(ctx, domain.Error(err, habitSuggestionConflict, slog.String("suggestion_id", in.ID)))
	}
	if err != nil {
		return nil, toHumaError(ctx, err)
	}
	return &decideHabitSuggestionOutput{Body: withSuggestionLists(decided)}, nil
}
