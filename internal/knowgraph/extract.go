package knowgraph

import (
	"path"
	"regexp"
	"strings"

	"claude-memory-sync/internal/frontmatter"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/topics"
)

const (
	typeTopic = "topic"
)

var (
	wikiLinkRe  = regexp.MustCompile(`\[\[([^\[\]\n]*)\]\]`)
	indexLinkRe = regexp.MustCompile(`\[[^\]\n]*\]\(([^)\s]+)(?:\s[^)]*)?\)`)
	schemeRe    = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*:`)
)

func nodeKindOf(kind layout.Kind) (NodeKind, bool) {
	switch kind {
	case layout.KindInstructions:
		return KindClaudeMD, true
	case layout.KindSkill, layout.KindSkillFile:
		return KindSkill, true
	case layout.KindRule:
		return KindRule, true
	case layout.KindAgent:
		return KindAgent, true
	case layout.KindTopic:
		return KindTopic, true
	case layout.KindNotesIndex:
		return KindIndex, true
	case layout.KindNote:
		return KindMemory, true
	case layout.KindTopicsIndex, layout.KindArchivedNote, layout.KindPlain, layout.KindOther:
		return "", false
	}
	return "", false
}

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
	place := layout.Classify(p)
	kind, ok := nodeKindOf(place.Kind)
	if !ok {
		return location{}, false
	}
	if kind == KindSkill {
		return location{id: layout.Skill(place.Name), kind: kind}, true
	}
	return location{id: p, kind: kind, project: place.Project}, true
}

func stem(id string) string {
	if name := layout.Classify(id).Name; name != "" {
		return name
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
	slug := stem(loc.id)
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
		Scoped:      loc.kind == KindRule && len(doc.AppliesTo) > 0,
		Links:       wikiLinks(doc.Body),
	}
	if facts.Name == "" {
		facts.Name = stem(loc.id)
	}
	if loc.kind == KindSkill {
		facts.Bytes = skillBytes
	}
	if loc.kind == KindIndex {
		facts.Name = loc.project
		facts.IndexTargets = indexTargets(string(content), layout.NotesDir(loc.project))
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
		place := layout.Classify(resolved)
		if place.Kind != layout.KindNote || layout.NotesDir(place.Project) != dir || seen[resolved] {
			continue
		}
		seen[resolved] = true
		targets = append(targets, resolved)
	}
	return targets
}
