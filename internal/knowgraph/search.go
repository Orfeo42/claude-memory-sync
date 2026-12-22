package knowgraph

import (
	"context"

	"claude-memory-sync/internal/domain"
)

func (s *Store) Search(_ context.Context, _ SearchQuery) (SearchResult, error) {
	return SearchResult{}, domain.Error(domain.ErrInternal, "graph search is not implemented")
}
