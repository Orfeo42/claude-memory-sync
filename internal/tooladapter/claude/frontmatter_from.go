package claude

import (
	"log/slog"
	"slices"
	"strings"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/frontmatter"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/tooladapter"
)

func frontmatterFromNeutral(content string, kind layout.Kind) (string, error) {
	doc, ok := parseDocument(content)
	if !ok {
		return content, nil
	}
	items := make([]item, 0, len(doc.items))
	typeAt := -1
	value := ""
	var typeItem item
	extraAt := -1
	for _, it := range doc.items {
		converted, err := toolItem(it, kind)
		if err != nil {
			return "", err
		}
		switch it.key {
		case typeKey:
			typeAt = len(items)
			typeItem = it
			parsed, _ := frontmatter.Parse([]byte(delimiterLine + strings.Join(it.lines, "") + delimiterLine))
			value = parsed.Type
		case extraKey:
			extraAt = len(items)
		}
		items = append(items, converted)
	}
	items = mergeNeutralType(items, typeItem, typeAt, extraAt, value)
	if kind == layout.KindNote {
		items = mergeNeutralUpdated(items)
	}
	doc.items = items
	return doc.render(), nil
}

func mergeNeutralType(items []item, original item, typeAt, extraAt int, value string) []item {
	if typeAt < 0 {
		return items
	}
	if extraAt < 0 {
		if value == frontmatter.TypeUnknown {
			return slices.Delete(items, typeAt, typeAt+1)
		}
		return items
	}
	merged, outcome := withMetadataType(items[extraAt], value)
	switch outcome {
	case metadataConsumed:
		items[extraAt] = merged
		return slices.Delete(items, typeAt, typeAt+1)
	case metadataRejected:
		items[typeAt] = original
		if value == frontmatter.TypeUnknown {
			return slices.Delete(items, typeAt, typeAt+1)
		}
	case metadataAbsent:
		if value == frontmatter.TypeUnknown {
			return slices.Delete(items, typeAt, typeAt+1)
		}
	}
	return items
}

func indexOfKey(items []item, key string) int {
	return slices.IndexFunc(items, func(it item) bool { return it.key == key })
}

func lineIndent(line string) string {
	return line[:len(line)-len(strings.TrimLeft(line, blankSpaceMarks))]
}

const (
	metadataAbsent = iota
	metadataConsumed
	metadataRejected
)

func withMetadataType(extra item, value string) (item, int) {
	preamble, sections := splitItems(extra.lines)
	at := indexOfKey(sections, metadataKey)
	if at < 0 {
		return extra, metadataAbsent
	}
	updated, handled := setMetadataType(sections[at], value)
	if !handled {
		return extra, metadataRejected
	}
	sections[at] = updated
	return item{key: extra.key, lines: joinLines(preamble, sections)}, metadataConsumed
}

func joinLines(preamble []string, sections []item) []string {
	lines := slices.Clone(preamble)
	for _, section := range sections {
		lines = append(lines, section.lines...)
	}
	return lines
}

func isBlockMapping(it item) bool {
	header := strings.TrimRight(strings.TrimSuffix(it.lines[0], lineBreak), " ")
	return header == metadataLine && frontmatter.IsMapping([]byte(strings.Join(it.lines, "")), metadataKey)
}

func setMetadataType(it item, value string) (item, bool) {
	if value == frontmatter.TypeUnknown {
		return it, true
	}
	if value == "" || !isBlockMapping(it) {
		return it, false
	}
	current, ok := frontmatter.NestedScalar([]byte(strings.Join(it.lines, "")), metadataKey, typeKey)
	if ok && current == value {
		return it, true
	}
	lines := slices.Clone(it.lines)
	indent := metadataIndent
	if len(lines) > 1 && lineIndent(lines[1]) != "" {
		indent = lineIndent(lines[1])
	}
	typeLine := indent + typePrefix + " " + frontmatter.Scalar(value) + lineBreak
	at := slices.IndexFunc(lines[1:], func(line string) bool {
		return lineIndent(line) == indent && strings.HasPrefix(line[len(indent):], typePrefix)
	})
	if at >= 0 {
		lines[at+1] = typeLine
		return item{key: it.key, lines: lines}, true
	}
	lines = slices.Insert(lines, 1, typeLine)
	return item{key: it.key, lines: lines}, true
}

func toolItem(it item, kind layout.Kind) (item, error) {
	switch it.key {
	case typeKey:
		if len(it.lines) != 1 {
			return item{}, domain.Error(tooladapter.ErrMalformed, "type item spans several lines", slog.String("key", it.key))
		}
		return item{key: metadataKey, lines: []string{metadataLine + lineBreak, metadataIndent + it.lines[0]}}, nil
	case appliesToKey:
		if kind == layout.KindRule {
			return renameKey(it, appliesToKey, pathsKey), nil
		}
	case extraKey:
		lines, err := toolSection(it)
		return item{key: extraKey, lines: lines}, err
	}
	return it, nil
}

func sectionName(line string) (string, bool) {
	rest, found := strings.CutPrefix(line, sectionIndent)
	if !found {
		return "", false
	}
	name, found := strings.CutSuffix(rest, ":\n")
	if !found || name == "" || name[0] == ' ' || name[0] == '\t' {
		return "", false
	}
	return name, true
}

func toolSection(it item) ([]string, error) {
	malformed := domain.Error(tooladapter.ErrMalformed, "extra item has an unexpected shape", slog.String("key", it.key))
	if it.lines[0] != extraHeader {
		return nil, malformed
	}
	var out []string
	inSection := false
	inTool := false
	for _, line := range it.lines[1:] {
		if name, isHeader := sectionName(line); isHeader {
			inSection = true
			inTool = name == toolKey
			continue
		}
		if !inSection {
			return nil, malformed
		}
		if line != lineBreak && !strings.HasPrefix(line, toolItemIndent) {
			return nil, malformed
		}
		if inTool {
			out = append(out, strings.TrimPrefix(line, toolItemIndent))
		}
	}
	return out, nil
}
