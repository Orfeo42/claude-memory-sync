package changes

import (
	"context"
	"log/slog"
	"path"
	"strings"

	"claude-memory-sync/internal/domain"
)

const defaultListLimit = 100

type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) Create(ctx context.Context, n NewChange) (Change, error) {
	if _, err := ParseKind(string(n.Kind)); err != nil {
		return Change{}, domain.WrapError(err, slog.String("flow", n.Flow))
	}
	for _, p := range n.Paths {
		if !isCleanRelative(p) {
			return Change{}, domain.Error(domain.ErrValidation, "change path must be a clean relative path",
				slog.String("flow", n.Flow),
				slog.String("path", p),
			)
		}
	}

	change, err := s.repo.CreateChange(ctx, n)
	if err != nil {
		return Change{}, domain.WrapError(err, slog.String("flow", n.Flow))
	}
	change.Paths = nonNilPaths(change.Paths)

	slog.InfoContext(ctx, "change recorded",
		slog.String("change_id", change.ID),
		slog.String("run_id", change.RunID),
		slog.String("flow", change.Flow),
		slog.String("kind", string(change.Kind)),
	)
	return change, nil
}

func (s *Service) Get(ctx context.Context, id string) (Change, error) {
	change, err := s.repo.GetChange(ctx, id)
	if err != nil {
		return Change{}, domain.WrapError(err, slog.String("change_id", id))
	}
	change.Paths = nonNilPaths(change.Paths)
	return change, nil
}

func (s *Service) List(ctx context.Context, f ListFilter) ([]Change, error) {
	if f.Limit == 0 {
		f.Limit = defaultListLimit
	}
	list, err := s.repo.ListChanges(ctx, f)
	if err != nil {
		return nil, domain.WrapError(err)
	}
	for i := range list {
		list[i].Paths = nonNilPaths(list[i].Paths)
	}
	return list, nil
}

func (s *Service) MarkUndone(ctx context.Context, u Undo) (Change, error) {
	change, err := s.repo.MarkUndone(ctx, u)
	if err != nil {
		return Change{}, domain.WrapError(err, slog.String("change_id", u.ID))
	}
	change.Paths = nonNilPaths(change.Paths)

	slog.InfoContext(ctx, "change marked undone",
		slog.String("change_id", change.ID),
		slog.String("flow", change.Flow),
		slog.String("kind", string(change.Kind)),
	)
	return change, nil
}

func isCleanRelative(p string) bool {
	if p == "" || p == "." || p == ".." || path.IsAbs(p) || strings.HasPrefix(p, "../") {
		return false
	}
	return path.Clean(p) == p
}

func nonNilPaths(paths []string) []string {
	if paths == nil {
		return []string{}
	}
	return paths
}
