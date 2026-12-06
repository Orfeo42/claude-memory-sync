package hotcache

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWrite(t *testing.T) {
	t.Run("writes digest into hot block", func(t *testing.T) {
		memoryDir := t.TempDir()

		result, err := Write(memoryDir, 1024, strings.NewReader("some digest content"))
		require.NoError(t, err)
		assert.True(t, result.Written)
		assert.Empty(t, result.Reason)
	})

	t.Run("digest too large is reported without error", func(t *testing.T) {
		memoryDir := t.TempDir()

		result, err := Write(memoryDir, 4, strings.NewReader("way too long for the limit"))
		require.NoError(t, err)
		assert.False(t, result.Written)
		assert.Equal(t, "digest too large", result.Reason)
	})

	t.Run("empty digest is reported without error", func(t *testing.T) {
		memoryDir := t.TempDir()

		result, err := Write(memoryDir, 1024, strings.NewReader("   \n  "))
		require.NoError(t, err)
		assert.False(t, result.Written)
		assert.Equal(t, "empty digest", result.Reason)
	})
}

func TestExtractDigest(t *testing.T) {
	t.Run("returns content between hot markers", func(t *testing.T) {
		content := "# Index\n\n<!-- HOT:BEGIN -->\nline one\nline two\n<!-- HOT:END -->\n"

		assert.Equal(t, "line one\nline two", ExtractDigest(content))
	})

	t.Run("missing markers return empty", func(t *testing.T) {
		assert.Empty(t, ExtractDigest("# Index\n"))
	})

	t.Run("end before begin returns empty", func(t *testing.T) {
		assert.Empty(t, ExtractDigest("<!-- HOT:END -->\nx\n<!-- HOT:BEGIN -->\n"))
	})
}

func TestRemove(t *testing.T) {
	t.Run("removes the block and its trailing blank line", func(t *testing.T) {
		dir := t.TempDir()
		content := "# Memory index\n\n<!-- HOT:BEGIN -->\ndigest\n<!-- HOT:END -->\n\n- [A](a.md) — x\n"
		require.NoError(t, os.WriteFile(filepath.Join(dir, "MEMORY.md"), []byte(content), 0o600))

		removed, err := Remove(dir)
		require.NoError(t, err)
		assert.True(t, removed)

		got, err := os.ReadFile(filepath.Join(dir, "MEMORY.md"))
		require.NoError(t, err)
		assert.Equal(t, "# Memory index\n\n- [A](a.md) — x\n", string(got))
	})

	t.Run("round trip with Write restores the original index", func(t *testing.T) {
		dir := t.TempDir()
		original := "# Memory index\n\n- [A](a.md) — x\n"
		require.NoError(t, os.WriteFile(filepath.Join(dir, "MEMORY.md"), []byte(original), 0o600))
		_, err := Write(dir, 1024, strings.NewReader("digest"))
		require.NoError(t, err)

		removed, err := Remove(dir)
		require.NoError(t, err)
		assert.True(t, removed)

		got, err := os.ReadFile(filepath.Join(dir, "MEMORY.md"))
		require.NoError(t, err)
		assert.Equal(t, original, string(got))
	})

	t.Run("no block leaves the file untouched", func(t *testing.T) {
		dir := t.TempDir()
		content := "# Memory index\n\n- [A](a.md) — x\n"
		require.NoError(t, os.WriteFile(filepath.Join(dir, "MEMORY.md"), []byte(content), 0o600))

		removed, err := Remove(dir)
		require.NoError(t, err)
		assert.False(t, removed)

		got, err := os.ReadFile(filepath.Join(dir, "MEMORY.md"))
		require.NoError(t, err)
		assert.Equal(t, content, string(got))
	})

	t.Run("missing index is not an error", func(t *testing.T) {
		removed, err := Remove(t.TempDir())
		require.NoError(t, err)
		assert.False(t, removed)
	})
}
