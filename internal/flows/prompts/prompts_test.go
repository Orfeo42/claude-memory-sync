package prompts_test

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/flows/prompts"
)

func TestNames(t *testing.T) {
	t.Run("returns all prompts sorted", func(t *testing.T) {
		assert.Equal(t, []string{
			"dream-facts",
			"dream-facts-judge",
			"dream-facts-lift",
			"dream-fidelity",
			"dream-plan",
			"dream-rules",
			"dream-rules-fix",
			"dream-rules-judge",
			"dream-rules-select",
			"dream-skills-judge",
			"dream-skills-review",
			"dream-skills-rewrite",
			"dream-topics",
			"dream-topics-curate",
			"intake-judge",
			"library-chat",
			"library-revise",
			"proposal-chat",
			"taskmine-cleanup",
		}, prompts.Names())
	})
}

func TestDefault(t *testing.T) {
	t.Run("known name returns file content", func(t *testing.T) {
		want, err := os.ReadFile("intake-judge.md")
		require.NoError(t, err)

		got, err := prompts.Default("intake-judge")
		require.NoError(t, err)
		assert.Equal(t, string(want), got)
	})

	t.Run("unknown name returns not found", func(t *testing.T) {
		_, err := prompts.Default("nope")
		require.ErrorIs(t, err, domain.ErrNotFound)
	})
}

func TestLegacyTerms(t *testing.T) {
	t.Run("no term returns empty slice", func(t *testing.T) {
		assert.Equal(t, []string{}, prompts.LegacyTerms("a rule with applies_to"))
	})

	t.Run("terms come in fixed order without duplicates", func(t *testing.T) {
		content := "paths: x, /memory/, paths: y, global/rules, SKILL.md"
		assert.Equal(t, []string{"global/", "SKILL.md", "paths:", "/memory/"}, prompts.LegacyTerms(content))
	})

	t.Run("every legacy term is detected", func(t *testing.T) {
		content := "global/ MEMORY.md CLAUDE.md SKILL.md metadata.type metadata: paths: /memory/"
		assert.Equal(t, []string{"global/", "MEMORY.md", "CLAUDE.md", "SKILL.md", "metadata.type", "metadata:", "paths:", "/memory/"}, prompts.LegacyTerms(content))
	})

	t.Run("embedded defaults have no legacy term", func(t *testing.T) {
		for _, name := range prompts.Names() {
			content, err := prompts.Default(name)
			require.NoError(t, err)
			assert.Empty(t, prompts.LegacyTerms(content), name)
		}
	})
}
