package workrepo

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitutil/gittest"
)

func commitAll(t *testing.T, workDir, message string) string {
	t.Helper()
	gittest.RunGit(t, workDir, nil, "add", "-A")
	gittest.RunGit(t, workDir, nil, "commit", "-m", message)
	return strings.TrimSpace(gittest.RunGit(t, workDir, nil, "rev-parse", "HEAD"))
}

func TestRevert(t *testing.T) {
	t.Run("restores tree after add, modify and rename", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		require.NoError(t, os.WriteFile(filepath.Join(workDir, "old.md"), []byte("old content line"), 0o600))
		commitAll(t, workDir, "add old")

		require.NoError(t, os.Rename(filepath.Join(workDir, "old.md"), filepath.Join(workDir, "new.md")))
		require.NoError(t, os.WriteFile(filepath.Join(workDir, "README.md"), []byte("changed"), 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(workDir, "added.md"), []byte("added"), 0o600))
		change := commitAll(t, workDir, "change")

		got, err := Revert(context.Background(), workDir, change)
		require.NoError(t, err)

		head := strings.TrimSpace(gittest.RunGit(t, workDir, nil, "rev-parse", "HEAD"))
		assert.Equal(t, head, got)
		assert.NotEqual(t, change, got)

		readme, err := os.ReadFile(filepath.Join(workDir, "README.md"))
		require.NoError(t, err)
		assert.Equal(t, "seed", string(readme))
		assert.FileExists(t, filepath.Join(workDir, "old.md"))
		assert.NoFileExists(t, filepath.Join(workDir, "new.md"))
		assert.NoFileExists(t, filepath.Join(workDir, "added.md"))
		assert.Empty(t, strings.TrimSpace(gittest.RunGit(t, workDir, nil, "status", "--porcelain")))
	})

	t.Run("conflicting later edit is a conflict and leaves a clean tree", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		require.NoError(t, os.WriteFile(filepath.Join(workDir, "README.md"), []byte("first"), 0o600))
		change := commitAll(t, workDir, "first edit")
		require.NoError(t, os.WriteFile(filepath.Join(workDir, "README.md"), []byte("second"), 0o600))
		later := commitAll(t, workDir, "second edit")

		_, err := Revert(context.Background(), workDir, change)
		require.ErrorIs(t, err, domain.ErrConflict)

		assert.Equal(t, later, strings.TrimSpace(gittest.RunGit(t, workDir, nil, "rev-parse", "HEAD")))
		assert.Empty(t, strings.TrimSpace(gittest.RunGit(t, workDir, nil, "status", "--porcelain")))
		assert.NoFileExists(t, filepath.Join(workDir, ".git", "REVERT_HEAD"))
	})

	t.Run("unknown sha is not found", func(t *testing.T) {
		workDir := newTestWorkDir(t)

		_, err := Revert(context.Background(), workDir, "deadbeefdeadbeefdeadbeefdeadbeefdeadbeef")
		require.ErrorIs(t, err, domain.ErrNotFound)
	})

	t.Run("empty commit is a conflict", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		gittest.RunGit(t, workDir, nil, "commit", "--allow-empty", "-m", "empty")
		empty := strings.TrimSpace(gittest.RunGit(t, workDir, nil, "rev-parse", "HEAD"))

		_, err := Revert(context.Background(), workDir, empty)
		require.ErrorIs(t, err, domain.ErrConflict)
		assert.Empty(t, strings.TrimSpace(gittest.RunGit(t, workDir, nil, "status", "--porcelain")))
	})
}
