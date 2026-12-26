package repeats

import (
	"context"

	"claude-memory-sync/internal/domain"
)

type Service struct {
	source        Source
	dismissedFile string
}

func New(source Source, dismissedFile string) *Service {
	return &Service{source: source, dismissedFile: dismissedFile}
}

func (s *Service) Warm(ctx context.Context) error {
	return domain.WrapError(ctx.Err())
}

func (s *Service) List(ctx context.Context, query Query) (Listing, error) {
	return Listing{MinSessions: query.MinSessions}, domain.WrapError(ctx.Err())
}

func (s *Service) Get(ctx context.Context, _ string, _ int) (Detail, error) {
	return Detail{}, domain.WrapError(ctx.Err())
}

func (s *Service) Dismiss(ctx context.Context, _ string) error {
	return domain.WrapError(ctx.Err())
}

func (s *Service) Restore(ctx context.Context, _ string) error {
	return domain.WrapError(ctx.Err())
}
