package frontmatter

import (
	"strings"

	"go.yaml.in/yaml/v4"
)

func Scalar(value string) string {
	out, err := yaml.Marshal(value)
	if err != nil {
		return `""`
	}
	return strings.TrimRight(string(out), "\n")
}

func IsMapping(block []byte, outer string) bool {
	var parsed map[string]yaml.Node
	if err := yaml.Unmarshal(block, &parsed); err != nil {
		return false
	}
	node, ok := parsed[outer]
	return ok && node.Kind == yaml.MappingNode
}
