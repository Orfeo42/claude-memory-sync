package supported_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/tooladapter/supported"
)

func TestRegistry(t *testing.T) {
	t.Run("holds the claude adapter", func(t *testing.T) {
		adapter, ok := supported.Registry().For("claude")
		require.True(t, ok)
		require.Equal(t, "claude", adapter.Tool())
	})
	t.Run("holds nothing else", func(t *testing.T) {
		require.Len(t, supported.Registry().Adapters(), 1)
	})
	t.Run("reserves the claude notes index", func(t *testing.T) {
		require.True(t, supported.Registry().ReservesNoteFile("MEMORY.md"))
	})
}
