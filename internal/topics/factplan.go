package topics

import (
	"fmt"
	"strconv"
	"strings"
)

const (
	factPrefix        = "===FACT: "
	factSourcePrefix  = "===FACT-SOURCE: "
	factReplacePrefix = "===FACT-REPLACE: "
	factDropPrefix    = "===FACT-DROP: "
	factLiftPrefix    = "===FACT-LIFT: "
	sourcesPrefix     = "sources:"
	markerOpen        = "==="
)

const (
	ErrUnknownMarker  planError = "unknown marker"
	ErrStrayText      planError = "text outside a block"
	ErrMissingSources planError = "fact without sources"
)

type FactOpKind string

const (
	FactAdd     FactOpKind = "add"
	FactSource  FactOpKind = "source"
	FactReplace FactOpKind = "replace"
	FactDrop    FactOpKind = "drop"
	FactLift    FactOpKind = "lift"
)

type FactRef struct {
	Slug  string
	Index int
}

type FactOp struct {
	Kind    FactOpKind
	Slug    string
	Index   int
	Text    string
	Sources []string
	From    []FactRef
}

type factParser struct {
	ops   []FactOp
	open  *FactOp
	lines []string
}

func ParseFactPlan(text string) ([]FactOp, error) {
	p := &factParser{}
	for line := range strings.Lines(text) {
		if err := p.handle(strings.TrimSpace(line)); err != nil {
			return nil, err
		}
	}
	if p.open != nil {
		return nil, fmt.Errorf("topics: %s: %w", p.open.Slug, ErrUnterminatedBlock)
	}
	return p.ops, nil
}

func (p *factParser) handle(line string) error {
	if p.open != nil {
		return p.handleBlock(line)
	}
	if line == "" || line == nothingMarker {
		return nil
	}
	if !strings.HasPrefix(line, markerOpen) {
		return fmt.Errorf("topics: text %q: %w", line, ErrStrayText)
	}

	op, err := parseFactMarker(line)
	if err != nil {
		return err
	}
	if op.Kind == FactAdd || op.Kind == FactReplace || op.Kind == FactLift {
		p.open = &op
		return nil
	}
	p.ops = append(p.ops, op)
	return nil
}

func (p *factParser) handleBlock(line string) error {
	if line != endMarker {
		p.lines = append(p.lines, line)
		return nil
	}

	op := *p.open
	lines := p.lines
	p.open, p.lines = nil, nil
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}

	list, found := "", false
	if op.Kind != FactLift && len(lines) > 0 {
		list, found = strings.CutPrefix(lines[len(lines)-1], sourcesPrefix)
	}
	if found {
		sources, err := parseList(list, sourcesPrefix+list)
		if err != nil {
			return err
		}
		op.Sources = sources
		lines = lines[:len(lines)-1]
	}
	if op.Kind == FactAdd && !found {
		return fmt.Errorf("topics: %s: %w", op.Slug, ErrMissingSources)
	}

	op.Text = strings.Join(strings.Fields(strings.Join(lines, " ")), " ")
	p.ops = append(p.ops, op)
	return nil
}

func parseFactMarker(line string) (FactOp, error) {
	switch {
	case strings.HasPrefix(line, factPrefix):
		return parseFactAdd(line)
	case strings.HasPrefix(line, factSourcePrefix):
		return parseFactSource(line)
	case strings.HasPrefix(line, factReplacePrefix):
		return parseFactRef(line, factReplacePrefix, FactReplace)
	case strings.HasPrefix(line, factDropPrefix):
		return parseFactRef(line, factDropPrefix, FactDrop)
	case strings.HasPrefix(line, factLiftPrefix):
		return parseFactLift(line)
	}
	return FactOp{}, fmt.Errorf("topics: marker %q: %w", line, ErrUnknownMarker)
}

func parseFactAdd(line string) (FactOp, error) {
	body, err := markerBody(line, factPrefix)
	if err != nil || body == "" {
		return FactOp{}, malformed(line)
	}
	return FactOp{Kind: FactAdd, Slug: body}, nil
}

func parseFactSource(line string) (FactOp, error) {
	body, err := markerBody(line, factSourcePrefix)
	if err != nil {
		return FactOp{}, err
	}
	target, list, ok := strings.Cut(body, "<=")
	if !ok {
		return FactOp{}, malformed(line)
	}
	ref, ok := parseFactRefText(strings.TrimSpace(target))
	if !ok {
		return FactOp{}, malformed(line)
	}
	sources, err := parseList(list, line)
	if err != nil {
		return FactOp{}, err
	}
	return FactOp{Kind: FactSource, Slug: ref.Slug, Index: ref.Index, Sources: sources}, nil
}

func parseFactRef(line, prefix string, kind FactOpKind) (FactOp, error) {
	body, err := markerBody(line, prefix)
	if err != nil {
		return FactOp{}, err
	}
	ref, ok := parseFactRefText(body)
	if !ok {
		return FactOp{}, malformed(line)
	}
	return FactOp{Kind: kind, Slug: ref.Slug, Index: ref.Index}, nil
}

func parseFactLift(line string) (FactOp, error) {
	body, err := markerBody(line, factLiftPrefix)
	if err != nil {
		return FactOp{}, err
	}
	slug, list, ok := strings.Cut(body, "<=")
	slug = strings.TrimSpace(slug)
	if !ok || slug == "" {
		return FactOp{}, malformed(line)
	}

	var from []FactRef
	for part := range strings.SplitSeq(list, ",") {
		ref, ok := parseFactRefText(strings.TrimSpace(part))
		if !ok {
			return FactOp{}, malformed(line)
		}
		from = append(from, ref)
	}
	return FactOp{Kind: FactLift, Slug: slug, From: from}, nil
}

func parseFactRefText(text string) (FactRef, bool) {
	slug, number, ok := strings.Cut(text, "#")
	index, err := strconv.Atoi(number)
	if !ok || slug == "" || err != nil || index < 1 {
		return FactRef{}, false
	}
	return FactRef{Slug: slug, Index: index}, true
}

func parseList(list, line string) ([]string, error) {
	var items []string
	for part := range strings.SplitSeq(list, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			return nil, malformed(line)
		}
		items = append(items, part)
	}
	return items, nil
}
