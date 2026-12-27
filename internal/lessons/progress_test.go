package lessons_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/lessons"
)

const progressFileMode = 0o600

func progressWith(t *testing.T, content string) lessons.Progress {
	t.Helper()
	file := filepath.Join(t.TempDir(), "progress.json")
	require.NoError(t, os.WriteFile(file, []byte(content), progressFileMode))
	return lessons.Progress{File: file}
}

func TestProgressLoad(t *testing.T) {
	t.Run("missing file is empty", func(t *testing.T) {
		got, err := lessons.Progress{File: filepath.Join(t.TempDir(), "none.json")}.Load()
		require.NoError(t, err)
		assert.NotNil(t, got)
		assert.Empty(t, got)
	})

	t.Run("stored times are read", func(t *testing.T) {
		got, err := progressWith(t, `{"version":1,"read":{"alice":"2026-03-01T10:00:00.5Z"}}`).Load()
		require.NoError(t, err)
		assert.Equal(t, map[string]time.Time{"alice": planTime(0).Add(time.Second / 2)}, got)
	})

	t.Run("broken JSON is an error", func(t *testing.T) {
		_, err := progressWith(t, `{`).Load()
		require.Error(t, err)
	})

	t.Run("other version is an error", func(t *testing.T) {
		_, err := progressWith(t, `{"version":2,"read":{}}`).Load()
		require.Error(t, err)
	})

	t.Run("unreadable path is an error", func(t *testing.T) {
		_, err := lessons.Progress{File: t.TempDir()}.Load()
		require.Error(t, err)
	})
}

func TestProgressAdvance(t *testing.T) {
	t.Run("only later times replace stored ones", func(t *testing.T) {
		progress := lessons.Progress{File: filepath.Join(t.TempDir(), "state", "progress.json")}
		require.NoError(t, progress.Advance(map[string]time.Time{"alice": planTime(2), "alpha-pc": planTime(2)}))
		require.NoError(t, progress.Advance(map[string]time.Time{"alice": planTime(1), "alpha-pc": planTime(3)}))
		got, err := progress.Load()
		require.NoError(t, err)
		assert.Equal(t, map[string]time.Time{"alice": planTime(2), "alpha-pc": planTime(3)}, got)
	})

	t.Run("empty argument writes nothing", func(t *testing.T) {
		progress := lessons.Progress{File: filepath.Join(t.TempDir(), "progress.json")}
		require.NoError(t, progress.Advance(nil))
		assert.NoFileExists(t, progress.File)
	})

	t.Run("broken file is not overwritten", func(t *testing.T) {
		progress := progressWith(t, `{`)
		require.Error(t, progress.Advance(map[string]time.Time{"alice": planTime(1)}))
		data, err := os.ReadFile(progress.File)
		require.NoError(t, err)
		assert.Equal(t, "{", string(data))
	})
}
