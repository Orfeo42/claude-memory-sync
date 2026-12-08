package knowgraph

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"claude-memory-sync/internal/topics"
)

type built struct {
	nodes   []Node
	edges   []Edge
	broken  []BrokenLink
	gaps    []IndexGap
	linking map[string]int
}

type lookup struct {
	byName   map[string]map[string][]string
	byStem   map[string]map[string][]string
	projects []string
}

func newLookup(files map[string]fileFacts, ids []string) lookup {
	l := lookup{byName: map[string]map[string][]string{}, byStem: map[string]map[string][]string{}}
	projects := map[string]bool{}
	for _, id := range ids {
		facts := files[id]
		if facts.Kind == KindIndex || facts.Kind == KindTopic {
			continue
		}
		add(l.byName, facts.Project, facts.Name, id)
		add(l.byStem, facts.Project, stem(id, facts.Kind), id)
		if facts.Project != "" {
			projects[facts.Project] = true
		}
	}
	l.projects = slices.Sorted(maps.Keys(projects))
	return l
}

func add(index map[string]map[string][]string, project, key, id string) {
	if index[project] == nil {
		index[project] = map[string][]string{}
	}
	index[project][key] = append(index[project][key], id)
}

func (l lookup) exact(project, slug string) []string {
	if ids := l.byName[project][slug]; len(ids) > 0 {
		return ids
	}
	return l.byStem[project][slug]
}

func (l lookup) others(project, slug string) []string {
	var ids []string
	for _, other := range l.projects {
		if other == project {
			continue
		}
		ids = append(ids, l.byName[other][slug]...)
		for _, id := range l.byStem[other][slug] {
			if !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
	}
	return ids
}

func (l lookup) resolve(project, slug string) ([]string, bool) {
	if project != "" {
		if ids := l.exact(project, slug); len(ids) > 0 {
			return ids, false
		}
	}
	if ids := l.exact("", slug); len(ids) > 0 {
		return ids, false
	}
	return l.others(project, slug), true
}

type builder struct {
	files    map[string]fileFacts
	lookup   lookup
	result   built
	edgeSeen map[Edge]bool
	indexed  map[string]map[string]bool
}

func (b *builder) addTopic(id string, facts fileFacts) {
	for _, member := range facts.Members {
		if b.files[member].Kind != KindMemory {
			b.result.broken = append(b.result.broken, BrokenLink{Source: id, Target: member})
			continue
		}
		b.addEdge(Edge{Source: id, Target: member, Kind: EdgeTopic, Provenance: ProvenanceExtracted})
	}
	b.addRelated(id, facts)
	if facts.Parent == "" {
		return
	}
	parent := topics.Path(facts.Parent)
	if parent == id || b.files[parent].Kind != KindTopic {
		b.result.broken = append(b.result.broken, BrokenLink{Source: id, Target: parent})
		return
	}
	b.addEdge(Edge{Source: id, Target: parent, Kind: EdgeParent, Provenance: ProvenanceExtracted})
}

func (b *builder) addRelated(id string, facts fileFacts) {
	for _, relation := range facts.Related {
		other := topics.Path(relation.Slug)
		if other == id || b.files[other].Kind != KindTopic {
			b.result.broken = append(b.result.broken, BrokenLink{Source: id, Target: other})
			continue
		}
		if id > other && slices.ContainsFunc(b.files[other].Related, func(back relationFact) bool { return topics.Path(back.Slug) == id }) {
			continue
		}
		b.addEdge(Edge{Source: min(id, other), Target: max(id, other), Kind: EdgeRelated, Provenance: ProvenanceExtracted, Reason: relation.Reason})
	}
}

func (b *builder) topicIndex(ids []string) (map[string]int, map[string][]string) {
	members := map[string]int{}
	topicsOf := map[string][]string{}
	for _, id := range ids {
		topicsOf[id] = []string{}
	}
	for _, edge := range b.result.edges {
		if edge.Kind != EdgeTopic {
			continue
		}
		members[edge.Source]++
		topicsOf[edge.Target] = append(topicsOf[edge.Target], b.files[edge.Source].Name)
	}
	for _, slugs := range topicsOf {
		slices.Sort(slugs)
	}
	return members, topicsOf
}

func (b *builder) addEdge(edge Edge) {
	key := edge
	key.CrossProject, key.Ambiguous = false, false
	if b.edgeSeen[key] {
		return
	}
	b.edgeSeen[key] = true
	b.result.edges = append(b.result.edges, edge)
}

func (b *builder) addLinks(id string, facts fileFacts) {
	for _, slug := range facts.Links {
		targets, cross := b.lookup.resolve(facts.Project, slug)
		if len(targets) == 0 {
			b.result.broken = append(b.result.broken, BrokenLink{Source: id, Target: slug})
			continue
		}
		targets = slices.DeleteFunc(slices.Clone(targets), func(target string) bool { return target == id })
		for _, target := range targets {
			b.addEdge(Edge{Source: id, Target: target, Kind: EdgeLink, Provenance: ProvenanceExtracted, CrossProject: cross, Ambiguous: len(targets) > 1})
		}
	}
}

func (b *builder) addIndex(id string, facts fileFacts) {
	b.indexed[facts.Project] = map[string]bool{}
	for _, target := range facts.IndexTargets {
		if targetFacts, ok := b.files[target]; !ok || targetFacts.Kind != KindMemory {
			b.result.gaps = append(b.result.gaps, IndexGap{Project: facts.Project, Kind: GapDangling, Path: target})
			continue
		}
		b.indexed[facts.Project][target] = true
		b.addEdge(Edge{Source: id, Target: target, Kind: EdgeIndex, Provenance: ProvenanceExtracted})
	}
}

func (b *builder) linkProjects() map[string]map[string]bool {
	projects := map[string]map[string]bool{}
	for _, edge := range b.result.edges {
		if edge.Kind != EdgeLink {
			continue
		}
		source, target := b.files[edge.Source], b.files[edge.Target]
		if source.Project == "" || source.Project == target.Project {
			continue
		}
		if projects[edge.Target] == nil {
			projects[edge.Target] = map[string]bool{}
		}
		projects[edge.Target][source.Project] = true
	}
	return projects
}

func (b *builder) addNodes(ids []string) {
	in, out, brokenCount := map[string]int{}, map[string]int{}, map[string]int{}
	for _, edge := range b.result.edges {
		if edge.Kind == EdgeLink {
			out[edge.Source]++
			in[edge.Target]++
		}
	}
	for _, link := range b.result.broken {
		brokenCount[link.Source]++
	}
	linkProjects := b.linkProjects()
	members, topicsOf := b.topicIndex(ids)

	for _, id := range ids {
		facts := b.files[id]
		node := Node{
			ID: id, Kind: facts.Kind, Project: facts.Project, Name: facts.Name, Type: facts.Type,
			Description: facts.Description, Bytes: facts.Bytes, Lines: facts.Lines, LastCommit: facts.LastCommit,
			Scoped: facts.Scoped, InDegree: in[id], OutDegree: out[id], BrokenLinks: brokenCount[id],
			Topics: topicsOf[id], Members: members[id], Parent: facts.Parent, Depth: -1,
		}
		b.result.linking[id] = len(linkProjects[id])
		if facts.Kind == KindMemory {
			node.Orphan = in[id] == 0 && out[id] == 0
			node.PromotionCandidate = b.result.linking[id] >= 2
			node.Indexed = b.indexed[facts.Project][id]
			if !node.Indexed {
				b.result.gaps = append(b.result.gaps, IndexGap{Project: facts.Project, Kind: GapUnindexed, Path: id})
			}
		}
		b.result.nodes = append(b.result.nodes, node)
	}
	b.addHierarchy()
}

func topicChain(start string, parentOf map[string]string) []string {
	chain := []string{start}
	seen := map[string]bool{start: true}
	for current := start; ; {
		parent, ok := parentOf[current]
		if !ok || seen[parent] {
			return chain
		}
		seen[parent] = true
		chain = append(chain, parent)
		current = parent
	}
}

type hierarchy struct {
	parentOf map[string]string
	children map[string]int
	own      map[string][]string
	topicsOf map[string][]string
	depth    map[string]int
	subtree  map[string]map[string]bool
}

func (b *builder) newHierarchy() hierarchy {
	h := hierarchy{
		parentOf: map[string]string{},
		children: map[string]int{},
		own:      map[string][]string{},
		topicsOf: map[string][]string{},
		depth:    map[string]int{},
		subtree:  map[string]map[string]bool{},
	}
	for _, edge := range b.result.edges {
		if edge.Kind == EdgeParent {
			h.parentOf[edge.Source] = edge.Target
			h.children[edge.Target]++
		}
		if edge.Kind == EdgeTopic {
			h.own[edge.Source] = append(h.own[edge.Source], edge.Target)
			h.topicsOf[edge.Target] = append(h.topicsOf[edge.Target], edge.Source)
		}
	}
	for _, node := range b.result.nodes {
		if node.Kind == KindTopic {
			h.addTopic(node.ID)
		}
	}
	return h
}

func (h hierarchy) addTopic(id string) {
	chain := topicChain(id, h.parentOf)
	h.depth[id] = len(chain) - 1
	for _, ancestor := range chain {
		if h.subtree[ancestor] == nil {
			h.subtree[ancestor] = map[string]bool{}
		}
		for _, member := range h.own[id] {
			h.subtree[ancestor][member] = true
		}
	}
}

func (b *builder) addHierarchy() {
	h := b.newHierarchy()
	for i := range b.result.nodes {
		node := &b.result.nodes[i]
		if node.Kind == KindTopic {
			node.Depth = h.depth[node.ID]
			node.Total = len(h.subtree[node.ID])
			node.Children = h.children[node.ID]
		}
		if node.Kind == KindMemory {
			for _, topic := range h.topicsOf[node.ID] {
				node.Depth = max(node.Depth, h.depth[topic]+1)
			}
		}
	}
}

func buildGraph(files map[string]fileFacts) built {
	ids := slices.Sorted(maps.Keys(files))
	b := builder{
		files:  files,
		lookup: newLookup(files, ids),
		result: built{
			nodes:   []Node{},
			edges:   []Edge{},
			broken:  []BrokenLink{},
			gaps:    []IndexGap{},
			linking: map[string]int{},
		},
		edgeSeen: map[Edge]bool{},
		indexed:  map[string]map[string]bool{},
	}

	for _, id := range ids {
		b.addLinks(id, files[id])
		if files[id].Kind == KindIndex {
			b.addIndex(id, files[id])
		}
		if files[id].Kind == KindTopic {
			b.addTopic(id, files[id])
		}
	}
	b.addNodes(ids)

	slices.SortFunc(b.result.edges, compareEdges)
	slices.SortFunc(b.result.broken, func(x, y BrokenLink) int {
		return cmp.Or(strings.Compare(x.Source, y.Source), strings.Compare(x.Target, y.Target))
	})
	slices.SortFunc(b.result.gaps, func(x, y IndexGap) int {
		return cmp.Or(strings.Compare(x.Project, y.Project), strings.Compare(string(x.Kind), string(y.Kind)), strings.Compare(x.Path, y.Path))
	})
	return b.result
}
