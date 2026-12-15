package main

import (
	"testing"

	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
)

func TestCmdCorpus(t *testing.T) {
	t.Run("missing subcommand is rejected", func(t *testing.T) {
		err := cmdCorpus(t.Context(), nil)
		require.ErrorIs(t, err, errUnknownCorpusSubcommand)
	})

	t.Run("unknown subcommand is rejected", func(t *testing.T) {
		err := cmdCorpus(t.Context(), []string{"nope"})
		require.ErrorIs(t, err, errUnknownCorpusSubcommand)
	})

	t.Run("read without the file flag is rejected", func(t *testing.T) {
		err := cmdCorpus(t.Context(), []string{"read", "--work-dir", t.TempDir(), "--project", "alpha-project"})
		require.ErrorIs(t, err, domain.ErrValidation)
	})
}
