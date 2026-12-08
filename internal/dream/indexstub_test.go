package dream

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/guardrails"
)

func writeStubTestFile(t *testing.T, workDir, rel, content string) {
	t.Helper()
	full := filepath.Join(workDir, filepath.FromSlash(rel))
	require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o750))
	require.NoError(t, os.WriteFile(full, []byte(content), 0o600))
}

func TestStubIndexes(t *testing.T) {
	t.Run("stubs differing indexes, skips stubs, never creates", func(t *testing.T) {
		workDir := t.TempDir()
		writeStubTestFile(t, workDir, "projects/HOME-dev-lib/memory/MEMORY.md", "# Memory index\n\n- [a](a.md) — x\n")
		writeStubTestFile(t, workDir, "projects/HOME-dev-app/memory/MEMORY.md", "<!-- digest -->\nx\n<!-- end -->\n")
		writeStubTestFile(t, workDir, "projects/HOME-dev-ok/memory/MEMORY.md", guardrails.IndexStub)
		writeStubTestFile(t, workDir, "projects/HOME-dev-none/memory/a.md", "entry\n")

		changed, err := StubIndexes(workDir)
		require.NoError(t, err)

		assert.Equal(t, []string{"projects/HOME-dev-app/memory/MEMORY.md", "projects/HOME-dev-lib/memory/MEMORY.md"}, changed)
		for _, project := range []string{"HOME-dev-app", "HOME-dev-lib"} {
			got, err := os.ReadFile(filepath.Join(workDir, "projects", project, "memory", "MEMORY.md"))
			require.NoError(t, err)
			assert.Equal(t, guardrails.IndexStub, string(got))
		}
		assert.NoFileExists(t, filepath.Join(workDir, "projects", "HOME-dev-none", "memory", "MEMORY.md"))
	})

	t.Run("second call changes nothing", func(t *testing.T) {
		workDir := t.TempDir()
		writeStubTestFile(t, workDir, "projects/HOME-dev-app/memory/MEMORY.md", "old\n")

		_, err := StubIndexes(workDir)
		require.NoError(t, err)
		changed, err := StubIndexes(workDir)
		require.NoError(t, err)

		assert.Empty(t, changed)
	})

	t.Run("no projects directory returns an empty list", func(t *testing.T) {
		changed, err := StubIndexes(t.TempDir())
		require.NoError(t, err)
		assert.Empty(t, changed)
	})
}
