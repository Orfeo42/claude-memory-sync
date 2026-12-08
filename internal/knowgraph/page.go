package knowgraph

import (
	"cmp"
	"slices"
	"strings"

	"claude-memory-sync/internal/topics"
)

type pageBuilder struct {
	byID map[string]Node
}

func (p pageBuilder) ref(id string) PageRef {
	node, ok := p.byID[id]
	if !ok {
		return PageRef{ID: id, Name: stem(id, KindMemory)}
	}
	return PageRef{ID: id, Name: node.Name, Project: node.Project, Description: node.Description}
}

func (p pageBuilder) refs(ids []string) []PageRef {
	refs := make([]PageRef, 0, len(ids))
	for _, id := range ids {
		refs = append(refs, p.ref(id))
	}
	return refs
}

func buildPage(node Node, content []byte, nodes []Node, edges []Edge) *TopicPage {
	if node.Kind != KindTopic {
		return nil
	}
	topic, err := topics.Parse(node.Name, content)
	if err != nil {
		return &TopicPage{Related: []PageRelation{}, Facts: []PageFact{}, Children: []PageRef{}, Notes: []PageRef{}}
	}
	p := pageBuilder{byID: nodesByID(nodes)}
	page := TopicPage{
		Related:  make([]PageRelation, 0, len(topic.Related)),
		Facts:    make([]PageFact, 0, len(topic.Facts)),
		Children: []PageRef{},
		Notes:    p.refs(topic.Entries),
	}
	if topic.Parent != "" {
		parent := p.ref(topics.Path(topic.Parent))
		page.Parent = &parent
	}
	for _, relation := range topic.Related {
		page.Related = append(page.Related, PageRelation{PageRef: p.ref(topics.Path(relation.Slug)), Reason: relation.Reason})
	}
	for _, fact := range topic.Facts {
		page.Facts = append(page.Facts, PageFact{Text: fact.Text, Sources: p.refs(fact.Sources)})
	}
	for _, edge := range edges {
		if edge.Kind == EdgeParent && edge.Target == node.ID {
			page.Children = append(page.Children, p.ref(edge.Source))
		}
	}
	slices.SortFunc(page.Children, func(x, y PageRef) int {
		return cmp.Or(strings.Compare(x.Name, y.Name), strings.Compare(x.ID, y.ID))
	})
	return &page
}
