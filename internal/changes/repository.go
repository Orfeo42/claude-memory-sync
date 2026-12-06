package changes

import "context"

//go:generate go tool moq -out repository_mock.go . Repository:MockRepository
type Repository interface {
	CreateChange(ctx context.Context, n NewChange) (Change, error)
	GetChange(ctx context.Context, id string) (Change, error)
	ListChanges(ctx context.Context, f ListFilter) ([]Change, error)
	MarkUndone(ctx context.Context, u Undo) (Change, error)
}
