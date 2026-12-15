package lift

import (
	"strings"

	"claude-memory-sync/internal/layout"
)

func Format(op Op) string {
	if op.Kind == KindCovered {
		return "===COVERED: " + op.Target + " <= " + strings.Join(op.Covers, ", ") + "===\n"
	}

	place := layout.Classify(op.Target)
	name := place.File
	marker := "===RULE: "
	if op.Kind == KindSkill {
		name = place.Name
		marker = "===SKILL: "
	}

	var out strings.Builder
	out.WriteString(marker + name + "===\n" + string(op.Content))
	if !strings.HasSuffix(string(op.Content), "\n") {
		out.WriteString("\n")
	}
	out.WriteString(endMarker + "\n" + sourcesLabel + " " + strings.Join(op.Sources, ", ") + "\n")
	if len(op.Covers) > 0 {
		out.WriteString(coversLabel + " " + strings.Join(op.Covers, ", ") + "\n")
	}
	return out.String()
}
