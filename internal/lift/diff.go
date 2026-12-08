package lift

import "strings"

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

func changePercent(oldText, newText string) int {
	a, b := splitLines(oldText), splitLines(newText)
	common := lcsLength(a, b)
	changed := (len(a) - common) + (len(b) - common)
	return changed * 100 / max(len(a), 1)
}

func lcsLength(a, b []string) int {
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for i := range a {
		for j := range b {
			if a[i] == b[j] {
				cur[j+1] = prev[j] + 1
			} else {
				cur[j+1] = max(prev[j+1], cur[j])
			}
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}
