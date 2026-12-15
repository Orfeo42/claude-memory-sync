package tooladapter_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/tooladapter"
)

func TestAdapterErrorError(t *testing.T) {
	t.Run("unknown path message", func(t *testing.T) {
		require.Equal(t, "tool path has no place in the knowledge base", tooladapter.ErrUnknownPath.Error())
	})
	t.Run("malformed message", func(t *testing.T) {
		require.Equal(t, "content cannot be converted", tooladapter.ErrMalformed.Error())
	})
}
