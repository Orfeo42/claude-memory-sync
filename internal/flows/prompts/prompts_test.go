package prompts

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
)

func TestNames(t *testing.T) {
	t.Run("returns all prompts sorted", func(t *testing.T) {
		assert.Equal(t, []string{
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
			"habits-define",
			"habits-mark",
			"habits-review",
			"habits-sort",
			"intake-judge",
			"lessons-check",
			"lessons-extract",
			"library-chat",
			"library-revise",
			"proposal-chat",
			"taskmine-cleanup",
		}, Names())
	})
}

func TestDescribe(t *testing.T) {
	const maxDescriptionChars = 140

	t.Run("every embedded prompt has a description and a section", func(t *testing.T) {
		for _, name := range Names() {
			info, err := Describe(name)
			require.NoError(t, err, name)
			assert.NotEmpty(t, info.Description, name)
			assert.LessOrEqual(t, len(info.Description), maxDescriptionChars, name)
			assert.Contains(t, []string{"Intake", "Lessons", "Dream", "Library", "Proposals", "Habits"}, info.Section, name)
		}
	})

	t.Run("no catalog entry without an embedded file", func(t *testing.T) {
		for name := range catalog() {
			assert.Contains(t, Names(), name)
		}
	})

	t.Run("unknown name returns not found", func(t *testing.T) {
		_, err := Describe("nope")
		require.ErrorIs(t, err, domain.ErrNotFound)
	})
}

func TestDefault(t *testing.T) {
	t.Run("known name returns file content", func(t *testing.T) {
		want, err := os.ReadFile("intake-judge.md")
		require.NoError(t, err)

		got, err := Default("intake-judge")
		require.NoError(t, err)
		assert.Equal(t, string(want), got)
	})

	t.Run("unknown name returns not found", func(t *testing.T) {
		_, err := Default("nope")
		require.ErrorIs(t, err, domain.ErrNotFound)
	})
}

func TestLegacyTerms(t *testing.T) {
	t.Run("no term returns empty slice", func(t *testing.T) {
		assert.Equal(t, []string{}, LegacyTerms("a rule with applies_to"))
	})

	t.Run("terms come in fixed order without duplicates", func(t *testing.T) {
		content := "paths: x, /memory/, paths: y, global/rules, SKILL.md"
		assert.Equal(t, []string{"global/", "SKILL.md", "paths:", "/memory/"}, LegacyTerms(content))
	})

	t.Run("every legacy term is detected", func(t *testing.T) {
		content := "global/ MEMORY.md CLAUDE.md SKILL.md metadata.type metadata: paths: /memory/"
		assert.Equal(t, []string{"global/", "MEMORY.md", "CLAUDE.md", "SKILL.md", "metadata.type", "metadata:", "paths:", "/memory/"}, LegacyTerms(content))
	})

	t.Run("embedded defaults have no legacy term", func(t *testing.T) {
		for _, name := range Names() {
			content, err := Default(name)
			require.NoError(t, err)
			assert.Empty(t, LegacyTerms(content), name)
		}
	})
}
