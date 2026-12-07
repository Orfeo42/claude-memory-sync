package dream

import (
	"bufio"
	"fmt"
	"io"
	"strings"

	"claude-memory-sync/internal/archive"
)

const (
	mergeMarkerPrefix   = "===MERGE: "
	mergeIntoPrefix     = "===MERGE-INTO: "
	moveMarkerPrefix    = "===MOVE: "
	archiveMarkerPrefix = "===ARCHIVE: "
	rewriteMarkerPrefix = "===REWRITE: "
	markerSuffix        = "==="
	endMarker           = "===END==="
	nothingMarker       = "NOTHING"
)

type planError string

func (e planError) Error() string { return string(e) }

const (
	ErrUnterminatedBlock planError = "unterminated merge block"
	ErrMalformedMarker   planError = "malformed marker"
)

type Kind string

const (
	KindMerge     Kind = "merge"
	KindMergeInto Kind = "merge-into"
	KindMove      Kind = "move"
	KindArchive   Kind = "archive"
	KindRewrite   Kind = "rewrite"
)

type Change struct {
	Kind    Kind
	File    string
	From    []string
	Content []byte
	Target  string
	Reason  archive.Reason
	Ref     string
}

type Plan struct {
	Changes []Change
	Nothing bool
}

type parser struct {
	plan       Plan
	open       *Change
	lines      []string
	sawNothing bool
}

func Parse(r io.Reader) (Plan, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	p := &parser{}
	for scanner.Scan() {
		if err := p.handle(strings.TrimRight(scanner.Text(), " \t")); err != nil {
			return Plan{}, err
		}
	}
	if err := scanner.Err(); err != nil {
		return Plan{}, fmt.Errorf("dream: scan input: %w", err)
	}
	if p.open != nil {
		return Plan{}, fmt.Errorf("dream: %s: %w", p.open.File, ErrUnterminatedBlock)
	}

	p.plan.Nothing = p.sawNothing && len(p.plan.Changes) == 0
	return p.plan, nil
}

func (p *parser) handle(line string) error {
	if p.open != nil {
		p.handleBlockLine(line)
		return nil
	}
	if line == nothingMarker {
		p.sawNothing = true
		return nil
	}

	change, err := parseMarker(line)
	if err != nil {
		return err
	}
	switch change.Kind {
	case KindMerge, KindMergeInto, KindRewrite:
		p.open = &change
	case KindMove, KindArchive:
		p.plan.Changes = append(p.plan.Changes, change)
	}
	return nil
}

func (p *parser) handleBlockLine(line string) {
	if line != endMarker {
		p.lines = append(p.lines, line)
		return
	}
	p.open.Content = []byte(strings.Join(p.lines, "\n") + "\n")
	p.plan.Changes = append(p.plan.Changes, *p.open)
	p.open = nil
	p.lines = nil
}

func parseMarker(line string) (Change, error) {
	switch {
	case strings.HasPrefix(line, mergeMarkerPrefix):
		return parseMerge(line)
	case strings.HasPrefix(line, mergeIntoPrefix):
		return parseFileTarget(line, mergeIntoPrefix, KindMergeInto)
	case strings.HasPrefix(line, moveMarkerPrefix):
		return parseFileTarget(line, moveMarkerPrefix, KindMove)
	case strings.HasPrefix(line, archiveMarkerPrefix):
		return parseArchive(line)
	case strings.HasPrefix(line, rewriteMarkerPrefix):
		return parseRewrite(line)
	}
	return Change{}, nil
}

func markerBody(line, prefix string) (string, error) {
	body, ok := strings.CutSuffix(strings.TrimPrefix(line, prefix), markerSuffix)
	if !ok {
		return "", fmt.Errorf("dream: marker %q: %w", line, ErrMalformedMarker)
	}
	return strings.TrimSpace(body), nil
}

func parseMerge(line string) (Change, error) {
	body, err := markerBody(line, mergeMarkerPrefix)
	if err != nil {
		return Change{}, err
	}
	keep, sources, ok := strings.Cut(body, "<=")
	keep = strings.TrimSpace(keep)
	if !ok || keep == "" {
		return Change{}, fmt.Errorf("dream: marker %q: %w", line, ErrMalformedMarker)
	}

	var from []string
	for name := range strings.SplitSeq(sources, ",") {
		name = strings.TrimSpace(name)
		if name == "" {
			return Change{}, fmt.Errorf("dream: marker %q: %w", line, ErrMalformedMarker)
		}
		from = append(from, name)
	}
	return Change{Kind: KindMerge, File: keep, From: from}, nil
}

func parseRewrite(line string) (Change, error) {
	body, err := markerBody(line, rewriteMarkerPrefix)
	if err != nil {
		return Change{}, err
	}
	if body == "" {
		return Change{}, fmt.Errorf("dream: marker %q: %w", line, ErrMalformedMarker)
	}
	return Change{Kind: KindRewrite, File: body}, nil
}

func parseFileTarget(line, prefix string, kind Kind) (Change, error) {
	body, err := markerBody(line, prefix)
	if err != nil {
		return Change{}, err
	}
	file, target, ok := strings.Cut(body, "=>")
	file = strings.TrimSpace(file)
	target = strings.TrimSpace(target)
	if !ok || file == "" || target == "" {
		return Change{}, fmt.Errorf("dream: marker %q: %w", line, ErrMalformedMarker)
	}
	return Change{Kind: kind, File: file, Target: target}, nil
}

func parseArchive(line string) (Change, error) {
	body, err := markerBody(line, archiveMarkerPrefix)
	if err != nil {
		return Change{}, err
	}
	fields := strings.Fields(body)
	malformed := fmt.Errorf("dream: marker %q: %w", line, ErrMalformedMarker)
	if len(fields) < 2 || len(fields) > 3 {
		return Change{}, malformed
	}

	change := Change{Kind: KindArchive, File: fields[0], Reason: archive.Reason(fields[1])}
	if len(fields) == 3 {
		change.Ref = fields[2]
	}

	switch change.Reason {
	case archive.ReasonExpired:
		if change.Ref != "" {
			return Change{}, malformed
		}
	case archive.ReasonSuperseded, archive.ReasonLifted:
		if change.Ref == "" {
			return Change{}, malformed
		}
	default:
		return Change{}, malformed
	}
	return change, nil
}

func Format(changes []Change) string {
	var out strings.Builder
	for _, change := range changes {
		switch change.Kind {
		case KindMerge:
			out.WriteString(mergeMarkerPrefix + change.File + " <= " + strings.Join(change.From, ", ") + markerSuffix + "\n")
			out.WriteString(strings.TrimRight(string(change.Content), "\n") + "\n")
			out.WriteString(endMarker + "\n")
		case KindRewrite:
			out.WriteString(rewriteMarkerPrefix + change.File + markerSuffix + "\n")
			out.WriteString(strings.TrimRight(string(change.Content), "\n") + "\n")
			out.WriteString(endMarker + "\n")
		case KindMergeInto:
			out.WriteString(mergeIntoPrefix + change.File + " => " + change.Target + markerSuffix + "\n")
			out.WriteString(strings.TrimRight(string(change.Content), "\n") + "\n")
			out.WriteString(endMarker + "\n")
		case KindMove:
			out.WriteString(moveMarkerPrefix + change.File + " => " + change.Target + markerSuffix + "\n")
		case KindArchive:
			body := change.File + " " + string(change.Reason)
			if change.Ref != "" {
				body += " " + change.Ref
			}
			out.WriteString(archiveMarkerPrefix + body + markerSuffix + "\n")
		}
	}
	return out.String()
}
