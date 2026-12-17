package guardrails

import (
	"bytes"
	"strings"

	"claude-memory-sync/internal/frontmatter"
	"claude-memory-sync/internal/githook"
	"claude-memory-sync/internal/hiddentext"
)

const (
	FixHiddenText = "hidden_text"
	FixSecret     = "secret"
)

func Repair(name string, content []byte) frontmatter.Repaired {
	fixes := []string{}

	cleaned := hiddentext.Clean(content)
	if !bytes.Equal(cleaned, content) {
		fixes = append(fixes, FixHiddenText)
	}

	redacted := githook.Redact(cleaned)
	if !bytes.Equal(redacted, cleaned) {
		fixes = append(fixes, FixSecret)
	}

	repaired := frontmatter.Repair(redacted, strings.TrimSuffix(name, ".md"))

	return frontmatter.Repaired{Content: repaired.Content, Fixes: append(fixes, repaired.Fixes...)}
}
