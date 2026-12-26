package atomicfile

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWrite(t *testing.T) {
	t.Run("creates the directory and a private file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "state", "alpha.json")

		require.NoError(t, Write(path, []byte("one")))

		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Equal(t, "one", string(raw))
		info, err := os.Stat(path)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
		assert.NoFileExists(t, path+TempSuffix)
	})

	t.Run("replaces an existing file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "alpha.json")
		require.NoError(t, Write(path, []byte("one")))

		require.NoError(t, Write(path, []byte("two")))

		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Equal(t, "two", string(raw))
	})

	t.Run("fails when the directory is a file", func(t *testing.T) {
		parent := filepath.Join(t.TempDir(), "alpha")
		require.NoError(t, os.WriteFile(parent, []byte("x"), 0o600))

		require.Error(t, Write(filepath.Join(parent, "state.json"), []byte("one")))
	})

	t.Run("fails when the temporary path is a directory", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "alpha.json")
		require.NoError(t, os.Mkdir(path+TempSuffix, 0o700))

		require.Error(t, Write(path, []byte("one")))
		assert.NoFileExists(t, path)
	})

	t.Run("removes the temporary file when the target cannot be replaced", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "alpha.json")
		require.NoError(t, os.MkdirAll(filepath.Join(path, "child"), 0o700))

		require.Error(t, Write(path, []byte("one")))
		assert.NoFileExists(t, path+TempSuffix)
	})
}
