package habits

import "context"

//go:generate go tool moq -out repository_mock.go . Repository:MockRepository
type Repository interface {
	ListHabits(ctx context.Context) ([]Habit, error)
	UpdateHabit(ctx context.Context, id string, text HabitText) (Habit, error)
	AddCases(ctx context.Context, cases []NewCase) (int, error)
	ListCases(ctx context.Context, filter CaseFilter) ([]Case, error)
	DecideCase(ctx context.Context, id string, decision Decision) (Case, error)
	DeleteCase(ctx context.Context, id string) error
	StoreSessionDays(ctx context.Context, days []SessionDay) (int, error)
	DeleteSessionData(ctx context.Context, scopes []SessionScope) (int, error)
	ListWeeks(ctx context.Context, weeks int) ([]Week, error)
}
