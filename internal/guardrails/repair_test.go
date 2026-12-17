package guardrails_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"claude-memory-sync/internal/frontmatter"
	"claude-memory-sync/internal/guardrails"
)

func TestRepair(t *testing.T) {
	const clean = "---\nname: foo\ndescription: d\ntype: user\n---\nbody\n"
	fakeToken := "gh" + "p_" + strings.Repeat("a", 24)

	t.Run("clean note is unchanged", func(t *testing.T) {
		got := guardrails.Repair("foo.md", []byte(clean))

		assert.Equal(t, clean, string(got.Content))
		assert.Equal(t, []string{}, got.Fixes)
	})

	t.Run("hidden character is fixed", func(t *testing.T) {
		got := guardrails.Repair("foo.md", []byte(strings.Replace(clean, "body", "bo\u202edy", 1)))

		assert.Equal(t, []string{guardrails.FixHiddenText}, got.Fixes)
		assert.NoError(t, guardrails.ScanHidden(got.Content))
	})

	t.Run("secret is redacted", func(t *testing.T) {
		got := guardrails.Repair("foo.md", []byte(strings.Replace(clean, "body", fakeToken, 1)))

		assert.Equal(t, []string{guardrails.FixSecret}, got.Fixes)
		assert.NoError(t, guardrails.ScanSecrets(got.Content))
	})

	t.Run("missing type becomes unknown", func(t *testing.T) {
		got := guardrails.Repair("foo.md", []byte("---\nname: foo\ndescription: d\n---\nbody\n"))

		assert.Equal(t, []string{frontmatter.FixType}, got.Fixes)
		assert.Contains(t, string(got.Content), "type: unknown")
	})

	t.Run("all fixes combine in order", func(t *testing.T) {
		input := "---\nname: foo\ndescription: d\n---\nbo\u202edy " + fakeToken + "\n"

		got := guardrails.Repair("foo.md", []byte(input))

		assert.Equal(t, []string{guardrails.FixHiddenText, guardrails.FixSecret, frontmatter.FixType}, got.Fixes)
	})
}
