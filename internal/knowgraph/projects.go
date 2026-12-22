package knowgraph

import (
	"cmp"
	"slices"
	"strings"

	"claude-memory-sync/internal/layout"
)

func compareEdges(x, y Edge) int {
	return cmp.Or(strings.Compare(x.Source, y.Source), strings.Compare(x.Target, y.Target), strings.Compare(string(x.Kind), string(y.Kind)))
}

func nodesByID(nodes []Node) map[string]Node {
	byID := make(map[string]Node, len(nodes))
	for _, node := range nodes {
		byID[node.ID] = node
	}
	return byID
}

func projectID(project string) string {
	return layout.ProjectDir(project)
}

func projectOverlay(nodes []Node) ([]Node, []Edge) {
	members := map[string][]Node{}
	for _, node := range nodes {
		if node.Kind == KindMemory {
			members[node.Project] = append(members[node.Project], node)
		}
	}
	projectNodes := make([]Node, 0, len(members))
	edges := []Edge{}
	for project, entries := range members {
		projectNodes = append(projectNodes, Node{
			ID:          projectID(project),
			Kind:        KindProject,
			Project:     project,
			Name:        project,
			Topics:      []string{},
			TopicIDs:    []string{},
			Members:     len(entries),
			Connections: len(entries),
			Depth:       -1,
		})
		for _, entry := range entries {
			edges = append(edges, Edge{Source: projectID(project), Target: entry.ID, Kind: EdgeProject, Provenance: ProvenanceExtracted})
		}
	}
	return projectNodes, edges
}

func (g *Graph) addProjects() {
	projectNodes, edges := projectOverlay(g.Nodes)
	g.Nodes = append(g.Nodes, projectNodes...)
	g.Edges = append(g.Edges, edges...)
	slices.SortFunc(g.Nodes, func(x, y Node) int { return strings.Compare(x.ID, y.ID) })
	slices.SortFunc(g.Edges, compareEdges)
}

func projectDetail(nodes []Node, id string) (NodeDetail, bool) {
	if project, ok := layout.Project(id); !ok || id != layout.ProjectDir(project) {
		return NodeDetail{}, false
	}
	projectNodes, edges := projectOverlay(nodes)
	index := slices.IndexFunc(projectNodes, func(node Node) bool { return node.ID == id })
	if index < 0 {
		return NodeDetail{}, false
	}
	byID := nodesByID(nodes)
	detail := NodeDetail{Node: projectNodes[index], LinksOut: []Neighbour{}, LinksIn: []Neighbour{}, Broken: []string{}}
	for _, edge := range edges {
		if edge.Source == id {
			detail.LinksOut = append(detail.LinksOut, Neighbour{NodeRef: nodeRef(byID[edge.Target]), EdgeKind: edge.Kind, Provenance: edge.Provenance})
		}
	}
	slices.SortFunc(detail.LinksOut, func(x, y Neighbour) int { return strings.Compare(x.ID, y.ID) })
	return detail, true
}
