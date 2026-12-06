package usagescan

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadState(t *testing.T) {
	t.Run("missing file gives empty state", func(t *testing.T) {
		state, err := LoadState(filepath.Join(t.TempDir(), "s.json"))
		require.NoError(t, err)
		assert.Equal(t, State{}, state)
	})

	t.Run("corrupt file gives empty state", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "s.json")
		require.NoError(t, os.WriteFile(path, []byte("{broken"), 0o600))

		state, err := LoadState(path)
		require.NoError(t, err)
		assert.Equal(t, State{}, state)
	})

	t.Run("other version gives empty state", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "s.json")
		require.NoError(t, os.WriteFile(path, []byte(`{"version":99,"since":"2026-01-01"}`), 0o600))

		state, err := LoadState(path)
		require.NoError(t, err)
		assert.Equal(t, State{}, state)
	})
}

func TestSaveState(t *testing.T) {
	t.Run("round trips and leaves no temp file", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "sub", "s.json")
		want := State{
			Version: StateVersion,
			Since:   "2026-12-01",
			Files:   map[string]FileState{"a/b.jsonl": {Size: 10, Offset: 8}},
			Counts:  map[string]map[string]int{"global/skills/x/SKILL.md": {"2026-12-01": 2}},
			Recent:  []string{"t1"},
		}
		require.NoError(t, SaveState(path, want))

		got, err := LoadState(path)
		require.NoError(t, err)
		assert.Equal(t, want, got)

		entries, err := os.ReadDir(filepath.Dir(path))
		require.NoError(t, err)
		assert.Len(t, entries, 1)
	})
}
