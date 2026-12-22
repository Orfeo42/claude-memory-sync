package knowgraph

import (
	"context"

	"claude-memory-sync/internal/domain"
)

func (s *Store) Neighbourhood(_ context.Context, _ string, _ int) (Graph, error) {
	return Graph{}, domain.Error(domain.ErrInternal, "graph neighbourhood is not implemented")
}
