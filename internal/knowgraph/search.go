package knowgraph

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strings"
)

func (s *Store) Search(ctx context.Context, query SearchQuery) (SearchResult, error) {
	snap, err := s.current(ctx)
	if err != nil {
		return SearchResult{}, err
	}
	b := buildGraph(snap.Files)
	s.overlayUsage(ctx, &b, s.now())

	words := strings.Fields(strings.ToLower(query.Text))
	filter := Filter{Project: query.Project, Orphans: query.Orphans, Broken: query.Broken}
	projects := map[string]bool{}
	found := []Node{}
	for _, node := range b.nodes {
		if node.Project != "" {
			projects[node.Project] = true
		}
		if !matches(filter, node) || (len(query.Kinds) > 0 && !slices.Contains(query.Kinds, node.Kind)) {
			continue
		}
		haystack := strings.ToLower(strings.Join(append([]string{node.Name, node.Description, node.ID}, node.Topics...), "\n"))
		if slices.ContainsFunc(words, func(word string) bool { return !strings.Contains(haystack, word) }) {
			continue
		}
		found = append(found, node)
	}

	slices.SortFunc(found, func(x, y Node) int { return compareNodes(query.Sort, x, y) })

	start := min(query.Offset, len(found))
	end := start + min(query.Limit, len(found)-start)
	result := SearchResult{
		Total:    len(found),
		Projects: slices.AppendSeq([]string{}, maps.Keys(projects)),
		Nodes:    found[start:end],
	}
	slices.Sort(result.Projects)
	return result, nil
}

func compareNodes(by SearchSort, x, y Node) int {
	byName := strings.Compare(strings.ToLower(x.Name), strings.ToLower(y.Name))
	var order int
	switch by {
	case SortSize:
		order = cmp.Compare(y.Bytes, x.Bytes)
	case SortUses:
		order = cmp.Compare(y.Uses, x.Uses)
	case SortConnections:
		order = cmp.Compare(y.Connections, x.Connections)
	case SortUpdated:
		order = cmp.Compare(y.LastCommit, x.LastCommit)
	case SortName:
	}
	return cmp.Or(order, byName, strings.Compare(x.ID, y.ID))
}
