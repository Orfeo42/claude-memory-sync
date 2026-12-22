package topics

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"claude-memory-sync/internal/guardrails"
	"claude-memory-sync/internal/layout"
)

const (
	maxDescriptionLen = 200

	reasonSlug        = "invalid slug"
	reasonDescription = "invalid description"
	reasonNoProject   = "no project"
	reasonEntryName   = "invalid entry name"
	reasonEntryPath   = "invalid entry path"
	reasonNoEntry     = "entry not found"
	reasonNoTopic     = "unknown topic"
	reasonNotMember   = "entry not in source topic"
	reasonSameTopic   = "topics are the same"
	reasonNoSources   = "no merged topics"
	reasonCycle       = "parent would create a cycle"
	reasonUnknownOp   = "unknown operation"
	reasonRelation    = "invalid relation reason"
	reasonHierarchy   = "topics already related by the hierarchy"
)

type Rejected struct {
	Op     string `json:"op"`
	Reason string `json:"reason"`
}

type Result struct {
	Created   []string   `json:"created"`
	Merged    []string   `json:"merged"`
	Deleted   []string   `json:"deleted"`
	Linked    int        `json:"linked"`
	Unlinked  int        `json:"unlinked"`
	Related   int        `json:"related"`
	Unrelated int        `json:"unrelated"`
	Rejected  []Rejected `json:"rejected"`
	Paths     []string   `json:"paths"`
}

func (r Result) Changed() bool {
	return len(r.Paths) > 0
}

func (r Result) Summary() string {
	counts := []struct {
		n    int
		one  string
		many string
	}{
		{r.Linked, "note linked to topics", "notes linked to topics"},
		{r.Unlinked, "note unlinked from topics", "notes unlinked from topics"},
		{len(r.Created), "topic created", "topics created"},
		{len(r.Merged), "topic merged", "topics merged"},
		{len(r.Deleted), "topic deleted", "topics deleted"},
		{r.Related, "topic relation added", "topic relations added"},
		{r.Unrelated, "topic relation removed", "topic relations removed"},
	}

	var parts []string
	for _, count := range counts {
		if count.n == 0 {
			continue
		}
		noun := count.many
		if count.n == 1 {
			noun = count.one
		}
		parts = append(parts, fmt.Sprintf("%d %s", count.n, noun))
	}
	if len(parts) == 0 {
		return "topic pages updated"
	}
	return strings.Join(parts, ", ")
}

type applier struct {
	*store
	project string
	result  *Result
}

func Apply(workDir, project string, ops []Op) (Result, error) {
	s, err := openStore(workDir)
	if err != nil {
		return Result{}, err
	}
	defer s.root.Close()

	result := Result{Created: []string{}, Merged: []string{}, Deleted: []string{}, Rejected: []Rejected{}}
	a := &applier{store: s, project: project, result: &result}
	for _, op := range ops {
		if reason := a.apply(op); reason != "" {
			result.Rejected = append(result.Rejected, Rejected{Op: render(op), Reason: reason})
		}
	}

	paths, err := s.finish()
	if err != nil {
		return Result{}, err
	}
	result.Paths = paths
	result.Created = slices.DeleteFunc(result.Created, func(slug string) bool {
		_, ok := s.topics[slug]
		return !ok
	})
	for _, slug := range s.deleted {
		if _, ok := s.origSlugs[slug]; ok {
			result.Deleted = append(result.Deleted, slug)
		}
	}
	return result, nil
}

func render(op Op) string {
	switch op.Kind {
	case OpTopic:
		return "TOPIC: " + op.Slug
	case OpLink:
		return "LINK: " + op.Entry + " => " + op.Slug
	case OpUnlink:
		return "UNLINK: " + op.Entry + " => " + op.Slug
	case OpMerge:
		return "TOPIC-MERGE: " + op.Slug + " <= " + strings.Join(op.From, ", ")
	case OpParent:
		return "TOPIC-PARENT: " + op.Slug + " => " + cmp.Or(op.Parent, noParent)
	case OpRelate:
		return "RELATE: " + op.Slug + " <=> " + strings.Join(op.From, ", ")
	case OpUnrelate:
		return "UNRELATE: " + op.Slug + " <=> " + strings.Join(op.From, ", ")
	case OpRelink:
		return "RELINK: " + op.Entry + " : " + strings.Join(op.From, ", ") + " => " + op.Slug
	}
	return "unknown: " + string(op.Kind)
}

func (a *applier) apply(op Op) string {
	switch op.Kind {
	case OpTopic:
		return a.applyTopic(op)
	case OpLink:
		return a.applyLink(op)
	case OpUnlink:
		return a.applyUnlink(op)
	case OpMerge:
		return a.applyMerge(op)
	case OpParent:
		return a.applyParent(op)
	case OpRelate:
		return a.applyRelate(op)
	case OpUnrelate:
		return a.applyUnrelate(op)
	case OpRelink:
		return a.applyRelink(op)
	}
	return reasonUnknownOp
}

func validText(text string, limit int) bool {
	content := []byte(text)
	return text != "" && utf8.RuneCountInString(text) <= limit && !strings.ContainsAny(text, "\r\n") &&
		guardrails.ScanSecrets(content) == nil && guardrails.ScanHidden(content) == nil
}

func (a *applier) applyTopic(op Op) string {
	if !ValidSlug(op.Slug) {
		return reasonSlug
	}
	if !validText(op.Description, maxDescriptionLen) {
		return reasonDescription
	}

	topic, ok := a.topics[op.Slug]
	if !ok {
		topic = Topic{Slug: op.Slug}
		a.result.Created = append(a.result.Created, op.Slug)
	}
	topic.Description = op.Description
	a.topics[op.Slug] = topic
	return ""
}

func (a *applier) entryPath(entry string) (string, string) {
	if a.project == "" {
		return "", reasonNoProject
	}
	entryPath := layout.Note(a.project, entry)
	place := layout.Classify(entryPath)
	if place.Kind != layout.KindNote || place.File != entry || strings.Contains(entry, "\\") {
		return "", reasonEntryName
	}
	if !a.exists(entryPath) {
		return "", reasonNoEntry
	}
	return entryPath, ""
}

func (a *applier) applyLink(op Op) string {
	entryPath, reason := a.entryPath(op.Entry)
	if reason != "" {
		return reason
	}
	topic, ok := a.topics[op.Slug]
	if !ok {
		return reasonNoTopic
	}
	if slices.Contains(topic.Entries, entryPath) {
		return ""
	}
	topic.Entries = normalized(append(slices.Clone(topic.Entries), entryPath))
	a.topics[op.Slug] = topic
	a.result.Linked++
	return ""
}

func (a *applier) applyUnlink(op Op) string {
	entryPath, reason := a.entryPath(op.Entry)
	if reason != "" {
		return reason
	}
	topic, ok := a.topics[op.Slug]
	if !ok {
		return reasonNoTopic
	}
	if !slices.Contains(topic.Entries, entryPath) {
		return ""
	}
	topic.Entries = slices.DeleteFunc(slices.Clone(topic.Entries), func(entry string) bool { return entry == entryPath })
	a.topics[op.Slug] = topic
	a.result.Unlinked++
	return ""
}

func (a *applier) applyRelink(op Op) string {
	if layout.Classify(op.Entry).Kind != layout.KindNote {
		return reasonEntryPath
	}
	if !a.exists(op.Entry) {
		return reasonNoEntry
	}
	if len(op.From) != 1 {
		return reasonNoTopic
	}
	source, ok := a.topics[op.From[0]]
	destination, destOK := a.topics[op.Slug]
	if !ok || !destOK {
		return reasonNoTopic
	}
	if source.Slug == destination.Slug {
		return reasonSameTopic
	}
	if !slices.Contains(source.Entries, op.Entry) {
		return reasonNotMember
	}

	source.Entries = slices.DeleteFunc(slices.Clone(source.Entries), func(entry string) bool { return entry == op.Entry })
	destination.Entries = normalized(append(slices.Clone(destination.Entries), op.Entry))
	a.topics[source.Slug] = source
	a.topics[destination.Slug] = destination
	a.result.Linked++
	a.result.Unlinked++
	return ""
}

func (a *applier) mergeReason(op Op) string {
	if _, ok := a.topics[op.Slug]; !ok {
		return reasonNoTopic
	}
	if len(op.From) == 0 {
		return reasonNoSources
	}
	for _, slug := range op.From {
		if _, ok := a.topics[slug]; !ok {
			return reasonNoTopic
		}
		if slug == op.Slug {
			return reasonSameTopic
		}
	}
	return ""
}

func (a *applier) applyMerge(op Op) string {
	if reason := a.mergeReason(op); reason != "" {
		return reason
	}

	keep := a.topics[op.Slug]
	for _, slug := range op.From {
		a.absorb(&keep, a.topics[slug], op.From)
		delete(a.topics, slug)
		a.result.Merged = append(a.result.Merged, slug)
	}
	keep.Entries = normalized(keep.Entries)
	if slices.Contains(op.From, keep.Parent) {
		keep.Parent = ""
	}
	for slug, child := range a.topics {
		if slices.Contains(op.From, child.Parent) {
			child.Parent = op.Slug
			a.topics[slug] = child
		}
	}
	a.topics[op.Slug] = keep
	if keep.Parent != "" && reaches(a.topics, keep.Parent, keep.Slug) {
		keep.Parent = ""
		a.topics[op.Slug] = keep
	}
	return ""
}

func (a *applier) applyParent(op Op) string {
	child, ok := a.topics[op.Slug]
	if !ok {
		return reasonNoTopic
	}
	if op.Parent != "" {
		if _, ok := a.topics[op.Parent]; !ok {
			return reasonNoTopic
		}
		if op.Parent == op.Slug || reaches(a.topics, op.Parent, op.Slug) {
			return reasonCycle
		}
	}
	child.Parent = op.Parent
	a.topics[op.Slug] = child
	return ""
}
