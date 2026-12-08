package topics

import (
	"bufio"
	"fmt"
	"io"
	"strings"
)

const (
	topicPrefix       = "===TOPIC: "
	linkPrefix        = "===LINK: "
	unlinkPrefix      = "===UNLINK: "
	topicMergePrefix  = "===TOPIC-MERGE: "
	topicParentPrefix = "===TOPIC-PARENT: "
	relinkPrefix      = "===RELINK: "
	relatePrefix      = "===RELATE: "
	unrelatePrefix    = "===UNRELATE: "
	markerSuffix      = "==="
	endMarker         = "===END==="
	nothingMarker     = "NOTHING"
	noParent          = "none"
)

type planError string

func (e planError) Error() string { return string(e) }

const (
	ErrUnterminatedBlock planError = "unterminated topic block"
	ErrMalformedMarker   planError = "malformed marker"
)

type OpKind string

const (
	OpTopic  OpKind = "topic"
	OpLink   OpKind = "link"
	OpUnlink OpKind = "unlink"
	OpMerge  OpKind = "merge"
	OpParent OpKind = "parent"
	OpRelink OpKind = "relink"

	OpRelate   OpKind = "relate"
	OpUnrelate OpKind = "unrelate"
)

type Op struct {
	Kind        OpKind
	Slug        string
	Description string
	Entry       string
	From        []string
	Parent      string
	Reason      string
}

type Plan struct {
	Ops     []Op
	Nothing bool
}

type parser struct {
	plan       Plan
	open       *Op
	lines      []string
	sawNothing bool
}

func ParsePlan(r io.Reader) (Plan, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	p := &parser{}
	for scanner.Scan() {
		if err := p.handle(strings.TrimRight(scanner.Text(), " \t")); err != nil {
			return Plan{}, err
		}
	}
	if err := scanner.Err(); err != nil {
		return Plan{}, fmt.Errorf("topics: scan input: %w", err)
	}
	if p.open != nil {
		return Plan{}, fmt.Errorf("topics: %s: %w", p.open.Slug, ErrUnterminatedBlock)
	}

	p.plan.Nothing = p.sawNothing && len(p.plan.Ops) == 0
	return p.plan, nil
}

func (p *parser) handle(line string) error {
	if p.open != nil {
		if line != endMarker {
			p.lines = append(p.lines, line)
			return nil
		}
		text := strings.Join(strings.Fields(strings.Join(p.lines, " ")), " ")
		if p.open.Kind == OpRelate {
			p.open.Reason = text
		} else {
			p.open.Description = text
		}
		p.plan.Ops = append(p.plan.Ops, *p.open)
		p.open = nil
		p.lines = nil
		return nil
	}
	if line == nothingMarker {
		p.sawNothing = true
		return nil
	}

	op, ok, err := parseMarker(line)
	if err != nil || !ok {
		return err
	}
	if op.Kind == OpTopic || op.Kind == OpRelate {
		p.open = &op
		return nil
	}
	p.plan.Ops = append(p.plan.Ops, op)
	return nil
}

func malformed(line string) error {
	return fmt.Errorf("topics: marker %q: %w", line, ErrMalformedMarker)
}

func markerBody(line, prefix string) (string, error) {
	body, ok := strings.CutSuffix(strings.TrimPrefix(line, prefix), markerSuffix)
	if !ok {
		return "", malformed(line)
	}
	return strings.TrimSpace(body), nil
}

func parseMarker(line string) (Op, bool, error) {
	var op Op
	var err error
	switch {
	case strings.HasPrefix(line, topicPrefix):
		op, err = parseTopic(line)
	case strings.HasPrefix(line, linkPrefix):
		op, err = parseEntryTarget(line, linkPrefix, OpLink)
	case strings.HasPrefix(line, unlinkPrefix):
		op, err = parseEntryTarget(line, unlinkPrefix, OpUnlink)
	case strings.HasPrefix(line, topicMergePrefix):
		op, err = parseMerge(line)
	case strings.HasPrefix(line, topicParentPrefix):
		op, err = parseParent(line)
	case strings.HasPrefix(line, relinkPrefix):
		op, err = parseRelink(line)
	case strings.HasPrefix(line, relatePrefix):
		op, err = parsePair(line, relatePrefix, OpRelate)
	case strings.HasPrefix(line, unrelatePrefix):
		op, err = parsePair(line, unrelatePrefix, OpUnrelate)
	default:
		return Op{}, false, nil
	}
	return op, err == nil, err
}

func parseTopic(line string) (Op, error) {
	body, err := markerBody(line, topicPrefix)
	if err != nil || body == "" {
		return Op{}, malformed(line)
	}
	return Op{Kind: OpTopic, Slug: body}, nil
}

func parseEntryTarget(line, prefix string, kind OpKind) (Op, error) {
	body, err := markerBody(line, prefix)
	if err != nil {
		return Op{}, err
	}
	entry, slug, ok := strings.Cut(body, "=>")
	entry, slug = strings.TrimSpace(entry), strings.TrimSpace(slug)
	if !ok || entry == "" || slug == "" {
		return Op{}, malformed(line)
	}
	return Op{Kind: kind, Entry: entry, Slug: slug}, nil
}

func parseMerge(line string) (Op, error) {
	body, err := markerBody(line, topicMergePrefix)
	if err != nil {
		return Op{}, err
	}
	keep, sources, ok := strings.Cut(body, "<=")
	keep = strings.TrimSpace(keep)
	if !ok || keep == "" {
		return Op{}, malformed(line)
	}

	var from []string
	for name := range strings.SplitSeq(sources, ",") {
		name = strings.TrimSpace(name)
		if name == "" {
			return Op{}, malformed(line)
		}
		from = append(from, name)
	}
	return Op{Kind: OpMerge, Slug: keep, From: from}, nil
}

func parseParent(line string) (Op, error) {
	body, err := markerBody(line, topicParentPrefix)
	if err != nil {
		return Op{}, err
	}
	slug, parent, ok := strings.Cut(body, "=>")
	slug, parent = strings.TrimSpace(slug), strings.TrimSpace(parent)
	if !ok || slug == "" || parent == "" {
		return Op{}, malformed(line)
	}
	if parent == noParent {
		parent = ""
	}
	return Op{Kind: OpParent, Slug: slug, Parent: parent}, nil
}

func parseRelink(line string) (Op, error) {
	body, err := markerBody(line, relinkPrefix)
	if err != nil {
		return Op{}, err
	}
	entry, rest, ok := strings.Cut(body, " : ")
	if !ok {
		return Op{}, malformed(line)
	}
	from, to, ok := strings.Cut(rest, "=>")
	entry, from, to = strings.TrimSpace(entry), strings.TrimSpace(from), strings.TrimSpace(to)
	if !ok || entry == "" || from == "" || to == "" {
		return Op{}, malformed(line)
	}
	return Op{Kind: OpRelink, Entry: entry, From: []string{from}, Slug: to}, nil
}

func parsePair(line, prefix string, kind OpKind) (Op, error) {
	body, err := markerBody(line, prefix)
	if err != nil {
		return Op{}, err
	}
	first, second, ok := strings.Cut(body, "<=>")
	first, second = strings.TrimSpace(first), strings.TrimSpace(second)
	if !ok || first == "" || second == "" {
		return Op{}, malformed(line)
	}
	return Op{Kind: kind, Slug: first, From: []string{second}}, nil
}
