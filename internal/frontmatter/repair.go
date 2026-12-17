package frontmatter

import (
	"bytes"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"
)

const (
	TypeFeedback = "feedback"
	TypeUnknown  = "unknown"
)

const (
	FixFrontmatter = "frontmatter"
	FixName        = "name"
	FixDescription = "description"
	FixType        = "type_unknown"
)

const (
	maxDescriptionRunes = 150
	descriptionTrimSet  = "#-*> \t"
	delimiterLine       = "---"
)

type Repaired struct {
	Content []byte
	Fixes   []string
}

func Protected(noteType string) bool {
	return noteType == TypeFeedback || noteType == TypeUnknown
}

func Repair(content []byte, fallbackName string) Repaired {
	unchanged := Repaired{Content: content, Fixes: []string{}}

	doc, err := Parse(content)
	if err != nil {
		return unchanged
	}

	newline := "\n"
	if bytes.Contains(content, []byte("\r\n")) {
		newline = "\r\n"
	}

	inserted, fixes := missingLines(doc, fallbackName, newline)
	if !doc.Present {
		block := delimiterLine + newline + inserted + delimiterLine + newline
		return Repaired{Content: append([]byte(block), content...), Fixes: append([]string{FixFrontmatter}, fixes...)}
	}
	if len(fixes) == 0 {
		return unchanged
	}

	lines := bytes.SplitAfter(content, []byte("\n"))
	closing := slices.IndexFunc(lines[1:], isDelimiter) + 1
	out := bytes.Join(lines[:closing], nil)
	out = append(out, inserted...)
	out = append(out, bytes.Join(lines[closing:], nil)...)
	return Repaired{Content: out, Fixes: fixes}
}

func missingLines(doc Document, fallbackName, newline string) (string, []string) {
	var lines strings.Builder
	var fixes []string
	if doc.Name == "" && fallbackName != "" {
		lines.WriteString("name: " + scalar(fallbackName) + newline)
		fixes = append(fixes, FixName)
	}
	if description := deriveDescription(doc); doc.Description == "" && description != "" {
		lines.WriteString("description: " + scalar(description) + newline)
		fixes = append(fixes, FixDescription)
	}
	if doc.Type == "" {
		lines.WriteString("type: " + TypeUnknown + newline)
		fixes = append(fixes, FixType)
	}
	return lines.String(), fixes
}

func deriveDescription(doc Document) string {
	description := doc.Summary()
	if description == "" {
		for line := range strings.Lines(doc.Body) {
			description = strings.Join(strings.Fields(strings.Trim(line, descriptionTrimSet+"\r\n")), " ")
			if description != "" {
				break
			}
		}
	}
	runes := []rune(description)
	if len(runes) > maxDescriptionRunes {
		runes = runes[:maxDescriptionRunes]
	}
	return strings.TrimSpace(string(runes))
}

func scalar(value string) string {
	out, err := yaml.Marshal(value)
	if err != nil {
		return `""`
	}
	return strings.TrimRight(string(out), "\n")
}

func NestedScalar(block []byte, outer, inner string) (string, bool) {
	var parsed map[string]yaml.Node
	if err := yaml.Unmarshal(block, &parsed); err != nil {
		return "", false
	}
	node, ok := parsed[outer]
	if !ok || node.Kind != yaml.MappingNode {
		return "", false
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		value := node.Content[i+1]
		if node.Content[i].Value == inner && value.Kind == yaml.ScalarNode && value.Value != "" {
			return value.Value, true
		}
	}
	return "", false
}
