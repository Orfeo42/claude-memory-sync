package frontmatter

import (
	"bytes"
	"errors"
	"slices"
	"time"
	"unicode/utf8"

	"go.yaml.in/yaml/v4"
)

const (
	updatedKey    = "updated"
	typeKey       = "type"
	updatedLayout = "2006-01-02T15:04:05.000Z"
	commentMark   = "#"

	otherLineBreaks = "\r\u0085\u2028\u2029"
)

type blockItem struct {
	key   string
	start int
	end   int
}

func UpdatedOf(content []byte) time.Time {
	doc, err := Parse(content)
	if errors.Is(err, ErrMalformed) {
		return time.Time{}
	}
	return doc.Updated
}

func Newest(dates ...time.Time) time.Time {
	if len(dates) == 0 || slices.ContainsFunc(dates, time.Time.IsZero) {
		return time.Time{}
	}
	return slices.MaxFunc(dates, time.Time.Compare)
}

func SetUpdated(content []byte, at time.Time) []byte {
	lines, closing := splitBlock(content)
	if closing == 0 {
		return content
	}
	block := lines[1:closing]
	items, ok := topLevelItems(block)
	if !ok {
		return content
	}

	position := updatedPosition(items, len(block))
	kept := slices.Clone(block)
	for _, item := range slices.Backward(items) {
		if item.key == updatedKey {
			kept = slices.Delete(kept, item.start, item.end)
		}
	}
	if !at.IsZero() {
		newline := "\n"
		if bytes.HasSuffix(lines[0], []byte("\r\n")) {
			newline = "\r\n"
		}
		kept = slices.Insert(kept, position, []byte(updatedKey+": "+at.UTC().Format(updatedLayout)+newline))
	}

	out := slices.Clone(lines[0])
	out = append(out, bytes.Join(kept, nil)...)
	out = append(out, bytes.Join(lines[closing:], nil)...)

	written, err := Parse(out)
	if errors.Is(err, ErrMalformed) || !written.Updated.Equal(at.Truncate(time.Millisecond)) {
		return content
	}
	return out
}

func updatedPosition(items []blockItem, end int) int {
	at := func(key string) int {
		return slices.IndexFunc(items, func(item blockItem) bool { return item.key == key })
	}
	if first := at(updatedKey); first >= 0 {
		return items[first].start
	}
	if typed := at(typeKey); typed >= 0 {
		return items[typed].end
	}
	if extra := at(toolSectionsKey); extra >= 0 {
		return items[extra].start
	}
	return end
}

func sameLinesInYAML(raw []byte) bool {
	return utf8.Valid(raw) && !bytes.ContainsAny(bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n")), otherLineBreaks)
}

func blockMappingKeys(block [][]byte) ([]*yaml.Node, bool) {
	raw := bytes.Join(block, nil)
	if !sameLinesInYAML(raw) {
		return nil, false
	}
	var document yaml.Node
	if err := yaml.Unmarshal(raw, &document); err != nil {
		return nil, false
	}
	if document.Kind == 0 {
		return nil, true
	}
	mapping := document.Content[0]
	if mapping.Kind != yaml.MappingNode || mapping.Style&yaml.FlowStyle != 0 {
		return nil, false
	}
	keys := make([]*yaml.Node, 0, len(mapping.Content)/2)
	for i := 0; i < len(mapping.Content); i += 2 {
		keys = append(keys, mapping.Content[i])
	}
	return keys, true
}

func topLevelItems(block [][]byte) ([]blockItem, bool) {
	keys, ok := blockMappingKeys(block)
	if !ok {
		return nil, false
	}

	var items []blockItem
	end := len(block)
	for _, key := range slices.Backward(keys) {
		if key.Column != 1 {
			return nil, false
		}
		item := blockItem{key: key.Value, start: key.Line - 1, end: end}
		for item.end > item.start+1 && (len(bytes.TrimSpace(block[item.end-1])) == 0 || bytes.HasPrefix(block[item.end-1], []byte(commentMark))) {
			item.end--
		}
		items = append(items, item)
		end = key.Line - 1
	}
	slices.Reverse(items)
	return items, true
}
