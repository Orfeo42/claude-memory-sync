package frontmatter

import (
	"bytes"
	"reflect"
	"slices"

	"go.yaml.in/yaml/v4"
)

func Extends(old, updated []byte) bool {
	oldKeys, oldBody, ok := splitMapping(old)
	if !ok {
		return false
	}
	newKeys, newBody, ok := splitMapping(updated)
	if !ok {
		return false
	}
	return bytes.Equal(oldBody, newBody) && containsAll(newKeys, oldKeys)
}

func splitMapping(content []byte) (map[string]any, []byte, bool) {
	lines := bytes.SplitAfter(content, []byte("\n"))
	if !isDelimiter(lines[0]) {
		return map[string]any{}, content, true
	}
	offset := slices.IndexFunc(lines[1:], isDelimiter)
	if offset < 0 {
		return map[string]any{}, content, true
	}
	closing := offset + 1
	keys := map[string]any{}
	if err := yaml.Unmarshal(bytes.Join(lines[1:closing], nil), &keys); err != nil {
		return nil, nil, false
	}
	return keys, bytes.Join(lines[closing+1:], nil), true
}

func containsAll(have, want map[string]any) bool {
	for key, wanted := range want {
		found, present := have[key]
		if !present {
			return false
		}
		wantedMap, wantedIsMap := wanted.(map[string]any)
		foundMap, foundIsMap := found.(map[string]any)
		if wantedIsMap && foundIsMap {
			if !containsAll(foundMap, wantedMap) {
				return false
			}
			continue
		}
		if !reflect.DeepEqual(found, wanted) {
			return false
		}
	}
	return true
}
