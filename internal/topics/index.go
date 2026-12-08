package topics

import (
	"maps"
	"slices"
	"strings"
)

func Index(all map[string]Topic) []byte {
	children := childrenOf(all)
	seen := map[string]bool{}
	var out strings.Builder
	out.WriteString("# Topics\n\n")

	for _, slug := range Roots(all) {
		writeBranch(&out, all, children, seen, slug, 0)
	}
	for _, slug := range slices.Sorted(maps.Keys(all)) {
		writeBranch(&out, all, children, seen, slug, 0)
	}
	if len(all) == 0 {
		return []byte("# Topics\n")
	}
	return []byte(out.String())
}

func writeBranch(out *strings.Builder, all map[string]Topic, children map[string][]string, seen map[string]bool, slug string, depth int) {
	if seen[slug] {
		return
	}
	seen[slug] = true
	out.WriteString(strings.Repeat("  ", depth) + "- " + slug)
	if description := oneLine(all[slug].Description); description != "" {
		out.WriteString(": " + description)
	}
	out.WriteString("\n")
	for _, child := range children[slug] {
		writeBranch(out, all, children, seen, child, depth+1)
	}
}

func childrenOf(all map[string]Topic) map[string][]string {
	children := map[string][]string{}
	for _, slug := range slices.Sorted(maps.Keys(all)) {
		parent := all[slug].Parent
		if parent != "" {
			children[parent] = append(children[parent], slug)
		}
	}
	return children
}
