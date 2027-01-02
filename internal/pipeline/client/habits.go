package client

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/habits"
)

type listHabitsResponse struct {
	Habits []habits.Habit `json:"habits"`
}

type addCasesRequest struct {
	Cases []habits.NewCase `json:"cases"`
}

type addCasesResponse struct {
	Created int `json:"created"`
}

type listCasesResponse struct {
	Cases []habits.Case `json:"cases"`
}

type storeSessionDaysRequest struct {
	Days []habits.SessionDay `json:"days"`
}

type storeSessionDaysResponse struct {
	Stored int `json:"stored"`
}

type deleteSessionDataRequest struct {
	Scopes []habits.SessionScope `json:"scopes"`
}

type deleteSessionDataResponse struct {
	Deleted int `json:"deleted"`
}

type listWeeksResponse struct {
	Weeks []habits.Week `json:"weeks"`
}

type addReviewResponse struct {
	Suggestions []habits.Suggestion `json:"suggestions"`
}

type listSuggestionsResponse struct {
	Suggestions []habits.Suggestion `json:"suggestions"`
}

func (c *Client) ListHabits(ctx context.Context) ([]habits.Habit, error) {
	data, _, err := c.do(ctx, "list_habits", http.MethodGet, "/v1/habits", nil)
	if err != nil {
		return nil, err
	}
	var resp listHabitsResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, domain.Error(err, "decode list habits response failed", slog.String("operation", "list_habits"))
	}
	if resp.Habits == nil {
		return []habits.Habit{}, nil
	}
	return resp.Habits, nil
}

func (c *Client) UpdateHabit(ctx context.Context, id string, text habits.HabitText) (habits.Habit, error) {
	body, err := json.Marshal(text)
	if err != nil {
		return habits.Habit{}, domain.Error(err, "encode update habit request failed")
	}
	data, _, err := c.do(ctx, "update_habit", http.MethodPut, "/v1/habits/"+url.PathEscape(id), body)
	if err != nil {
		return habits.Habit{}, err
	}
	var habit habits.Habit
	if err := json.Unmarshal(data, &habit); err != nil {
		return habits.Habit{}, domain.Error(err, "decode habit response failed", slog.String("operation", "update_habit"))
	}
	return habit, nil
}

func (c *Client) AddCases(ctx context.Context, cases []habits.NewCase) (int, error) {
	body, err := json.Marshal(addCasesRequest{Cases: cases})
	if err != nil {
		return 0, domain.Error(err, "encode add habit cases request failed")
	}
	data, _, err := c.do(ctx, "add_habit_cases", http.MethodPost, "/v1/habit-cases", body)
	if err != nil {
		return 0, err
	}
	var resp addCasesResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return 0, domain.Error(err, "decode add habit cases response failed", slog.String("operation", "add_habit_cases"))
	}
	return resp.Created, nil
}

func (c *Client) ListCases(ctx context.Context, filter habits.CaseFilter) ([]habits.Case, error) {
	data, _, err := c.do(ctx, "list_habit_cases", http.MethodGet, "/v1/habit-cases?"+caseQuery(filter).Encode(), nil)
	if err != nil {
		return nil, err
	}
	var resp listCasesResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, domain.Error(err, "decode list habit cases response failed", slog.String("operation", "list_habit_cases"))
	}
	if resp.Cases == nil {
		return []habits.Case{}, nil
	}
	return resp.Cases, nil
}

func caseQuery(filter habits.CaseFilter) url.Values {
	query := url.Values{}
	if filter.HabitID != nil {
		query.Set("habit_id", *filter.HabitID)
	}
	if filter.NoHabit {
		query.Set("no_habit", "true")
	}
	if filter.Verdict != "" {
		query.Set("verdict", string(filter.Verdict))
	}
	if filter.Before != nil {
		query.Set("before", filter.Before.At.Format(time.RFC3339Nano))
		query.Set("before_id", filter.Before.ID)
	}
	if filter.ChangedAfter != nil {
		query.Set("changed_after", filter.ChangedAfter.Format(time.RFC3339Nano))
	}
	if filter.ChangedUntil != nil {
		query.Set("changed_until", filter.ChangedUntil.Format(time.RFC3339Nano))
	}
	if filter.Limit > 0 {
		query.Set("limit", strconv.Itoa(filter.Limit))
	}
	return query
}

func (c *Client) HabitCaseTotals(ctx context.Context) (habits.CaseTotals, error) {
	data, _, err := c.do(ctx, "get_habit_case_totals", http.MethodGet, "/v1/habit-cases/totals", nil)
	if err != nil {
		return habits.CaseTotals{}, err
	}
	var totals habits.CaseTotals
	if err := json.Unmarshal(data, &totals); err != nil {
		return habits.CaseTotals{}, domain.Error(err, "decode habit case totals response failed", slog.String("operation", "get_habit_case_totals"))
	}
	if totals.Habits == nil {
		totals.Habits = []habits.HabitTotal{}
	}
	return totals, nil
}

func (c *Client) DecideCase(ctx context.Context, id string, decision habits.Decision) (habits.Case, error) {
	body, err := json.Marshal(decision)
	if err != nil {
		return habits.Case{}, domain.Error(err, "encode decide habit case request failed")
	}
	data, _, err := c.do(ctx, "decide_habit_case", http.MethodPost, "/v1/habit-cases/"+url.PathEscape(id)+"/decision", body)
	if err != nil {
		return habits.Case{}, err
	}
	var decided habits.Case
	if err := json.Unmarshal(data, &decided); err != nil {
		return habits.Case{}, domain.Error(err, "decode habit case response failed", slog.String("operation", "decide_habit_case"))
	}
	return decided, nil
}

func (c *Client) DeleteCase(ctx context.Context, id string) error {
	_, _, err := c.do(ctx, "delete_habit_case", http.MethodDelete, "/v1/habit-cases/"+url.PathEscape(id), nil)
	return err
}

func (c *Client) StoreSessionDays(ctx context.Context, days []habits.SessionDay) (int, error) {
	body, err := json.Marshal(storeSessionDaysRequest{Days: days})
	if err != nil {
		return 0, domain.Error(err, "encode store session days request failed")
	}
	data, _, err := c.do(ctx, "store_session_days", http.MethodPut, "/v1/session-days", body)
	if err != nil {
		return 0, err
	}
	var resp storeSessionDaysResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return 0, domain.Error(err, "decode store session days response failed", slog.String("operation", "store_session_days"))
	}
	return resp.Stored, nil
}

func (c *Client) DeleteSessionData(ctx context.Context, scopes []habits.SessionScope) (int, error) {
	body, err := json.Marshal(deleteSessionDataRequest{Scopes: scopes})
	if err != nil {
		return 0, domain.Error(err, "encode delete session data request failed")
	}
	data, _, err := c.do(ctx, "delete_session_data", http.MethodPost, "/v1/habit-cases/delete", body)
	if err != nil {
		return 0, err
	}
	var resp deleteSessionDataResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return 0, domain.Error(err, "decode delete session data response failed", slog.String("operation", "delete_session_data"))
	}
	return resp.Deleted, nil
}

func (c *Client) ListWeeks(ctx context.Context, weeks int) ([]habits.Week, error) {
	query := url.Values{}
	if weeks > 0 {
		query.Set("weeks", strconv.Itoa(weeks))
	}
	data, _, err := c.do(ctx, "list_habit_weeks", http.MethodGet, "/v1/habit-weeks?"+query.Encode(), nil)
	if err != nil {
		return nil, err
	}
	var resp listWeeksResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, domain.Error(err, "decode list habit weeks response failed", slog.String("operation", "list_habit_weeks"))
	}
	if resp.Weeks == nil {
		return []habits.Week{}, nil
	}
	return resp.Weeks, nil
}

func (c *Client) HabitReviewState(ctx context.Context) (habits.ReviewState, error) {
	data, _, err := c.do(ctx, "get_habit_review_state", http.MethodGet, "/v1/habit-reviews/state", nil)
	if err != nil {
		return habits.ReviewState{}, err
	}
	var state habits.ReviewState
	if err := json.Unmarshal(data, &state); err != nil {
		return habits.ReviewState{}, domain.Error(err, "decode habit review state response failed", slog.String("operation", "get_habit_review_state"))
	}
	return state, nil
}

func (c *Client) AddHabitReview(ctx context.Context, review habits.Review) ([]habits.Suggestion, error) {
	body, err := json.Marshal(review)
	if err != nil {
		return nil, domain.Error(err, "encode add habit review request failed")
	}
	data, _, err := c.do(ctx, "add_habit_review", http.MethodPost, "/v1/habit-reviews", body)
	if err != nil {
		return nil, err
	}
	var resp addReviewResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, domain.Error(err, "decode add habit review response failed", slog.String("operation", "add_habit_review"))
	}
	if resp.Suggestions == nil {
		return []habits.Suggestion{}, nil
	}
	return resp.Suggestions, nil
}

func (c *Client) ListHabitSuggestions(ctx context.Context, status habits.SuggestionStatus) ([]habits.Suggestion, error) {
	query := url.Values{}
	if status != "" {
		query.Set("status", string(status))
	}
	data, _, err := c.do(ctx, "list_habit_suggestions", http.MethodGet, "/v1/habit-suggestions?"+query.Encode(), nil)
	if err != nil {
		return nil, err
	}
	var resp listSuggestionsResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, domain.Error(err, "decode list habit suggestions response failed", slog.String("operation", "list_habit_suggestions"))
	}
	if resp.Suggestions == nil {
		return []habits.Suggestion{}, nil
	}
	return resp.Suggestions, nil
}

func (c *Client) GetHabitSuggestion(ctx context.Context, id string) (habits.Suggestion, error) {
	data, _, err := c.do(ctx, "get_habit_suggestion", http.MethodGet, "/v1/habit-suggestions/"+url.PathEscape(id), nil)
	if err != nil {
		return habits.Suggestion{}, err
	}
	var suggestion habits.Suggestion
	if err := json.Unmarshal(data, &suggestion); err != nil {
		return habits.Suggestion{}, domain.Error(err, "decode habit suggestion response failed", slog.String("operation", "get_habit_suggestion"))
	}
	return suggestion, nil
}

func (c *Client) ListHabitSuggestionCases(ctx context.Context, id string) ([]habits.Case, error) {
	data, _, err := c.do(ctx, "list_habit_suggestion_cases", http.MethodGet, "/v1/habit-suggestions/"+url.PathEscape(id)+"/cases", nil)
	if err != nil {
		return nil, err
	}
	var resp listCasesResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, domain.Error(err, "decode list habit suggestion cases response failed", slog.String("operation", "list_habit_suggestion_cases"))
	}
	if resp.Cases == nil {
		return []habits.Case{}, nil
	}
	return resp.Cases, nil
}

func (c *Client) DecideHabitSuggestion(ctx context.Context, id string, decision habits.SuggestionDecision) (habits.Suggestion, error) {
	body, err := json.Marshal(decision)
	if err != nil {
		return habits.Suggestion{}, domain.Error(err, "encode decide habit suggestion request failed")
	}
	data, _, err := c.do(ctx, "decide_habit_suggestion", http.MethodPost, "/v1/habit-suggestions/"+url.PathEscape(id)+"/decide", body)
	if err != nil {
		return habits.Suggestion{}, err
	}
	var decided habits.Suggestion
	if err := json.Unmarshal(data, &decided); err != nil {
		return habits.Suggestion{}, domain.Error(err, "decode habit suggestion response failed", slog.String("operation", "decide_habit_suggestion"))
	}
	return decided, nil
}
