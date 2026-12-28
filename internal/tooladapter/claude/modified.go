package claude

import (
	"slices"
	"strings"
	"time"

	"claude-memory-sync/internal/frontmatter"
)

const (
	updatedKey   = "updated"
	modifiedKey  = "modified"
	keySeparator = ":"
	commentMark  = "#"
	flowOpening  = "{"
)

func plainTime(line, prefix string) (string, bool) {
	rest, found := strings.CutPrefix(strings.TrimSuffix(line, lineBreak), prefix)
	if !found {
		return "", false
	}
	value := strings.Trim(rest, blankSpaceMarks)
	if _, err := time.Parse(time.RFC3339, value); err != nil {
		return "", false
	}
	return value, true
}

func updatedValue(it item) (string, bool) {
	value, ok := plainTime(it.lines[0], updatedKey+keySeparator)
	if !ok {
		return "", false
	}
	parsed, err := frontmatter.Parse([]byte(delimiterLine + strings.Join(it.lines, "") + delimiterLine))
	return value, err == nil && !parsed.Updated.IsZero()
}

func isBlankLine(line string) bool {
	return strings.TrimSpace(line) == ""
}

func firstLevelIndent(it item) (string, bool) {
	if !isBlockMapping(it) {
		return "", false
	}
	at := slices.IndexFunc(it.lines[1:], func(line string) bool {
		return !isBlankLine(line) && !strings.HasPrefix(strings.TrimSpace(line), commentMark)
	})
	if at < 0 {
		return "", false
	}
	line := it.lines[at+1]
	indent := lineIndent(line)
	return indent, indent != "" && !strings.HasPrefix(line[len(indent):], flowOpening)
}

func liftModified(items []item) []item {
	at := indexOfKey(items, metadataKey)
	if at < 0 {
		return items
	}
	metadata, value := withoutModified(items[at])
	if value == "" {
		return items
	}
	lifted := slices.Clone(items)
	for i := range lifted {
		if lifted[i].key == updatedKey {
			lifted[i].key = ""
		}
	}
	position := at + 1
	if len(metadata.lines) == 1 {
		lifted = slices.Delete(lifted, at, at+1)
		position = at
	} else {
		lifted[at] = metadata
	}
	if _, typed := metadataTypeValue(metadata); !typed {
		if typeAt := indexOfKey(lifted, typeKey); typeAt >= 0 {
			position = typeAt + 1
		}
	}
	updated := item{key: updatedKey, lines: []string{updatedKey + keySeparator + " " + value + lineBreak}}
	return slices.Insert(lifted, position, updated)
}

func withoutModified(it item) (item, string) {
	indent, ok := firstLevelIndent(it)
	if !ok {
		return it, ""
	}
	prefix := indent + modifiedKey + keySeparator
	at := slices.IndexFunc(it.lines, func(line string) bool { return strings.HasPrefix(line, prefix) })
	if at < 0 {
		return it, ""
	}
	value, ok := plainTime(it.lines[at], prefix)
	if !ok {
		return it, ""
	}
	parsed, found := frontmatter.NestedScalar([]byte(strings.Join(it.lines, "")), metadataKey, modifiedKey)
	if !found || parsed != value {
		return it, ""
	}
	rest := item{key: it.key, lines: slices.Delete(slices.Clone(it.lines), at, at+1)}
	if !slices.ContainsFunc(rest.lines[1:], func(line string) bool { return !isBlankLine(line) }) {
		rest.lines = rest.lines[:1]
		return rest, value
	}
	if _, supported := firstLevelIndent(rest); !supported {
		return it, ""
	}
	return rest, value
}

func mergeNeutralUpdated(items []item) []item {
	at := indexOfKey(items, updatedKey)
	if at < 0 {
		return items
	}
	value, ok := updatedValue(items[at])
	if !ok {
		return items
	}
	modifiedLine := modifiedKey + keySeparator + " " + value + lineBreak
	trailing := items[at].lines[1:]

	var preamble []string
	var sections []item
	extraAt := indexOfKey(items, extraKey)
	if extraAt >= 0 {
		preamble, sections = splitItems(items[extraAt].lines)
	}
	if metadataAt := indexOfKey(sections, metadataKey); metadataAt >= 0 {
		indent, supported := firstLevelIndent(sections[metadataAt])
		if !supported {
			return items
		}
		sections[metadataAt] = withModifiedLine(sections[metadataAt], indent, indent+modifiedLine)
		items[extraAt].lines = joinLines(preamble, sections)
		items[at] = item{lines: trailing}
		return items
	}

	if metadataAt := indexOfKey(items, metadataKey); metadataAt >= 0 {
		items[metadataAt].lines = append(slices.Clone(items[metadataAt].lines), metadataIndent+modifiedLine)
		items[at] = item{lines: trailing}
		return items
	}
	items[at] = item{key: metadataKey, lines: append([]string{metadataLine + lineBreak, metadataIndent + modifiedLine}, trailing...)}
	return items
}

func withModifiedLine(metadata item, indent, line string) item {
	lines := slices.Clone(metadata.lines)
	found := slices.IndexFunc(lines, func(l string) bool {
		return strings.HasPrefix(l, indent+modifiedKey+keySeparator)
	})
	if found < 0 {
		end := len(lines)
		for isBlankLine(lines[end-1]) {
			end--
		}
		return item{key: metadata.key, lines: slices.Insert(lines, end, line)}
	}
	end := found + 1
	for end < len(lines) && strings.HasPrefix(lines[end], indent) && len(lineIndent(lines[end])) > len(indent) {
		end++
	}
	return item{key: metadata.key, lines: slices.Replace(lines, found, end, line)}
}
