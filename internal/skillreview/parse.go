package skillreview

import (
	"io"
	"log/slog"
	"slices"
	"strconv"
	"strings"

	"claude-memory-sync/internal/domain"
)

const (
	endMarker = "===END==="
	nothing   = "NOTHING"
)

type blockParser struct {
	lines  []string
	offset int
}

func newBlockParser(r io.Reader) (*blockParser, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, domain.Error(err, "read answer failed")
	}
	p := &blockParser{lines: strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")}
	p.stripFence()
	return p, nil
}

func (p *blockParser) stripFence() {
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

func (p *blockParser) empty() bool {
	var nonBlank []string
	for _, line := range p.lines {
		if strings.TrimSpace(line) != "" {
			nonBlank = append(nonBlank, strings.TrimSpace(line))
		}
	}
	return len(nonBlank) == 0 || (len(nonBlank) == 1 && nonBlank[0] == nothing)
}

func (p *blockParser) fail(line int, msg string) error {
	number := line + p.offset + 1
	return domain.Error(domain.ErrValidation, msg+" at line "+strconv.Itoa(number), slog.Int("line", number))
}

func (p *blockParser) end(start int) (int, error) {
	end := slices.IndexFunc(p.lines[start+1:], func(line string) bool {
		return strings.TrimRight(line, " \t") == endMarker
	})
	if end < 0 {
		return 0, p.fail(start, "unterminated block")
	}
	return end + start + 1, nil
}

func (p *blockParser) header(start int, prefixes ...string) (string, string, error) {
	line := strings.TrimSpace(p.lines[start])
	for _, prefix := range prefixes {
		body, ok := strings.CutPrefix(line, prefix)
		if !ok {
			continue
		}
		body, ok = strings.CutSuffix(body, "===")
		if !ok {
			return "", "", p.fail(start, "malformed marker")
		}
		return prefix, strings.TrimSpace(body), nil
	}
	return "", "", p.fail(start, "unexpected line")
}

func ParsePlan(r io.Reader) ([]Candidate, error) {
	p, err := newBlockParser(r)
	if err != nil {
		return nil, err
	}
	if p.empty() {
		return nil, nil
	}

	var candidates []Candidate
	for pos := 0; pos < len(p.lines); {
		if strings.TrimSpace(p.lines[pos]) == "" {
			pos++
			continue
		}
		candidate, end, err := p.candidate(pos)
		if err != nil {
			return nil, err
		}
		candidates = append(candidates, candidate)
		pos = end + 1
	}
	return candidates, nil
}

func (p *blockParser) candidate(pos int) (Candidate, int, error) {
	prefix, body, err := p.header(pos, "===MERGE:", "===SPLIT:", "===GENERALISE:", "===RETIRE:")
	if err != nil {
		return Candidate{}, 0, err
	}
	end, err := p.end(pos)
	if err != nil {
		return Candidate{}, 0, err
	}
	skills, err := p.names(pos, prefix, body)
	if err != nil {
		return Candidate{}, 0, err
	}
	var reason []string
	for _, line := range p.lines[pos+1 : end] {
		if line = strings.TrimSpace(line); line != "" {
			reason = append(reason, line)
		}
	}
	if len(reason) == 0 {
		return Candidate{}, 0, p.fail(pos, "empty reason")
	}
	action := Action(strings.ToLower(strings.TrimSuffix(strings.TrimPrefix(prefix, "==="), ":")))
	return Candidate{Action: action, Skills: skills, Reason: strings.Join(reason, " ")}, end, nil
}

func (p *blockParser) names(line int, prefix, body string) ([]string, error) {
	if prefix != "===MERGE:" {
		if body == "" {
			return nil, p.fail(line, "empty name")
		}
		return []string{body}, nil
	}
	keep, merged, ok := strings.Cut(body, "<=")
	keep = strings.TrimSpace(keep)
	if !ok || keep == "" {
		return nil, p.fail(line, "malformed merge marker")
	}
	skills := []string{keep}
	for _, name := range strings.Split(merged, ",") {
		if name = strings.TrimSpace(name); name != "" {
			skills = append(skills, name)
		}
	}
	if len(skills) < 2 {
		return nil, p.fail(line, "merge needs a skill after <=")
	}
	return skills, nil
}

func ParseRewrite(r io.Reader) ([]File, error) {
	p, err := newBlockParser(r)
	if err != nil {
		return nil, err
	}
	if p.empty() {
		return nil, nil
	}

	var files []File
	for pos := 0; pos < len(p.lines); {
		if strings.TrimSpace(p.lines[pos]) == "" {
			pos++
			continue
		}
		_, name, err := p.header(pos, "===SKILL:")
		if err != nil {
			return nil, err
		}
		if name == "" {
			return nil, p.fail(pos, "empty name")
		}
		if slices.ContainsFunc(files, func(f File) bool { return f.Name == name }) {
			return nil, p.fail(pos, "duplicate skill")
		}
		end, err := p.end(pos)
		if err != nil {
			return nil, err
		}
		body := strings.Join(p.lines[pos+1:end], "\n")
		if strings.TrimSpace(body) == "" {
			return nil, p.fail(pos, "empty skill body")
		}
		files = append(files, File{Name: name, Content: []byte(body + "\n")})
		pos = end + 1
	}
	return files, nil
}
