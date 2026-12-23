package knowgraph

import (
	"cmp"
	"context"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"claude-memory-sync/internal/domain"
)

const hubLimit = 20

type Store struct {
	workDir string
	file    string
	mu      sync.Mutex
	now     func() time.Time
	usage   UsageSource
}

func NewStore(workDir, file string, usageSource UsageSource) *Store {
	return &Store{workDir: workDir, file: file, now: time.Now, usage: usageSource}
}

func nodeRef(node Node) NodeRef {
	return NodeRef{ID: node.ID, Name: node.Name, Project: node.Project, Kind: node.Kind}
}

func (n Node) projectKey() string {
	if n.Project == "" && n.Kind != KindTopic {
		return GlobalProject
	}
	return n.Project
}

func matches(filter Filter, node Node) bool {
	return (filter.Project == "" || node.projectKey() == filter.Project) &&
		(len(filter.Kinds) == 0 || slices.Contains(filter.Kinds, node.Kind)) &&
		(filter.Type == "" || node.Type == filter.Type) &&
		(!filter.Orphans || node.Orphan) &&
		(!filter.Broken || node.BrokenLinks > 0)
}

func subgraph(b built, kept map[string]bool) Graph {
	graph := Graph{
		Nodes:       []Node{},
		Edges:       []Edge{},
		BrokenLinks: []BrokenLink{},
	}
	for _, node := range b.nodes {
		if kept[node.ID] {
			graph.Nodes = append(graph.Nodes, node)
		}
	}
	for _, edge := range b.edges {
		if kept[edge.Source] && kept[edge.Target] {
			graph.Edges = append(graph.Edges, edge)
		}
	}
	for _, link := range b.broken {
		if kept[link.Source] {
			graph.BrokenLinks = append(graph.BrokenLinks, link)
		}
	}
	return graph
}

func (s *Store) View(ctx context.Context, filter Filter) (Graph, error) {
	snap, err := s.current(ctx)
	if err != nil {
		return Graph{}, err
	}

	now := s.now()
	b := buildGraph(snap.Files)
	s.overlayUsage(ctx, &b, now)

	kept := map[string]bool{}
	for _, node := range b.nodes {
		if matches(filter, node) {
			kept[node.ID] = true
		}
	}
	if filter.Project != "" && (len(filter.Kinds) == 0 || slices.Contains(filter.Kinds, KindTopic)) {
		keepTopics(kept, b.nodes, filter)
	}
	graph := subgraph(b, kept)
	if filter.Projects {
		graph.addProjects()
	}
	if len(filter.EdgeKinds) > 0 {
		graph.Edges = slices.DeleteFunc(graph.Edges, func(edge Edge) bool { return !slices.Contains(filter.EdgeKinds, edge.Kind) })
	}
	graph.BuiltFrom = snap.BuiltFrom
	graph.GeneratedAt = now
	return graph, nil
}

func keepTopics(kept map[string]bool, nodes []Node, filter Filter) {
	byID := nodesByID(nodes)
	filter.Kinds = nil
	for _, node := range nodes {
		if !matches(filter, node) {
			continue
		}
		for _, topicID := range node.TopicIDs {
			for current := topicID; current != "" && !kept[current]; current = byID[current].ParentID {
				kept[current] = true
			}
		}
	}
}

func (s *Store) Report(ctx context.Context) (Overview, error) {
	snap, err := s.current(ctx)
	if err != nil {
		return Overview{}, err
	}
	now := s.now()
	b := buildGraph(snap.Files)
	totals := s.overlayUsage(ctx, &b, now)

	report := Overview{
		BuiltFrom:   snap.BuiltFrom,
		GeneratedAt: now,
		Counts:      Counts{Nodes: len(b.nodes), Edges: len(b.edges), BrokenLinks: len(b.broken)},
		Hubs:        []Hub{},
		Orphans:     []NodeRef{},
		BrokenLinks: b.broken,

		PromotionCandidates: []Hub{},

		UsageSince:       totals.Since,
		ForgetCandidates: []NodeRef{},
	}
	report.addTopics(b.nodes)
	report.addForget(forgetCandidates(b.nodes, totals, now))
	for _, node := range b.nodes {
		if node.Orphan {
			report.Orphans = append(report.Orphans, nodeRef(node))
		}
		if node.PromotionCandidate {
			report.Counts.Promotion++
		}
		if node.InDegree > 0 {
			report.Hubs = append(report.Hubs, Hub{NodeRef: nodeRef(node), InDegree: node.InDegree, LinkingProjects: b.linking[node.ID], PromotionCandidate: node.PromotionCandidate})
		}
	}
	report.Counts.Orphans = len(report.Orphans)

	slices.SortStableFunc(report.Hubs, func(x, y Hub) int {
		return cmp.Or(cmp.Compare(y.InDegree, x.InDegree), strings.Compare(x.ID, y.ID))
	})
	for _, hub := range report.Hubs {
		if hub.PromotionCandidate {
			report.PromotionCandidates = append(report.PromotionCandidates, hub)
		}
	}
	if len(report.Hubs) > hubLimit {
		report.Hubs = report.Hubs[:hubLimit]
	}
	return report, nil
}

func (s *Store) Node(ctx context.Context, id string) (NodeDetail, error) {
	snap, err := s.current(ctx)
	if err != nil {
		return NodeDetail{}, err
	}
	b := buildGraph(snap.Files)
	s.overlayUsage(ctx, &b, s.now())

	if detail, ok := projectDetail(b.nodes, id); ok {
		return detail, nil
	}

	index := slices.IndexFunc(b.nodes, func(node Node) bool { return node.ID == id })
	if index < 0 {
		return NodeDetail{}, domain.Error(domain.ErrNotFound, "graph node not found", slog.String("node_id", id))
	}
	byID := nodesByID(b.nodes)

	blobs, err := readBlobs(ctx, s.workDir, []string{snap.BuiltFrom + ":" + id})
	if err != nil {
		return NodeDetail{}, domain.WrapError(err, slog.String("node_id", id))
	}

	detail := NodeDetail{
		Node:     b.nodes[index],
		Content:  string(blobs[0]),
		LinksOut: []Neighbour{},
		LinksIn:  []Neighbour{},
		Broken:   []string{},
	}
	for _, edge := range b.edges {
		if edge.Source == id {
			detail.LinksOut = append(detail.LinksOut, Neighbour{NodeRef: nodeRef(byID[edge.Target]), EdgeKind: edge.Kind, Provenance: edge.Provenance})
		}
		if edge.Target == id {
			detail.LinksIn = append(detail.LinksIn, Neighbour{NodeRef: nodeRef(byID[edge.Source]), EdgeKind: edge.Kind, Provenance: edge.Provenance})
		}
	}
	for _, link := range b.broken {
		if link.Source == id {
			detail.Broken = append(detail.Broken, link.Target)
		}
	}
	detail.Page = buildPage(detail.Node, blobs[0], b.nodes, b.edges)
	return detail, nil
}

func (o *Overview) addTopics(nodes []Node) {
	o.Topics = []TopicSummary{}
	o.Untopiced = []UntopicedCount{}
	perProject := map[string]int{}
	for _, node := range nodes {
		if node.Kind == KindTopic {
			o.Topics = append(o.Topics, TopicSummary{ID: node.ID, Slug: node.Name, Description: node.Description, Parent: node.Parent, Members: node.Members, Depth: node.Depth, Total: node.Total, Children: node.Children})
		}
		if node.Kind == KindMemory && len(node.Topics) == 0 {
			perProject[node.Project]++
			o.Counts.Untopiced++
		}
	}
	for project, count := range perProject {
		o.Untopiced = append(o.Untopiced, UntopicedCount{Project: project, Count: count})
	}
	o.Topics = preOrderTopics(o.Topics)
	for _, topic := range o.Topics {
		if topic.Depth == 0 {
			o.Counts.Roots++
		}
		o.Counts.MaxDepth = max(o.Counts.MaxDepth, topic.Depth)
	}
	slices.SortFunc(o.Untopiced, func(x, y UntopicedCount) int {
		return cmp.Or(cmp.Compare(y.Count, x.Count), strings.Compare(x.Project, y.Project))
	})
	o.Counts.Topics = len(o.Topics)
}

func preOrderTopics(summaries []TopicSummary) []TopicSummary {
	slices.SortFunc(summaries, func(x, y TopicSummary) int {
		return cmp.Or(cmp.Compare(y.Total, x.Total), strings.Compare(x.Slug, y.Slug))
	})
	known := map[string]bool{}
	for _, summary := range summaries {
		known[summary.Slug] = true
	}
	kids := map[string][]TopicSummary{}
	var roots []TopicSummary
	for _, summary := range summaries {
		if summary.Parent == "" || summary.Parent == summary.Slug || !known[summary.Parent] {
			roots = append(roots, summary)
			continue
		}
		kids[summary.Parent] = append(kids[summary.Parent], summary)
	}
	ordered := make([]TopicSummary, 0, len(summaries))
	seen := map[string]bool{}
	var visit func(summary TopicSummary)
	visit = func(summary TopicSummary) {
		if seen[summary.Slug] {
			return
		}
		seen[summary.Slug] = true
		ordered = append(ordered, summary)
		for _, child := range kids[summary.Slug] {
			visit(child)
		}
	}
	for _, root := range roots {
		visit(root)
	}
	for _, summary := range summaries {
		visit(summary)
	}
	return ordered
}
