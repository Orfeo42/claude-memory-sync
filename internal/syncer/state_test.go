package syncer

import (
	"path/filepath"
	"testing"

	"claude-memory-sync/internal/manifest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadManifest(t *testing.T) {
	t.Run("returns empty manifest when state file does not exist", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "missing.json")

		got, err := loadManifest(path)
		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("round-trips a saved manifest", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "state", "client.json")
		want := manifest.Manifest{{Path: "global/CLAUDE.md", SHA256: "abc", Size: 5}}

		require.NoError(t, saveManifest(path, want))

		got, err := loadManifest(path)
		require.NoError(t, err)
		assert.Equal(t, want, got)
	})
}

func TestSaveManifest(t *testing.T) {
	t.Run("creates parent directories", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "nested", "dir", "client.json")

		err := saveManifest(path, manifest.Manifest{})
		require.NoError(t, err)
		assert.FileExists(t, path)
	})
}

func TestPathSet(t *testing.T) {
	t.Run("missing file is an empty set", func(t *testing.T) {
		set, err := loadPathSet(filepath.Join(t.TempDir(), "missing.json"))
		require.NoError(t, err)
		assert.Empty(t, set)
	})

	t.Run("round-trips a saved set", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "state", "set.json")
		want := map[string]bool{"global/rules/a.md": true, "global/rules/b.md": true}

		require.NoError(t, savePathSet(path, want))

		got, err := loadPathSet(path)
		require.NoError(t, err)
		assert.Equal(t, want, got)
	})
}
