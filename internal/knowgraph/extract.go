package knowgraph

import (
	"path"
	"regexp"
	"strings"

	"claude-memory-sync/internal/frontmatter"
	"claude-memory-sync/internal/topics"
)

const (
	memoryIndexFile = "MEMORY.md"
	skillFile       = "SKILL.md"
	claudeMDPath    = "global/CLAUDE.md"
	dirGlobal       = "global"
	dirProjects     = "projects"
	dirSkills       = "skills"
	dirRules        = "rules"
	dirAgents       = "agents"
	dirMemory       = "memory"
	typeTopic       = "topic"
)

var (
	wikiLinkRe  = regexp.MustCompile(`\[\[([^\[\]\n]*)\]\]`)
	indexLinkRe = regexp.MustCompile(`\[[^\]\n]*\]\(([^)\s]+)(?:\s[^)]*)?\)`)
	schemeRe    = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*:`)
)

type location struct {
	id      string
	kind    NodeKind
	project string
}

type relationFact struct {
	Slug   string `json:"slug"`
	Reason string `json:"reason"`
}

type fileFacts struct {
	Kind         NodeKind       `json:"kind"`
	Project      string         `json:"project"`
	Name         string         `json:"name"`
	Type         string         `json:"type"`
	Description  string         `json:"description"`
	Bytes        int            `json:"bytes"`
	Lines        int            `json:"lines"`
	LastCommit   int64          `json:"last_commit"`
	Scoped       bool           `json:"scoped"`
	Links        []string       `json:"links,omitempty"`
	IndexTargets []string       `json:"index_targets,omitempty"`
	Members      []string       `json:"members,omitempty"`
	Parent       string         `json:"parent,omitempty"`
	Related      []relationFact `json:"related,omitempty"`
}

func classify(p string) (location, bool) {
	if p == claudeMDPath {
		return location{id: p, kind: KindClaudeMD}, true
	}
	parts := strings.Split(p, "/")
	switch parts[0] {
	case dirGlobal:
		return classifyGlobal(p, parts)
	case dirProjects:
		return classifyProject(p, parts)
	case topics.Dir:
		return classifyTopic(p, parts)
	}
	return location{}, false
}

func classifyGlobal(p string, parts []string) (location, bool) {
	if len(parts) >= 4 && parts[1] == dirSkills && parts[2] != "" {
		return location{id: path.Join(parts[0], parts[1], parts[2], skillFile), kind: KindSkill}, true
	}
	if len(parts) != 3 || !strings.HasSuffix(p, ".md") {
		return location{}, false
	}
	switch parts[1] {
	case dirRules:
		return location{id: p, kind: KindRule}, true
	case dirAgents:
		return location{id: p, kind: KindAgent}, true
	}
	return location{}, false
}

func classifyTopic(p string, parts []string) (location, bool) {
	if len(parts) != 2 || !strings.HasSuffix(p, ".md") || p == topics.IndexPath() {
		return location{}, false
	}
	return location{id: p, kind: KindTopic}, true
}

func classifyProject(p string, parts []string) (location, bool) {
	if len(parts) != 4 || parts[1] == "" || parts[2] != dirMemory || !strings.HasSuffix(p, ".md") {
		return location{}, false
	}
	if parts[3] == memoryIndexFile {
		return location{id: p, kind: KindIndex, project: parts[1]}, true
	}
	return location{id: p, kind: KindMemory, project: parts[1]}, true
}

func stem(id string, kind NodeKind) string {
	if kind == KindSkill {
		return path.Base(path.Dir(id))
	}
	return strings.TrimSuffix(path.Base(id), ".md")
}

func countLines(content []byte) int {
	lines := strings.Count(string(content), "\n")
	if len(content) > 0 && content[len(content)-1] != '\n' {
		lines++
	}
	return lines
}

func extractTopic(loc location, content []byte) fileFacts {
	slug := stem(loc.id, loc.kind)
	facts := fileFacts{Kind: KindTopic, Name: slug, Type: typeTopic, Bytes: len(content), Lines: countLines(content)}
	topic, err := topics.Parse(slug, content)
	if err != nil {
		return facts
	}
	facts.Description = topic.Description
	facts.Members = topic.Entries
	facts.Parent = topic.Parent
	for _, relation := range topic.Related {
		facts.Related = append(facts.Related, relationFact{Slug: relation.Slug, Reason: relation.Reason})
	}
	return facts
}

func extract(loc location, content []byte, skillBytes int) fileFacts {
	if loc.kind == KindTopic {
		return extractTopic(loc, content)
	}
	doc, err := frontmatter.Parse(content)
	if err != nil {
		doc = frontmatter.Document{Body: doc.Body}
	}

	facts := fileFacts{
		Kind:        loc.kind,
		Project:     loc.project,
		Name:        doc.Name,
		Type:        doc.Type,
		Description: doc.Description,
		Bytes:       len(content),
		Lines:       countLines(content),
		Scoped:      loc.kind == KindRule && len(doc.Paths) > 0,
		Links:       wikiLinks(doc.Body),
	}
	if facts.Name == "" {
		facts.Name = stem(loc.id, loc.kind)
	}
	if loc.kind == KindSkill {
		facts.Bytes = skillBytes
	}
	if loc.kind == KindIndex {
		facts.Name = loc.project
		facts.IndexTargets = indexTargets(string(content), path.Dir(loc.id))
	}
	return facts
}

func wikiLinks(body string) []string {
	var links []string
	seen := map[string]bool{}
	var fence byte
	for line := range strings.SplitSeq(body, "\n") {
		trimmed := strings.TrimLeft(line, " \t")
		if fence != 0 {
			if strings.HasPrefix(trimmed, strings.Repeat(string(fence), 3)) {
				fence = 0
			}
			continue
		}
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			fence = trimmed[0]
			continue
		}
		for _, match := range wikiLinkRe.FindAllStringSubmatch(stripInlineCode(line), -1) {
			target, _, _ := strings.Cut(match[1], "|")
			target, _, _ = strings.Cut(target, "#")
			target = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(target), `\`))
			if target == "" || seen[target] {
				continue
			}
			seen[target] = true
			links = append(links, target)
		}
	}
	return links
}

func stripInlineCode(line string) string {
	var out strings.Builder
	for i := 0; i < len(line); {
		if line[i] != '`' {
			out.WriteByte(line[i])
			i++
			continue
		}
		run := 1
		for i+run < len(line) && line[i+run] == '`' {
			run++
		}
		ticks := line[i : i+run]
		end := strings.Index(line[i+run:], ticks)
		if end < 0 {
			out.WriteString(ticks)
			i += run
			continue
		}
		out.WriteByte(' ')
		i += run + end + run
	}
	return out.String()
}

func indexTargets(content, dir string) []string {
	var targets []string
	seen := map[string]bool{}
	for _, match := range indexLinkRe.FindAllStringSubmatch(content, -1) {
		target := match[1]
		if schemeRe.MatchString(target) {
			continue
		}
		target, _, _ = strings.Cut(target, "#")
		for strings.HasPrefix(target, "./") {
			target = strings.TrimPrefix(target, "./")
		}
		if !strings.HasSuffix(target, ".md") {
			continue
		}
		resolved := path.Join(dir, target)
		if path.Dir(resolved) != dir || path.Base(resolved) == memoryIndexFile || seen[resolved] {
			continue
		}
		seen[resolved] = true
		targets = append(targets, resolved)
	}
	return targets
}
