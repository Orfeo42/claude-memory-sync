package knowgraph

import (
	"context"
	"log/slog"
	"slices"

	"claude-memory-sync/internal/domain"
)

func (s *Store) Neighbourhood(ctx context.Context, id string, depth int) (Graph, error) {
	snap, err := s.current(ctx)
	if err != nil {
		return Graph{}, err
	}
	now := s.now()
	b := buildGraph(snap.Files)
	s.overlayUsage(ctx, &b, now)

	if !slices.ContainsFunc(b.nodes, func(node Node) bool { return node.ID == id }) {
		return Graph{}, domain.Error(domain.ErrNotFound, "graph node not found", slog.String("node_id", id))
	}

	adjacent := map[string][]string{}
	for _, edge := range b.edges {
		adjacent[edge.Source] = append(adjacent[edge.Source], edge.Target)
		adjacent[edge.Target] = append(adjacent[edge.Target], edge.Source)
	}
	kept := map[string]bool{id: true}
	frontier := []string{id}
	for range depth {
		var next []string
		for _, current := range frontier {
			for _, other := range adjacent[current] {
				if !kept[other] {
					kept[other] = true
					next = append(next, other)
				}
			}
		}
		frontier = next
	}

	graph := subgraph(b, kept)
	graph.BuiltFrom = snap.BuiltFrom
	graph.GeneratedAt = now
	return graph, nil
}
