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
	FixBOM         = "bom"
	FixFrontmatter = "frontmatter"
	FixName        = "name"
	FixDescription = "description"
	FixType        = "type_unknown"
)

const (
	maxDescriptionRunes = 150
	descriptionTrimSet  = "#-*> \t"
	delimiterLine       = "---"
	byteOrderMark       = "\uFEFF"
)

type Repaired struct {
	Content []byte
	Fixes   []string
}

func Protected(noteType string) bool {
	return noteType == TypeFeedback || noteType == TypeUnknown
}

type pendingKey struct {
	key   string
	value string
	fix   string
}

func Repair(content []byte, fallbackName string) Repaired {
	unchanged := Repaired{Content: content, Fixes: []string{}}

	working, droppedBOM := dropBOM(content)

	doc, err := Parse(working)
	if err != nil {
		return unchanged
	}

	newline := "\n"
	if bytes.Contains(working, []byte("\r\n")) {
		newline = "\r\n"
	}

	pending := missingKeys(doc, fallbackName)
	var out []byte
	var fixes []string
	if droppedBOM {
		fixes = append(fixes, FixBOM)
	}
	if doc.Present {
		out = fillBlock(working, pending, newline)
	} else {
		out = append([]byte(delimiterLine+newline+delimiterLine+newline), working...)
		out = fillBlock(out, pending, newline)
		fixes = append(fixes, FixFrontmatter)
	}
	for _, item := range pending {
		fixes = append(fixes, item.fix)
	}
	if len(fixes) == 0 {
		return unchanged
	}

	if repaired, err := Parse(out); err != nil || !repaired.Present {
		return unchanged
	}
	return Repaired{Content: out, Fixes: fixes}
}

func dropBOM(content []byte) ([]byte, bool) {
	trimmed, found := bytes.CutPrefix(content, []byte(byteOrderMark))
	if !found {
		return content, false
	}
	if rest, _ := Parse(trimmed); !rest.Present {
		return content, false
	}
	return trimmed, true
}

func missingKeys(doc Document, fallbackName string) []pendingKey {
	var pending []pendingKey
	if doc.Name == "" && fallbackName != "" {
		pending = append(pending, pendingKey{key: "name", value: Scalar(fallbackName), fix: FixName})
	}
	if description := deriveDescription(doc); doc.Description == "" && description != "" {
		pending = append(pending, pendingKey{key: "description", value: Scalar(description), fix: FixDescription})
	}
	if doc.Type == "" {
		pending = append(pending, pendingKey{key: "type", value: TypeUnknown, fix: FixType})
	}
	return pending
}

func fillBlock(content []byte, pending []pendingKey, newline string) []byte {
	lines := bytes.SplitAfter(content, []byte("\n"))
	closing := slices.IndexFunc(lines[1:], isDelimiter) + 1

	var appended []byte
	for _, item := range pending {
		replaced := false
		for i := 1; i < closing; i++ {
			if isEmptyKeyLine(lines[i], item.key) {
				ending := string(lines[i][len(bytes.TrimRight(lines[i], "\r\n")):])
				lines[i] = []byte(item.key + ": " + item.value + ending)
				replaced = true
				break
			}
		}
		if !replaced {
			appended = append(appended, item.key+": "+item.value+newline...)
		}
	}

	out := bytes.Join(lines[:closing], nil)
	out = append(out, appended...)
	return append(out, bytes.Join(lines[closing:], nil)...)
}

func isEmptyKeyLine(line []byte, key string) bool {
	rest, found := strings.CutPrefix(string(bytes.TrimRight(line, "\r\n")), key+":")
	if !found {
		return false
	}
	if index := strings.Index(rest, " #"); index >= 0 {
		rest = rest[:index]
	}
	switch strings.TrimSpace(rest) {
	case "", `""`, "''", "null", "~":
		return true
	}
	return false
}

func deriveDescription(doc Document) string {
	description := doc.Summary()
	if description == "" {
		inFence := false
		for line := range strings.Lines(doc.Body) {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
				inFence = !inFence
				continue
			}
			if inFence {
				continue
			}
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
