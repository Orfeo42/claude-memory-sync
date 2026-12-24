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

const (
	revertPage    = "page.md"
	droppedPrefix = "drop:"
)

func dropMarked(path string, content []byte) ([]byte, bool) {
	if path != revertPage {
		return nil, false
	}
	var kept []string
	for line := range strings.Lines(string(content)) {
		if !strings.HasPrefix(line, droppedPrefix) {
			kept = append(kept, line)
		}
	}
	return []byte(strings.Join(kept, "")), true
}

func writeAndCommit(t *testing.T, workDir, name, content, message string) string {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(workDir, name), []byte(content), 0o600))
	return commitAll(t, workDir, message)
}

func assertRefused(t *testing.T, workDir, sha string) {
	t.Helper()
	before := headOf(t, workDir)

	_, err := RevertIgnoring(context.Background(), workDir, sha, dropMarked)

	require.ErrorIs(t, err, domain.ErrConflict)
	assert.Equal(t, before, headOf(t, workDir))
	assert.Empty(t, strings.TrimSpace(gittest.RunGit(t, workDir, nil, "status", "--porcelain")))
	assert.NoFileExists(t, filepath.Join(workDir, ".git", "REVERT_HEAD"))
}

func TestRevertIgnoring(t *testing.T) {
	const (
		original = "title\n\none\n\nmiddle\n\ndrop: a\n"
		changed  = "title\n\ntwo\n\nmiddle\n\ndrop: b\n"
		dropped  = "title\n\ntwo\n\nmiddle\n\n"
		restored = "title\n\none\n\nmiddle\n\n"
	)

	t.Run("conflict only in the ignored part succeeds with the default message", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		writeAndCommit(t, workDir, revertPage, original, "add page")
		change := writeAndCommit(t, workDir, revertPage, changed, "change page")
		writeAndCommit(t, workDir, revertPage, dropped, "drop the part")
		counter := &CommitCounter{}

		got, err := RevertIgnoring(WithCommitCounter(context.Background(), counter), workDir, change, dropMarked)

		require.NoError(t, err)
		assert.Equal(t, headOf(t, workDir), got)
		content, err := os.ReadFile(filepath.Join(workDir, revertPage))
		require.NoError(t, err)
		assert.Equal(t, restored, string(content))
		assert.Equal(t, "Revert \"change page\"\n\nThis reverts commit "+change+".\n\n", gittest.RunGit(t, workDir, nil, "log", "-1", "--format=%B"))
		assert.Empty(t, strings.TrimSpace(gittest.RunGit(t, workDir, nil, "status", "--porcelain")))
		assert.NoFileExists(t, filepath.Join(workDir, ".git", "REVERT_HEAD"))
		assert.Equal(t, 1, counter.Count())
	})

	t.Run("conflict in the remaining part is refused", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		writeAndCommit(t, workDir, revertPage, original, "add page")
		change := writeAndCommit(t, workDir, revertPage, changed, "change page")
		writeAndCommit(t, workDir, revertPage, "title\n\nthree\n\nmiddle\n\n", "edit again")

		assertRefused(t, workDir, change)
	})

	t.Run("conflict in a file that is not covered is refused", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		writeAndCommit(t, workDir, revertPage, original, "add page")
		require.NoError(t, os.WriteFile(filepath.Join(workDir, revertPage), []byte(changed), 0o600))
		change := writeAndCommit(t, workDir, "README.md", "first", "change both")
		require.NoError(t, os.WriteFile(filepath.Join(workDir, revertPage), []byte(dropped), 0o600))
		writeAndCommit(t, workDir, "README.md", "second", "edit both")

		assertRefused(t, workDir, change)
	})

	t.Run("file deleted later is refused", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		writeAndCommit(t, workDir, revertPage, original, "add page")
		change := writeAndCommit(t, workDir, revertPage, changed, "change page")
		require.NoError(t, os.Remove(filepath.Join(workDir, revertPage)))
		commitAll(t, workDir, "delete page")

		assertRefused(t, workDir, change)
	})

	t.Run("nothing left to take back is refused", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		writeAndCommit(t, workDir, revertPage, original, "add page")
		change := writeAndCommit(t, workDir, revertPage, "title\n\none\n\nmiddle\n\ndrop: b\n", "change the part")
		writeAndCommit(t, workDir, revertPage, restored, "drop the part")

		assertRefused(t, workDir, change)
	})

	t.Run("merge failure is an error but not a conflict", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		writeAndCommit(t, workDir, revertPage, "\x00"+original, "add page")
		change := writeAndCommit(t, workDir, revertPage, "\x00"+changed, "change page")
		head := writeAndCommit(t, workDir, revertPage, "\x00"+dropped, "drop the part")

		_, err := RevertIgnoring(context.Background(), workDir, change, dropMarked)

		require.Error(t, err)
		require.NotErrorIs(t, err, domain.ErrConflict)
		assert.Equal(t, head, headOf(t, workDir))
		assert.Empty(t, strings.TrimSpace(gittest.RunGit(t, workDir, nil, "status", "--porcelain")))
		assert.NoFileExists(t, filepath.Join(workDir, ".git", "REVERT_HEAD"))
	})

	t.Run("clean revert behaves like Revert", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		writeAndCommit(t, workDir, revertPage, original, "add page")
		change := writeAndCommit(t, workDir, revertPage, changed, "change page")

		got, err := RevertIgnoring(context.Background(), workDir, change, dropMarked)

		require.NoError(t, err)
		assert.Equal(t, headOf(t, workDir), got)
		content, err := os.ReadFile(filepath.Join(workDir, revertPage))
		require.NoError(t, err)
		assert.Equal(t, original, string(content))
		assert.Empty(t, strings.TrimSpace(gittest.RunGit(t, workDir, nil, "status", "--porcelain")))
	})
}
