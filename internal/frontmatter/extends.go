package frontmatter

import (
	"bytes"
	"reflect"

	"go.yaml.in/yaml/v4"
)

const toolSectionsKey = "extra"

func Extends(old, updated []byte) bool {
	oldKeys, oldBody, ok := splitMapping(old)
	if !ok {
		return false
	}
	return keepsAll(oldKeys, oldBody, updated)
}

func ExtendsBesides(old, updated []byte, tool string) bool {
	oldKeys, oldBody, ok := splitMapping(old)
	if !ok {
		return false
	}
	if sections, isMap := oldKeys[toolSectionsKey].(map[string]any); isMap {
		delete(sections, tool)
		if len(sections) == 0 {
			delete(oldKeys, toolSectionsKey)
		}
	}
	return keepsAll(oldKeys, oldBody, updated)
}

func keepsAll(oldKeys map[string]any, oldBody, updated []byte) bool {
	newKeys, newBody, ok := splitMapping(updated)
	if !ok {
		return false
	}
	return bytes.Equal(oldBody, newBody) && containsAll(newKeys, oldKeys)
}

func splitMapping(content []byte) (map[string]any, []byte, bool) {
	lines, closing := splitBlock(content)
	if closing == 0 {
		return map[string]any{}, content, true
	}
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
