package gitserver_test

import (
	"os"
	"path/filepath"
	"testing"

	"claude-memory-sync/internal/gitserver"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEnsureCanonical(t *testing.T) {
	t.Run("creates the repository once", func(t *testing.T) {
		root := t.TempDir()

		require.NoError(t, gitserver.EnsureCanonical(t.Context(), root))
		require.NoError(t, gitserver.EnsureCanonical(t.Context(), root))

		exists, err := gitserver.RepoExists(gitserver.CanonicalDir(root))
		require.NoError(t, err)
		assert.True(t, exists)
	})
}

func TestEnsureClient(t *testing.T) {
	t.Run("creates the client repository without hooks", func(t *testing.T) {
		root := t.TempDir()

		dir, err := gitserver.EnsureClient(t.Context(), root, "alpha-pc")
		require.NoError(t, err)

		assert.Equal(t, filepath.Join(root, "clients", "alpha-pc.git"), dir)
		assert.NoFileExists(t, filepath.Join(dir, "hooks", "pre-receive"))
		_, err = os.Stat(filepath.Join(dir, "HEAD"))
		require.NoError(t, err)
	})

	t.Run("is idempotent", func(t *testing.T) {
		root := t.TempDir()

		first, err := gitserver.EnsureClient(t.Context(), root, "alpha-pc")
		require.NoError(t, err)
		second, err := gitserver.EnsureClient(t.Context(), root, "alpha-pc")
		require.NoError(t, err)

		assert.Equal(t, first, second)
	})

	t.Run("rejects an invalid name", func(t *testing.T) {
		_, err := gitserver.EnsureClient(t.Context(), t.TempDir(), "../escape")
		require.Error(t, err)
	})
}
