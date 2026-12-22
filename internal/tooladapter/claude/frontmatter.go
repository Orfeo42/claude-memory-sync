package claude

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"unicode"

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
	keySeparator     = ": "
	mappingTag       = "!!map"
	nonSpecificTag   = "!"
	singleQuote      = "'"
	lastBasicRune    = 0xFFFF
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

func typeValue(it item) string {
	parsed, _ := frontmatter.Parse([]byte(delimiterLine + strings.Join(it.lines, "") + delimiterLine))
	return parsed.Type
}

func keepTopType(items []item) ([]item, bool) {
	kept := make([]item, 0, len(items))
	found := false
	for _, it := range items {
		if it.key != typeKey {
			kept = append(kept, it)
			continue
		}
		value := typeValue(it)
		if found || value == "" {
			continue
		}
		found = true
		if len(it.lines) != 1 {
			it = item{key: typeKey, lines: []string{typePrefix + " " + frontmatter.Scalar(value) + lineBreak}}
		}
		kept = append(kept, it)
	}
	return kept, found
}

func neutralItem(it item, isRule, hasTopType bool) (item, bool) {
	switch it.key {
	case nameKey, descriptionKey, typeKey:
		return it, true
	case metadataKey:
		if hasTopType {
			return item{}, false
		}
		if raw, simple := metadataType(it); simple {
			return item{key: typeKey, lines: []string{typePrefix + " " + raw + lineBreak}}, true
		}
		value, ok := metadataTypeValue(it)
		if !ok {
			return item{}, false
		}
		return item{key: typeKey, lines: []string{typePrefix + " " + frontmatter.Scalar(value) + lineBreak}}, true
	case pathsKey:
		if !isRule {
			return item{}, false
		}
		return renameKey(it, pathsKey, appliesToKey), true
	}
	return item{}, false
}

func scalarText(node *yaml.Node) (string, bool) {
	if node.Kind != yaml.ScalarNode || node.Anchor != "" || node.Tag == nonSpecificTag {
		return "", false
	}
	if node.Style == 0 {
		return node.Value, node.Value != ""
	}
	quoted := node.Style == yaml.DoubleQuotedStyle || node.Style == yaml.SingleQuotedStyle
	if !quoted || strings.ContainsFunc(node.Value, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return "", false
	}
	if strings.ContainsFunc(node.Value, func(r rune) bool { return r > lastBasicRune }) {
		return singleQuote + strings.ReplaceAll(node.Value, singleQuote, singleQuote+singleQuote) + singleQuote, true
	}
	return frontmatter.Scalar(node.Value), true
}

func isPlainFlowMapping(node yaml.Node) bool {
	return node.Kind == yaml.MappingNode && node.Style == yaml.FlowStyle && node.Tag == mappingTag &&
		node.Anchor == "" && node.LineComment == "" && len(node.Content) > 0
}

func blockMetadata(it item) item {
	if it.key != metadataKey || len(it.lines) != 1 {
		return it
	}
	var parsed map[string]yaml.Node
	if err := yaml.Unmarshal([]byte(it.lines[0]), &parsed); err != nil {
		return it
	}
	node := parsed[metadataKey]
	if !isPlainFlowMapping(node) {
		return it
	}
	lines := []string{metadataLine + lineBreak}
	for i := 0; i+1 < len(node.Content); i += 2 {
		key, keyOK := scalarText(node.Content[i])
		value, valueOK := scalarText(node.Content[i+1])
		if !keyOK || !valueOK {
			return it
		}
		lines = append(lines, metadataIndent+key+keySeparator+value+lineBreak)
	}
	if !sameValues(it.lines[0], strings.Join(lines, "")) {
		return it
	}
	return item{key: it.key, lines: lines}
}

func sameValues(original, rewritten string) bool {
	var before, after map[string]any
	beforeErr := yaml.Unmarshal([]byte(original), &before)
	afterErr := yaml.Unmarshal([]byte(rewritten), &after)
	return errors.Join(beforeErr, afterErr) == nil && reflect.DeepEqual(before, after)
}

func frontmatterToNeutral(content string, isRule bool) string {
	doc, ok := parseDocument(content)
	if !ok {
		return content
	}
	for i, it := range doc.items {
		doc.items[i] = blockMetadata(it)
	}
	hasTopType := false
	if hasConvertibleMetadata(doc.items) {
		doc.items, hasTopType = keepTopType(doc.items)
	}
	var kept, toolOnly []item
	for _, it := range doc.items {
		neutral, isNeutral := neutralItem(it, isRule, hasTopType)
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
