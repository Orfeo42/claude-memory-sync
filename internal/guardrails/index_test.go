package guardrails_test

import (
	"os"
	"path/filepath"
	"testing"

	"claude-memory-sync/internal/guardrails"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWriteIndexStub(t *testing.T) {
	t.Run("creates the stub when MEMORY.md is missing", func(t *testing.T) {
		dir := t.TempDir()

		require.NoError(t, guardrails.WriteIndexStub(dir))

		got, err := os.ReadFile(filepath.Join(dir, "MEMORY.md"))
		require.NoError(t, err)
		assert.Equal(t, "# Memory index\n", string(got))
		assert.Equal(t, "# Memory index\n", guardrails.IndexStub)
	})

	t.Run("replaces an old index with the stub", func(t *testing.T) {
		dir := t.TempDir()
		old := "# Memory index\n\n<!-- digest -->\nx\n<!-- end -->\n\n- [a](a.md) — entry\n"
		require.NoError(t, os.WriteFile(filepath.Join(dir, "MEMORY.md"), []byte(old), 0o644))

		require.NoError(t, guardrails.WriteIndexStub(dir))

		got, err := os.ReadFile(filepath.Join(dir, "MEMORY.md"))
		require.NoError(t, err)
		assert.Equal(t, guardrails.IndexStub, string(got))
	})

	t.Run("does not touch a file that already is the stub", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "MEMORY.md")
		require.NoError(t, os.WriteFile(path, []byte(guardrails.IndexStub), 0o644))

		require.NoError(t, guardrails.WriteIndexStub(dir))

		info, err := os.Stat(path)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o644), info.Mode().Perm())
	})

	t.Run("fails and creates nothing when the directory is missing", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "missing")

		require.Error(t, guardrails.WriteIndexStub(dir))

		assert.NoDirExists(t, dir)
	})
}
