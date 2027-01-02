package habits

import "context"

//go:generate go tool moq -out repository_mock.go . Repository:MockRepository
type Repository interface {
	ListHabits(ctx context.Context) ([]Habit, error)
	UpdateHabit(ctx context.Context, id string, text HabitText) (Habit, error)
	StoreSessionDays(ctx context.Context, days []SessionDay) (int, error)
	DeleteSessionData(ctx context.Context, scopes []SessionScope) (int, error)
	ListWeeks(ctx context.Context, weeks int) ([]Week, error)
	CaseRepository
	SuggestionRepository
}

type CaseRepository interface {
	AddCases(ctx context.Context, cases []NewCase) (int, error)
	ListCases(ctx context.Context, filter CaseFilter) ([]Case, error)
	DecideCase(ctx context.Context, id string, decision Decision) (Case, error)
	DeleteCase(ctx context.Context, id string) error
	CaseTotals(ctx context.Context) (CaseTotals, error)
}

type SuggestionRepository interface {
	ReviewState(ctx context.Context) (ReviewState, error)
	AddReview(ctx context.Context, review Review) ([]Suggestion, error)
	ListSuggestions(ctx context.Context, status SuggestionStatus) ([]Suggestion, error)
	GetSuggestion(ctx context.Context, id string) (Suggestion, error)
	SuggestionCases(ctx context.Context, id string) ([]Case, error)
	DecideSuggestion(ctx context.Context, id string, decision SuggestionDecision) (Suggestion, error)
}
