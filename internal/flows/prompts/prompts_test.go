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
			"distill-scan",
			"distill-write",
			"dream-facts",
			"dream-facts-judge",
			"dream-facts-lift",
			"dream-fidelity",
			"dream-plan",
			"dream-topics",
			"dream-topics-curate",
			"hotcache-digest",
			"intake-judge",
			"proposal-chat",
			"taskmine-cleanup",
			"taskmine-draft",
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
