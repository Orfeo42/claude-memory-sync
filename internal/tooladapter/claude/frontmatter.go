package claude

import (
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"

	"claude-memory-sync/internal/frontmatter"
)

const (
	delimiterLine    = "---\n"
	delimiterAtEnd   = "---"
	lineBreak        = "\n"
	nameKey          = "name"
	descriptionKey   = "description"
	metadataKey      = "metadata"
	typeKey          = "type"
	pathsKey         = "paths"
	appliesToKey     = "applies_to"
	extraKey         = "extra"
	toolKey          = "claude"
	metadataLine     = "metadata:"
	metadataIndent   = "  "
	typePrefix       = "type:"
	extraHeader      = "extra:\n"
	toolSectionLine  = "  claude:\n"
	sectionIndent    = "  "
	toolItemIndent   = "    "
	blankSpaceMarks  = " \t"
	metadataLineSize = 2
	unlimitedWidth   = -1
	trailingStarts   = "\n#"
)

type item struct {
	key   string
	lines []string
}

type document struct {
	preamble []string
	items    []item
	closing  string
	body     string
}

func parseDocument(content string) (document, bool) {
	lines := strings.SplitAfter(content, lineBreak)
	if lines[0] != delimiterLine {
		return document{}, false
	}
	for i := 1; i < len(lines); i++ {
		if lines[i] != delimiterLine && lines[i] != delimiterAtEnd {
			continue
		}
		doc := document{closing: lines[i], body: strings.Join(lines[i+1:], "")}
		doc.preamble, doc.items = splitItems(lines[1:i])
		return doc, true
	}
	return document{}, false
}

func splitItems(lines []string) ([]string, []item) {
	var preamble []string
	var items []item
	for _, line := range lines {
		if key, ok := itemKey(line); ok {
			items = append(items, item{key: key, lines: []string{line}})
			continue
		}
		if len(items) == 0 {
			preamble = append(preamble, line)
			continue
		}
		last := &items[len(items)-1]
		last.lines = append(last.lines, line)
	}
	return preamble, items
}

func itemKey(line string) (string, bool) {
	if line == "" {
		return "", false
	}
	switch line[0] {
	case ' ', '\t', '#', '-', '\n':
		return "", false
	}
	key, _, found := strings.Cut(line, ":")
	return key, found
}

func (d document) render() string {
	var out strings.Builder
	out.WriteString(delimiterLine)
	out.WriteString(strings.Join(d.preamble, ""))
	for _, it := range d.items {
		out.WriteString(strings.Join(it.lines, ""))
	}
	out.WriteString(d.closing)
	out.WriteString(d.body)
	return out.String()
}

func renameKey(it item, from, to string) item {
	lines := slices.Clone(it.lines)
	lines[0] = to + strings.TrimPrefix(lines[0], from)
	return item{key: to, lines: lines}
}

func metadataType(it item) (string, bool) {
	if it.key != metadataKey || len(it.lines) != metadataLineSize {
		return "", false
	}
	if strings.TrimRight(strings.TrimSuffix(it.lines[0], lineBreak), " ") != metadataLine {
		return "", false
	}
	line := strings.TrimSuffix(it.lines[1], lineBreak)
	rest := strings.TrimLeft(line, blankSpaceMarks)
	if len(rest) == len(line) {
		return "", false
	}
	value, found := strings.CutPrefix(rest, typePrefix)
	if !found {
		return "", false
	}
	raw := strings.TrimLeft(value, blankSpaceMarks)
	return raw, usableRawType(it, raw)
}

func usableRawType(it item, raw string) bool {
	parsed, _ := frontmatter.Parse([]byte(delimiterLine + typePrefix + " " + raw + lineBreak + delimiterLine))
	if parsed.Type == "" {
		return false
	}
	nested, ok := frontmatter.NestedScalar([]byte(strings.Join(it.lines, "")), metadataKey, typeKey)
	return !ok || nested == parsed.Type
}

func metadataTypeValue(it item) (string, bool) {
	if value, ok := metadataType(it); ok {
		return value, true
	}
	if it.key != metadataKey {
		return "", false
	}
	return frontmatter.NestedScalar([]byte(strings.Join(it.lines, "")), metadataKey, typeKey)
}

func hasConvertibleMetadata(items []item) bool {
	return slices.ContainsFunc(items, func(it item) bool {
		_, ok := metadataTypeValue(it)
		return ok
	})
}

func neutralItem(it item, isRule, convertible bool) (item, bool) {
	switch it.key {
	case nameKey, descriptionKey:
		return it, true
	case metadataKey:
		if raw, simple := metadataType(it); simple {
			return item{key: typeKey, lines: []string{typePrefix + " " + raw + lineBreak}}, true
		}
		value, ok := metadataTypeValue(it)
		if !ok {
			return item{}, false
		}
		return item{key: typeKey, lines: []string{typePrefix + " " + frontmatter.Scalar(value) + lineBreak}}, true
	case typeKey:
		return it, !convertible
	case pathsKey:
		if !isRule {
			return item{}, false
		}
		return renameKey(it, pathsKey, appliesToKey), true
	}
	return item{}, false
}

func blockMetadata(items []item) {
	for i, it := range items {
		if it.key != metadataKey {
			continue
		}
		var parsed map[string]yaml.Node
		if err := yaml.Unmarshal([]byte(strings.Join(it.lines, "")), &parsed); err != nil {
			continue
		}
		node := parsed[metadataKey]
		if node.Kind != yaml.MappingNode || node.Style&yaml.FlowStyle == 0 || len(node.Content) == 0 {
			continue
		}
		node.Style &^= yaml.FlowStyle
		block, err := yaml.Dump(map[string]*yaml.Node{metadataKey: &node},
			yaml.WithIndent(len(metadataIndent)), yaml.WithLineWidth(unlimitedWidth))
		if err != nil {
			continue
		}
		end := len(it.lines)
		for end > 1 && strings.IndexByte(trailingStarts, it.lines[end-1][0]) >= 0 {
			end--
		}
		items[i].lines = append(slices.Collect(strings.Lines(string(block))), it.lines[end:]...)
	}
}

func frontmatterToNeutral(content string, isRule bool) string {
	doc, ok := parseDocument(content)
	if !ok {
		return content
	}
	blockMetadata(doc.items)
	convertible := hasConvertibleMetadata(doc.items)
	var kept, toolOnly []item
	for _, it := range doc.items {
		neutral, isNeutral := neutralItem(it, isRule, convertible)
		if isNeutral {
			kept = append(kept, neutral)
		}
		_, simple := metadataType(it)
		if !isNeutral || (it.key == metadataKey && !simple) {
			toolOnly = append(toolOnly, it)
		}
	}
	if len(toolOnly) > 0 {
		kept = append(kept, extraItem(toolOnly))
	}
	doc.items = kept
	return doc.render()
}

func extraItem(toolOnly []item) item {
	extra := item{key: extraKey, lines: []string{extraHeader, toolSectionLine}}
	for _, it := range toolOnly {
		for _, line := range it.lines {
			if line != lineBreak {
				line = toolItemIndent + line
			}
			extra.lines = append(extra.lines, line)
		}
	}
	return extra
}
