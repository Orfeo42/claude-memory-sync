package topics

import (
	"slices"
)

func (a *applier) pair(op Op) (Topic, Topic, string) {
	if len(op.From) != 1 {
		return Topic{}, Topic{}, reasonNoTopic
	}
	first, ok := a.topics[op.Slug]
	second, secondOK := a.topics[op.From[0]]
	if !ok || !secondOK {
		return Topic{}, Topic{}, reasonNoTopic
	}
	if first.Slug == second.Slug {
		return Topic{}, Topic{}, reasonSameTopic
	}
	return first, second, ""
}

func (a *applier) applyRelate(op Op) string {
	first, second, reason := a.pair(op)
	if reason != "" {
		return reason
	}
	if !validText(op.Reason, maxDescriptionLen) {
		return reasonRelation
	}
	if first.Parent == second.Slug || second.Parent == first.Slug {
		return reasonHierarchy
	}

	changed := setRelation(&first, second.Slug, op.Reason)
	changed = setRelation(&second, first.Slug, op.Reason) || changed
	a.topics[first.Slug] = first
	a.topics[second.Slug] = second
	if changed {
		a.result.Related++
	}
	return ""
}

func (a *applier) applyUnrelate(op Op) string {
	first, second, reason := a.pair(op)
	if reason != "" {
		return reason
	}

	changed := removeRelation(&first, second.Slug)
	changed = removeRelation(&second, first.Slug) || changed
	a.topics[first.Slug] = first
	a.topics[second.Slug] = second
	if changed {
		a.result.Unrelated++
	}
	return ""
}

func setRelation(topic *Topic, other, reason string) bool {
	related := slices.Clone(topic.Related)
	index := slices.IndexFunc(related, func(relation Relation) bool { return relation.Slug == other })
	if index >= 0 && related[index].Reason == reason {
		return false
	}
	if index >= 0 {
		related = slices.Delete(related, index, index+1)
	}
	topic.Related = normalizedRelations(append(related, Relation{Slug: other, Reason: reason}))
	return true
}

func removeRelation(topic *Topic, other string) bool {
	before := len(topic.Related)
	topic.Related = slices.DeleteFunc(slices.Clone(topic.Related), func(relation Relation) bool { return relation.Slug == other })
	return len(topic.Related) != before
}

func (a *applier) absorb(keep *Topic, merged Topic, from []string) {
	keep.Entries = append(keep.Entries, merged.Entries...)
	for _, fact := range merged.Facts {
		keep.Facts = mergeFact(keep.Facts, fact)
	}
	for _, relation := range merged.Related {
		other, ok := a.topics[relation.Slug]
		if !ok || relation.Slug == keep.Slug || slices.Contains(from, relation.Slug) {
			continue
		}
		if !slices.ContainsFunc(keep.Related, func(existing Relation) bool { return existing.Slug == relation.Slug }) {
			setRelation(keep, relation.Slug, relation.Reason)
		}
		if !slices.ContainsFunc(other.Related, func(existing Relation) bool { return existing.Slug == keep.Slug }) {
			setRelation(&other, keep.Slug, relation.Reason)
			a.topics[relation.Slug] = other
		}
	}
}

func mergeFact(facts []Fact, add Fact) []Fact {
	index := slices.IndexFunc(facts, func(fact Fact) bool { return fact.Text == add.Text })
	if index < 0 {
		return append(facts, Fact{Text: add.Text, Sources: slices.Clone(add.Sources)})
	}
	facts = slices.Clone(facts)
	facts[index].Sources = appendUnique(slices.Clone(facts[index].Sources), add.Sources...)
	return facts
}
