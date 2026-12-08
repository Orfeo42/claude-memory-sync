package topics

import (
	"fmt"
	"slices"
	"strings"
)

const (
	maxFactLen = 600
	minLiftOps = 2

	reasonTarget      = "topic not allowed"
	reasonIndex       = "fact index out of range"
	reasonFactTaken   = "fact already changed by this plan"
	reasonFactText    = "invalid fact text"
	reasonNoValidSrc  = "no valid source"
	reasonLiftFrom    = "lift needs facts from at least 2 topics"
	reasonLiftBelow   = "lift source is not below the target topic"
	factSourcesJoiner = ", "
)

type FactScope struct {
	Targets []string
	Sources []string
}

type FactResult struct {
	Added    int        `json:"added"`
	Sourced  int        `json:"sourced"`
	Replaced int        `json:"replaced"`
	Dropped  int        `json:"dropped"`
	Lifted   int        `json:"lifted"`
	Rejected []Rejected `json:"rejected"`
	Paths    []string   `json:"paths"`
}

func (r FactResult) Changed() bool {
	return len(r.Paths) > 0
}

func (r FactResult) Summary() string {
	return fmt.Sprintf("facts: %d added, %d sourced, %d replaced, %d dropped, %d lifted",
		r.Added, r.Sourced, r.Replaced, r.Dropped, r.Lifted)
}

type factSlot struct {
	fact    Fact
	dropped bool
}

type placement int

const (
	placedNew placement = iota
	placedMerged
	placedSame
)

type factApplier struct {
	*store
	scope    FactScope
	result   *FactResult
	slots    map[string][]factSlot
	original map[string]int
	claimed  map[FactRef]bool
}

func ApplyFacts(workDir string, ops []FactOp, scope FactScope) (FactResult, error) {
	s, err := openStore(workDir)
	if err != nil {
		return FactResult{}, err
	}
	defer s.root.Close()

	result := FactResult{Rejected: []Rejected{}}
	a := &factApplier{
		store:    s,
		scope:    scope,
		result:   &result,
		slots:    map[string][]factSlot{},
		original: map[string]int{},
		claimed:  map[FactRef]bool{},
	}
	for slug, topic := range s.topics {
		for _, fact := range topic.Facts {
			a.slots[slug] = append(a.slots[slug], factSlot{fact: Fact{Text: fact.Text, Sources: slices.Clone(fact.Sources)}})
		}
		a.original[slug] = len(topic.Facts)
	}

	for _, op := range ops {
		if reason := a.apply(op); reason != "" {
			result.Rejected = append(result.Rejected, Rejected{Op: renderFact(op), Reason: reason})
		}
	}
	a.commit()

	paths, err := s.finish()
	if err != nil {
		return FactResult{}, err
	}
	result.Paths = paths
	return result, nil
}

func renderFact(op FactOp) string {
	switch op.Kind {
	case FactAdd:
		return "FACT: " + op.Slug
	case FactSource:
		return fmt.Sprintf("FACT-SOURCE: %s#%d <= %s", op.Slug, op.Index, strings.Join(op.Sources, factSourcesJoiner))
	case FactReplace:
		return fmt.Sprintf("FACT-REPLACE: %s#%d", op.Slug, op.Index)
	case FactDrop:
		return fmt.Sprintf("FACT-DROP: %s#%d", op.Slug, op.Index)
	case FactLift:
		refs := make([]string, 0, len(op.From))
		for _, ref := range op.From {
			refs = append(refs, fmt.Sprintf("%s#%d", ref.Slug, ref.Index))
		}
		return "FACT-LIFT: " + op.Slug + " <= " + strings.Join(refs, factSourcesJoiner)
	}
	return "unknown: " + string(op.Kind)
}

func (a *factApplier) apply(op FactOp) string {
	switch op.Kind {
	case FactAdd:
		return a.applyAdd(op)
	case FactSource:
		return a.applySource(op)
	case FactReplace:
		return a.applyReplace(op)
	case FactDrop:
		return a.applyDrop(op)
	case FactLift:
		return a.applyLift(op)
	}
	return reasonUnknownOp
}

func (a *factApplier) commit() {
	for slug, slots := range a.slots {
		topic := a.topics[slug]
		topic.Facts = nil
		for _, slot := range slots {
			if !slot.dropped {
				topic.Facts = append(topic.Facts, slot.fact)
			}
		}
		a.topics[slug] = topic
	}
}

func (a *factApplier) checkTarget(slug string) string {
	if _, ok := a.topics[slug]; !ok {
		return reasonNoTopic
	}
	if len(a.scope.Targets) > 0 && !slices.Contains(a.scope.Targets, slug) {
		return reasonTarget
	}
	return ""
}

func (a *factApplier) checkFact(ref FactRef) string {
	if _, ok := a.topics[ref.Slug]; !ok {
		return reasonNoTopic
	}
	if ref.Index < 1 || ref.Index > a.original[ref.Slug] {
		return reasonIndex
	}
	if a.claimed[ref] {
		return reasonFactTaken
	}
	return ""
}

func (a *factApplier) validSource(source string) bool {
	match := entryPathPattern.FindStringSubmatch(source)
	if match == nil || match[1] == indexFile {
		return false
	}
	if len(a.scope.Sources) > 0 && !slices.Contains(a.scope.Sources, source) {
		return false
	}
	return a.exists(source)
}

func (a *factApplier) validSources(sources []string) []string {
	var valid []string
	for _, source := range sources {
		if a.validSource(source) {
			valid = append(valid, source)
		}
	}
	return normalized(valid)
}

func factKey(text string) string {
	return strings.ToLower(oneLine(text))
}

func (a *factApplier) place(slug string, fact Fact) placement {
	slots := a.slots[slug]
	index := slices.IndexFunc(slots, func(slot factSlot) bool {
		return !slot.dropped && factKey(slot.fact.Text) == factKey(fact.Text)
	})
	if index < 0 {
		a.slots[slug] = append(slots, factSlot{fact: Fact{Text: oneLine(fact.Text), Sources: normalized(fact.Sources)}})
		return placedNew
	}

	merged := normalized(append(slices.Clone(slots[index].fact.Sources), fact.Sources...))
	if len(merged) == len(slots[index].fact.Sources) {
		return placedSame
	}
	slots[index].fact.Sources = merged
	return placedMerged
}

func (a *factApplier) applyAdd(op FactOp) string {
	if reason := a.checkTarget(op.Slug); reason != "" {
		return reason
	}
	if !validText(op.Text, maxFactLen) {
		return reasonFactText
	}
	sources := a.validSources(op.Sources)
	if len(sources) == 0 {
		return reasonNoValidSrc
	}

	switch a.place(op.Slug, Fact{Text: op.Text, Sources: sources}) {
	case placedNew:
		a.result.Added++
	case placedMerged:
		a.result.Sourced++
	case placedSame:
	}
	return ""
}

func (a *factApplier) applySource(op FactOp) string {
	ref := FactRef{Slug: op.Slug, Index: op.Index}
	if reason := a.checkTarget(op.Slug); reason != "" {
		return reason
	}
	if reason := a.checkFact(ref); reason != "" {
		return reason
	}
	sources := a.validSources(op.Sources)
	if len(sources) == 0 {
		return reasonNoValidSrc
	}

	a.claimed[ref] = true
	slot := &a.slots[op.Slug][op.Index-1]
	merged := normalized(append(slices.Clone(slot.fact.Sources), sources...))
	if len(merged) == len(slot.fact.Sources) {
		return ""
	}
	slot.fact.Sources = merged
	a.result.Sourced++
	return ""
}

func (a *factApplier) applyReplace(op FactOp) string {
	ref := FactRef{Slug: op.Slug, Index: op.Index}
	if reason := a.checkTarget(op.Slug); reason != "" {
		return reason
	}
	if reason := a.checkFact(ref); reason != "" {
		return reason
	}
	if !validText(op.Text, maxFactLen) {
		return reasonFactText
	}
	sources := a.validSources(op.Sources)
	if len(op.Sources) > 0 && len(sources) == 0 {
		return reasonNoValidSrc
	}

	a.claimed[ref] = true
	slot := &a.slots[op.Slug][op.Index-1]
	slot.fact = Fact{Text: oneLine(op.Text), Sources: normalized(append(slices.Clone(slot.fact.Sources), sources...))}
	a.result.Replaced++
	return ""
}

func (a *factApplier) applyDrop(op FactOp) string {
	ref := FactRef{Slug: op.Slug, Index: op.Index}
	if reason := a.checkTarget(op.Slug); reason != "" {
		return reason
	}
	if reason := a.checkFact(ref); reason != "" {
		return reason
	}

	a.claimed[ref] = true
	a.slots[op.Slug][op.Index-1].dropped = true
	a.result.Dropped++
	return ""
}

func (a *factApplier) liftSources(op FactOp) ([]string, string) {
	if len(op.From) < minLiftOps {
		return nil, reasonLiftFrom
	}

	var sources []string
	seen := map[FactRef]bool{}
	for _, ref := range op.From {
		if reason := a.checkFact(ref); reason != "" {
			return nil, reason
		}
		if seen[ref] {
			return nil, reasonFactTaken
		}
		seen[ref] = true
		if ref.Slug == op.Slug || !reaches(a.topics, ref.Slug, op.Slug) {
			return nil, reasonLiftBelow
		}
		sources = append(sources, a.slots[ref.Slug][ref.Index-1].fact.Sources...)
	}

	distinct := map[string]bool{}
	for _, ref := range op.From {
		distinct[ref.Slug] = true
	}
	if len(distinct) < minLiftOps {
		return nil, reasonLiftFrom
	}
	return normalized(sources), ""
}

func (a *factApplier) applyLift(op FactOp) string {
	if reason := a.checkTarget(op.Slug); reason != "" {
		return reason
	}
	if !validText(op.Text, maxFactLen) {
		return reasonFactText
	}
	sources, reason := a.liftSources(op)
	if reason != "" {
		return reason
	}

	for _, ref := range op.From {
		a.claimed[ref] = true
		a.slots[ref.Slug][ref.Index-1].dropped = true
	}
	a.place(op.Slug, Fact{Text: op.Text, Sources: sources})
	a.result.Lifted++
	return ""
}
