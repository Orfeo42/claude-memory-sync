package syncer

import (
	"os"
	"path/filepath"
	"testing"

	"claude-memory-sync/internal/domain"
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

func TestSentFiles(t *testing.T) {
	t.Run("missing file is unknown and empty", func(t *testing.T) {
		files, known, err := loadSentFiles(filepath.Join(t.TempDir(), "missing.json"))
		require.NoError(t, err)
		assert.False(t, known)
		assert.Empty(t, files)
	})

	t.Run("round-trips saved files", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "state", "sent.json")
		want := map[string]string{"global/rules/a.md": "aa", "global/rules/b.md": "bb"}

		require.NoError(t, saveSentFiles(path, want))

		got, known, err := loadSentFiles(path)
		require.NoError(t, err)
		assert.True(t, known)
		assert.Equal(t, want, got)
	})

	t.Run("a list of paths from the previous agent is read with empty hashes", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "sent.json")
		require.NoError(t, os.WriteFile(path, []byte(`["global/rules/a.md","global/rules/b.md"]`), 0o600))

		got, known, err := loadSentFiles(path)
		require.NoError(t, err)
		assert.True(t, known)
		assert.Equal(t, map[string]string{"global/rules/a.md": "", "global/rules/b.md": ""}, got)
	})

	t.Run("a corrupt file is an error", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "sent.json")
		require.NoError(t, os.WriteFile(path, []byte("{not json"), 0o600))

		_, _, err := loadSentFiles(path)
		require.ErrorIs(t, err, domain.ErrInternal)
	})
}
