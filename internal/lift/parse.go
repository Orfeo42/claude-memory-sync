package lift

import (
	"io"
	"log/slog"
	"slices"
	"strconv"
	"strings"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/layout"
)

const (
	endMarker    = "===END==="
	coversLabel  = "covers:"
	sourcesLabel = "sources:"
	nothing      = "NOTHING"
)

type planParser struct {
	lines  []string
	offset int
	pos    int
}

func Parse(r io.Reader) ([]Op, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, domain.Error(err, "read plan failed")
	}

	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	p := planParser{lines: lines}
	p.stripFence()

	var nonBlank []string
	for _, line := range p.lines {
		if strings.TrimSpace(line) != "" {
			nonBlank = append(nonBlank, strings.TrimSpace(line))
		}
	}
	if len(nonBlank) == 0 || (len(nonBlank) == 1 && nonBlank[0] == nothing) {
		return nil, nil
	}

	var ops []Op
	for p.pos < len(p.lines) {
		if strings.TrimSpace(p.lines[p.pos]) == "" {
			p.pos++
			continue
		}
		op, err := p.parseOp()
		if err != nil {
			return nil, err
		}
		ops = append(ops, op)
	}
	return ops, nil
}

func (p *planParser) stripFence() {
	first, last := -1, -1
	for i, line := range p.lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if first < 0 {
			first = i
		}
		last = i
	}
	if first < 0 || first == last {
		return
	}
	if !strings.HasPrefix(strings.TrimSpace(p.lines[first]), "```") || strings.TrimSpace(p.lines[last]) != "```" {
		return
	}
	p.offset = first + 1
	p.lines = p.lines[first+1 : last]
}

func (p *planParser) fail(line int, msg string) error {
	number := line + p.offset + 1
	return domain.Error(domain.ErrValidation, msg+" at line "+strconv.Itoa(number), slog.Int("line", number))
}

func (p *planParser) parseOp() (Op, error) {
	start := p.pos
	line := strings.TrimSpace(p.lines[start])
	if body, ok := strings.CutPrefix(line, "===COVERED:"); ok {
		p.pos++
		return p.parseCovered(start, body)
	}
	if body, ok := strings.CutPrefix(line, "===SKILL:"); ok {
		return p.parseBlock(start, KindSkill, body)
	}
	if body, ok := strings.CutPrefix(line, "===RULE:"); ok {
		return p.parseBlock(start, KindRule, body)
	}
	return Op{}, p.fail(start, "unexpected line in plan")
}

func (p *planParser) parseCovered(start int, body string) (Op, error) {
	body, ok := strings.CutSuffix(body, "===")
	if !ok {
		return Op{}, p.fail(start, "malformed covered marker")
	}
	target, covers, ok := strings.Cut(body, "<=")
	target = strings.TrimSpace(target)
	if !ok || target == "" {
		return Op{}, p.fail(start, "malformed covered marker")
	}
	list, err := p.splitList(start, covers, "covers")
	if err != nil {
		return Op{}, err
	}
	return Op{Kind: KindCovered, Target: target, Covers: list}, nil
}

func (p *planParser) parseBlock(start int, kind Kind, body string) (Op, error) {
	name, ok := strings.CutSuffix(strings.TrimSpace(body), "===")
	name = strings.TrimSpace(name)
	if !ok || name == "" {
		return Op{}, p.fail(start, "malformed marker or empty name")
	}

	end := slices.IndexFunc(p.lines[start+1:], func(line string) bool {
		return strings.TrimRight(line, " \t") == endMarker
	})
	if end < 0 {
		return Op{}, p.fail(start, "unterminated block")
	}
	end += start + 1
	content := strings.Join(p.lines[start+1:end], "\n") + "\n"

	sources, covers, err := p.parseListLines(end)
	if err != nil {
		return Op{}, err
	}

	target := layout.RulesDir() + "/" + name
	if kind == KindSkill {
		target = layout.SkillsDir() + "/" + name + "/" + layout.SkillFileName()
	}
	return Op{Kind: kind, Target: target, Content: []byte(content), Sources: sources, Covers: covers}, nil
}

func (p *planParser) nextNonBlank(from int) int {
	for from < len(p.lines) && strings.TrimSpace(p.lines[from]) == "" {
		from++
	}
	return from
}

func (p *planParser) parseListLines(end int) ([]string, []string, error) {
	next := p.nextNonBlank(end + 1)
	if next >= len(p.lines) {
		return nil, nil, p.fail(end, "missing sources line")
	}
	text, ok := strings.CutPrefix(strings.TrimSpace(p.lines[next]), sourcesLabel)
	if !ok {
		return nil, nil, p.fail(next, "missing sources line")
	}
	sources, err := p.splitList(next, text, "sources")
	if err != nil {
		return nil, nil, err
	}
	p.pos = next + 1

	next = p.nextNonBlank(p.pos)
	if next >= len(p.lines) {
		return sources, nil, nil
	}
	text, ok = strings.CutPrefix(strings.TrimSpace(p.lines[next]), coversLabel)
	if !ok {
		return sources, nil, nil
	}
	covers, err := p.splitList(next, text, "covers")
	if err != nil {
		return nil, nil, err
	}
	p.pos = next + 1
	return sources, covers, nil
}

func (p *planParser) splitList(line int, text, label string) ([]string, error) {
	var list []string
	for _, item := range strings.Split(text, ",") {
		if item = strings.TrimSpace(item); item != "" {
			list = append(list, item)
		}
	}
	if len(list) == 0 {
		return nil, p.fail(line, "empty "+label+" list")
	}
	return list, nil
}
