package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/habits"
	pipelineapi "claude-memory-sync/internal/pipeline/httpapi"
)

const maxCasesBodyBytes = 32 << 20

type controller struct {
	svc *habits.Service
}

type listHabitsOutput struct {
	Body struct {
		Habits []habits.Habit `json:"habits"`
	}
}

type updateHabitInput struct {
	ID   string `path:"id" minLength:"1"`
	Body habits.HabitText
}

type habitOutput struct {
	Body habits.Habit
}

type addCasesInput struct {
	Body struct {
		Cases []habits.NewCase `json:"cases" minItems:"1" maxItems:"500"`
	}
}

type addCasesOutput struct {
	Body struct {
		Created int `json:"created"`
	}
}

type listCasesInput struct {
	HabitID  string    `query:"habit_id"`
	NoHabit  bool      `query:"no_habit"`
	Verdict  string    `query:"verdict" enum:"counted,not_correction"`
	Before   time.Time `query:"before" format:"date-time"`
	BeforeID string    `query:"before_id" format:"uuid"`
	Limit    int       `query:"limit" minimum:"1" maximum:"500" default:"100"`

	ChangedAfter time.Time `query:"changed_after" format:"date-time"`
	ChangedUntil time.Time `query:"changed_until" format:"date-time"`
}

type listCasesOutput struct {
	Body struct {
		Cases []habits.Case `json:"cases"`
	}
}

type caseTotalsOutput struct {
	Body habits.CaseTotals
}

type decideInput struct {
	ID   string `path:"id" minLength:"1"`
	Body habits.Decision
}

type caseOutput struct {
	Body habits.Case
}

type deleteCaseInput struct {
	ID string `path:"id" minLength:"1"`
}

type storeDaysInput struct {
	Body struct {
		Days []habits.SessionDay `json:"days" minItems:"1" maxItems:"1000"`
	}
}

type storeDaysOutput struct {
	Body struct {
		Stored int `json:"stored"`
	}
}

type deleteSessionDataInput struct {
	Body struct {
		Scopes []habits.SessionScope `json:"scopes" minItems:"1" maxItems:"1000"`
	}
}

type deleteSessionDataOutput struct {
	Body struct {
		Deleted int `json:"deleted"`
	}
}

type listWeeksInput struct {
	Weeks int `query:"weeks" minimum:"1" maximum:"52" default:"12"`
}

type listWeeksOutput struct {
	Body struct {
		Weeks []habits.Week `json:"weeks"`
	}
}

type reviewStateOutput struct {
	Body habits.ReviewState
}

type addReviewInput struct {
	Body habits.Review
}

type suggestionsOutput struct {
	Body struct {
		Suggestions []habits.Suggestion `json:"suggestions"`
	}
}

type listSuggestionsInput struct {
	Status string `query:"status" enum:"pending,approved,rejected"`
}

type suggestionInput struct {
	ID string `path:"id" minLength:"1"`
}

type suggestionOutput struct {
	Body habits.Suggestion
}

type decideSuggestionInput struct {
	ID   string `path:"id" minLength:"1"`
	Body habits.SuggestionDecision
}

func Register(svc *habits.Service) pipelineapi.Registrar {
	c := &controller{svc: svc}
	return func(api huma.API) {
		addCases := pipelineapi.Operation("add-habit-cases", http.MethodPost, "/v1/habit-cases", pipelineapi.RoleWriter, http.StatusCreated)
		addCases.MaxBodyBytes = maxCasesBodyBytes

		huma.Register(api, pipelineapi.Operation("list-habits", http.MethodGet, "/v1/habits", pipelineapi.RoleWriter, http.StatusOK), c.listHabits)
		huma.Register(api, pipelineapi.Operation("update-habit", http.MethodPut, "/v1/habits/{id}", pipelineapi.RoleAdmin, http.StatusOK), c.updateHabit)
		huma.Register(api, addCases, c.addCases)
		huma.Register(api, pipelineapi.Operation("list-habit-cases", http.MethodGet, "/v1/habit-cases", pipelineapi.RoleWriter, http.StatusOK), c.listCases)
		huma.Register(api, pipelineapi.Operation("get-habit-case-totals", http.MethodGet, "/v1/habit-cases/totals", pipelineapi.RoleWriter, http.StatusOK), c.caseTotals)
		huma.Register(api, pipelineapi.Operation("decide-habit-case", http.MethodPost, "/v1/habit-cases/{id}/decision", pipelineapi.RoleAdmin, http.StatusOK), c.decideCase)
		huma.Register(api, pipelineapi.Operation("delete-habit-case", http.MethodDelete, "/v1/habit-cases/{id}", pipelineapi.RoleAdmin, http.StatusNoContent), c.deleteCase)
		huma.Register(api, pipelineapi.Operation("store-session-days", http.MethodPut, "/v1/session-days", pipelineapi.RoleWriter, http.StatusOK), c.storeDays)
		huma.Register(api, pipelineapi.Operation("delete-session-data", http.MethodPost, "/v1/habit-cases/delete", pipelineapi.RoleAdmin, http.StatusOK), c.deleteSessionData)
		huma.Register(api, pipelineapi.Operation("list-habit-weeks", http.MethodGet, "/v1/habit-weeks", pipelineapi.RoleWriter, http.StatusOK), c.listWeeks)
		huma.Register(api, pipelineapi.Operation("get-habit-review-state", http.MethodGet, "/v1/habit-reviews/state", pipelineapi.RoleWriter, http.StatusOK), c.reviewState)
		huma.Register(api, pipelineapi.Operation("add-habit-review", http.MethodPost, "/v1/habit-reviews", pipelineapi.RoleWriter, http.StatusCreated), c.addReview)
		huma.Register(api, pipelineapi.Operation("list-habit-suggestions", http.MethodGet, "/v1/habit-suggestions", pipelineapi.RoleWriter, http.StatusOK), c.listSuggestions)
		huma.Register(api, pipelineapi.Operation("get-habit-suggestion", http.MethodGet, "/v1/habit-suggestions/{id}", pipelineapi.RoleWriter, http.StatusOK), c.getSuggestion)
		huma.Register(api, pipelineapi.Operation("list-habit-suggestion-cases", http.MethodGet, "/v1/habit-suggestions/{id}/cases", pipelineapi.RoleWriter, http.StatusOK), c.suggestionCases)
		huma.Register(api, pipelineapi.Operation("decide-habit-suggestion", http.MethodPost, "/v1/habit-suggestions/{id}/decide", pipelineapi.RoleAdmin, http.StatusOK), c.decideSuggestion)
	}
}

func (c *controller) listHabits(ctx context.Context, _ *struct{}) (*listHabitsOutput, error) {
	list, err := c.svc.ListHabits(ctx)
	if err != nil {
		return nil, pipelineapi.ToHumaError(ctx, err)
	}
	out := &listHabitsOutput{}
	out.Body.Habits = list
	return out, nil
}

func (c *controller) updateHabit(ctx context.Context, in *updateHabitInput) (*habitOutput, error) {
	habit, err := c.svc.UpdateHabit(ctx, in.ID, in.Body)
	if err != nil {
		return nil, pipelineapi.ToHumaError(ctx, err)
	}
	return &habitOutput{Body: habit}, nil
}

func (c *controller) addCases(ctx context.Context, in *addCasesInput) (*addCasesOutput, error) {
	created, err := c.svc.AddCases(ctx, in.Body.Cases)
	if err != nil {
		return nil, pipelineapi.ToHumaError(ctx, err)
	}
	out := &addCasesOutput{}
	out.Body.Created = created
	return out, nil
}

func (c *controller) listCases(ctx context.Context, in *listCasesInput) (*listCasesOutput, error) {
	filter := habits.CaseFilter{NoHabit: in.NoHabit, Verdict: habits.Verdict(in.Verdict), Limit: in.Limit}
	if in.HabitID != "" {
		filter.HabitID = &in.HabitID
	}
	if in.Before.IsZero() != (in.BeforeID == "") {
		return nil, pipelineapi.ToHumaError(ctx, domain.Error(domain.ErrValidation, "before and before_id must be set together"))
	}
	if !in.Before.IsZero() {
		filter.Before = &habits.CaseCursor{At: in.Before, ID: in.BeforeID}
	}

	if !in.ChangedAfter.IsZero() {
		filter.ChangedAfter = &in.ChangedAfter
	}
	if !in.ChangedUntil.IsZero() {
		filter.ChangedUntil = &in.ChangedUntil
	}

	list, err := c.svc.ListCases(ctx, filter)
	if err != nil {
		return nil, pipelineapi.ToHumaError(ctx, err)
	}
	out := &listCasesOutput{}
	out.Body.Cases = list
	return out, nil
}

func (c *controller) caseTotals(ctx context.Context, _ *struct{}) (*caseTotalsOutput, error) {
	totals, err := c.svc.CaseTotals(ctx)
	if err != nil {
		return nil, pipelineapi.ToHumaError(ctx, err)
	}
	return &caseTotalsOutput{Body: totals}, nil
}

func (c *controller) decideCase(ctx context.Context, in *decideInput) (*caseOutput, error) {
	decided, err := c.svc.DecideCase(ctx, in.ID, in.Body)
	if err != nil {
		return nil, pipelineapi.ToHumaError(ctx, err)
	}
	return &caseOutput{Body: decided}, nil
}

func (c *controller) deleteCase(ctx context.Context, in *deleteCaseInput) (*struct{}, error) {
	if err := c.svc.DeleteCase(ctx, in.ID); err != nil {
		return nil, pipelineapi.ToHumaError(ctx, err)
	}
	return &struct{}{}, nil
}

func (c *controller) storeDays(ctx context.Context, in *storeDaysInput) (*storeDaysOutput, error) {
	stored, err := c.svc.StoreSessionDays(ctx, in.Body.Days)
	if err != nil {
		return nil, pipelineapi.ToHumaError(ctx, err)
	}
	out := &storeDaysOutput{}
	out.Body.Stored = stored
	return out, nil
}

func (c *controller) deleteSessionData(ctx context.Context, in *deleteSessionDataInput) (*deleteSessionDataOutput, error) {
	deleted, err := c.svc.DeleteSessionData(ctx, in.Body.Scopes)
	if err != nil {
		return nil, pipelineapi.ToHumaError(ctx, err)
	}
	out := &deleteSessionDataOutput{}
	out.Body.Deleted = deleted
	return out, nil
}

func (c *controller) listWeeks(ctx context.Context, in *listWeeksInput) (*listWeeksOutput, error) {
	list, err := c.svc.ListWeeks(ctx, in.Weeks)
	if err != nil {
		return nil, pipelineapi.ToHumaError(ctx, err)
	}
	out := &listWeeksOutput{}
	out.Body.Weeks = list
	return out, nil
}

func (c *controller) reviewState(ctx context.Context, _ *struct{}) (*reviewStateOutput, error) {
	state, err := c.svc.ReviewState(ctx)
	if err != nil {
		return nil, pipelineapi.ToHumaError(ctx, err)
	}
	return &reviewStateOutput{Body: state}, nil
}

func (c *controller) addReview(ctx context.Context, in *addReviewInput) (*suggestionsOutput, error) {
	list, err := c.svc.AddReview(ctx, in.Body)
	if err != nil {
		return nil, pipelineapi.ToHumaError(ctx, err)
	}
	out := &suggestionsOutput{}
	out.Body.Suggestions = list
	return out, nil
}

func (c *controller) listSuggestions(ctx context.Context, in *listSuggestionsInput) (*suggestionsOutput, error) {
	list, err := c.svc.ListSuggestions(ctx, habits.SuggestionStatus(in.Status))
	if err != nil {
		return nil, pipelineapi.ToHumaError(ctx, err)
	}
	out := &suggestionsOutput{}
	out.Body.Suggestions = list
	return out, nil
}

func (c *controller) getSuggestion(ctx context.Context, in *suggestionInput) (*suggestionOutput, error) {
	suggestion, err := c.svc.GetSuggestion(ctx, in.ID)
	if err != nil {
		return nil, pipelineapi.ToHumaError(ctx, err)
	}
	return &suggestionOutput{Body: suggestion}, nil
}

func (c *controller) suggestionCases(ctx context.Context, in *suggestionInput) (*listCasesOutput, error) {
	list, err := c.svc.SuggestionCases(ctx, in.ID)
	if err != nil {
		return nil, pipelineapi.ToHumaError(ctx, err)
	}
	out := &listCasesOutput{}
	out.Body.Cases = list
	return out, nil
}

func (c *controller) decideSuggestion(ctx context.Context, in *decideSuggestionInput) (*suggestionOutput, error) {
	decided, err := c.svc.DecideSuggestion(ctx, in.ID, in.Body)
	if err != nil {
		return nil, pipelineapi.ToHumaError(ctx, err)
	}
	return &suggestionOutput{Body: decided}, nil
}
