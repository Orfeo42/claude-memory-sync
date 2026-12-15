package claude

import (
	"log/slog"
	"strings"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/tooladapter"
)

func frontmatterFromNeutral(content string, isRule bool) (string, error) {
	doc, ok := parseDocument(content)
	if !ok {
		return content, nil
	}
	items := make([]item, 0, len(doc.items))
	for _, it := range doc.items {
		converted, err := toolItem(it, isRule)
		if err != nil {
			return "", err
		}
		items = append(items, converted)
	}
	doc.items = items
	return doc.render(), nil
}

func toolItem(it item, isRule bool) (item, error) {
	switch it.key {
	case typeKey:
		if len(it.lines) != 1 {
			return item{}, domain.Error(tooladapter.ErrMalformed, "type item spans several lines", slog.String("key", it.key))
		}
		return item{key: metadataKey, lines: []string{metadataLine + lineBreak, metadataIndent + it.lines[0]}}, nil
	case appliesToKey:
		if isRule {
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
