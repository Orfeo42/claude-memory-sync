package workrepo

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"claude-memory-sync/internal/layout"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/gitutil/gittest"
)

func newTestWorkDir(t *testing.T) string {
	t.Helper()

	repoDir := filepath.Join(t.TempDir(), "canonical.git")
	gittest.InitBareRepo(t, repoDir)

	workDir := t.TempDir()
	gittest.RunGit(t, "", nil, "clone", repoDir, workDir)
	gittest.RunGit(t, workDir, nil, "config", "user.name", "memory-synthesizer")
	gittest.RunGit(t, workDir, nil, "config", "user.email", "memory-synthesizer@local")

	require.NoError(t, os.WriteFile(filepath.Join(workDir, "README.md"), []byte("seed"), 0o600))
	gittest.RunGit(t, workDir, nil, "add", "-A")
	gittest.RunGit(t, workDir, nil, "commit", "-m", "seed")
	gittest.RunGit(t, workDir, nil, "push", "origin", "main")

	return workDir
}

func TestCommit(t *testing.T) {
	t.Run("no changes returns false", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		lock := filepath.Join(t.TempDir(), "canonical.lock")

		committed, err := Commit(context.Background(), CommitOptions{WorkDir: workDir, Lock: lock, Message: "no-op", Pathspec: "."})
		require.NoError(t, err)
		assert.False(t, committed)
	})

	t.Run("staged changes are committed", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		lock := filepath.Join(t.TempDir(), "canonical.lock")

		require.NoError(t, os.WriteFile(filepath.Join(workDir, "projects.md"), []byte("new content"), 0o600))

		committed, err := Commit(context.Background(), CommitOptions{WorkDir: workDir, Lock: lock, Message: "add projects", Pathspec: "."})
		require.NoError(t, err)
		assert.True(t, committed)

		log := gittest.RunGit(t, workDir, nil, "log", "-1", "--format=%s")
		assert.Contains(t, log, "add projects")
	})

	t.Run("missing pathspec returns false", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		lock := filepath.Join(t.TempDir(), "canonical.lock")

		committed, err := Commit(context.Background(), CommitOptions{WorkDir: workDir, Lock: lock, Message: "no-op", Pathspec: layout.NotesDir("new")})
		require.NoError(t, err)
		assert.False(t, committed)
	})

	t.Run("removed tracked pathspec is committed", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		lock := filepath.Join(t.TempDir(), "canonical.lock")
		commitFile(t, workDir, layout.Rule("a.md"), "a")
		require.NoError(t, os.RemoveAll(filepath.Join(workDir, filepath.FromSlash(layout.RulesDir()))))

		committed, err := Commit(context.Background(), CommitOptions{WorkDir: workDir, Lock: lock, Message: "drop rules", Pathspec: layout.RulesDir()})
		require.NoError(t, err)
		assert.True(t, committed)
		assert.Empty(t, strings.TrimSpace(gittest.RunGit(t, workDir, nil, "status", "--porcelain")))
	})

	t.Run("existing pathspec is committed", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		lock := filepath.Join(t.TempDir(), "canonical.lock")

		memoryDir := filepath.Join(workDir, filepath.FromSlash(layout.NotesDir("new")))
		require.NoError(t, os.MkdirAll(memoryDir, 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(memoryDir, "foo.md"), []byte("x"), 0o600))

		committed, err := Commit(context.Background(), CommitOptions{WorkDir: workDir, Lock: lock, Message: "add foo", Pathspec: layout.NotesDir("new")})
		require.NoError(t, err)
		assert.True(t, committed)
	})
}

func TestPush(t *testing.T) {
	t.Run("pushes local commits to origin main", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		lock := filepath.Join(t.TempDir(), "canonical.lock")
		require.NoError(t, os.WriteFile(filepath.Join(workDir, "new.md"), []byte("new"), 0o600))
		gittest.RunGit(t, workDir, nil, "add", "-A")
		gittest.RunGit(t, workDir, nil, "commit", "-m", "new")

		require.NoError(t, Push(context.Background(), workDir, lock))

		local := gittest.RunGit(t, workDir, nil, "rev-parse", "HEAD")
		remote := gittest.RunGit(t, workDir, nil, "rev-parse", "origin/main")
		assert.Equal(t, local, remote)
	})

	t.Run("failing push returns error", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		lock := filepath.Join(t.TempDir(), "canonical.lock")
		gittest.RunGit(t, workDir, nil, "remote", "set-url", "origin", filepath.Join(t.TempDir(), "missing.git"))

		require.Error(t, Push(context.Background(), workDir, lock))
	})

	t.Run("a clone without commits has nothing to push", func(t *testing.T) {
		reposDir, bare, workDir := newEmptyStoreFixture(t)
		require.NoError(t, EnsureWork(t.Context(), reposDir, workDir))

		require.NoError(t, Push(t.Context(), workDir, filepath.Join(t.TempDir(), "canonical.lock")))

		assert.Empty(t, gittest.RunGit(t, bare, nil, "for-each-ref"))
	})
}

func TestHead(t *testing.T) {
	t.Run("returns the HEAD sha", func(t *testing.T) {
		workDir := newTestWorkDir(t)

		head, err := Head(context.Background(), workDir)
		require.NoError(t, err)
		assert.Equal(t, strings.TrimSpace(gittest.RunGit(t, workDir, nil, "rev-parse", "HEAD")), head)
	})

	t.Run("fails outside a repo", func(t *testing.T) {
		_, err := Head(context.Background(), t.TempDir())
		require.Error(t, err)
	})
}

func TestCommitPaths(t *testing.T) {
	t.Run("commits a new and a modified file and returns HEAD", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		require.NoError(t, os.WriteFile(filepath.Join(workDir, "README.md"), []byte("changed"), 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(workDir, "new.md"), []byte("new"), 0o600))

		sha, err := CommitPaths(context.Background(), workDir, "update", []string{"README.md", "new.md"})
		require.NoError(t, err)
		assert.Equal(t, strings.TrimSpace(gittest.RunGit(t, workDir, nil, "rev-parse", "HEAD")), sha)
		assert.Empty(t, strings.TrimSpace(gittest.RunGit(t, workDir, nil, "status", "--porcelain")))
		assert.Contains(t, gittest.RunGit(t, workDir, nil, "log", "-1", "--format=%s"), "update")
	})

	t.Run("commits the deletion of a tracked file", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		require.NoError(t, os.Remove(filepath.Join(workDir, "README.md")))

		sha, err := CommitPaths(context.Background(), workDir, "drop", []string{"README.md"})
		require.NoError(t, err)
		assert.NotEmpty(t, sha)
		assert.Empty(t, strings.TrimSpace(gittest.RunGit(t, workDir, nil, "ls-files", "README.md")))
		assert.Empty(t, strings.TrimSpace(gittest.RunGit(t, workDir, nil, "status", "--porcelain")))
	})

	t.Run("leaves an unrelated dirty file uncommitted", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		require.NoError(t, os.WriteFile(filepath.Join(workDir, "new.md"), []byte("new"), 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(workDir, "README.md"), []byte("dirty"), 0o600))

		_, err := CommitPaths(context.Background(), workDir, "add", []string{"new.md"})
		require.NoError(t, err)
		assert.Equal(t, "M README.md", strings.TrimSpace(gittest.RunGit(t, workDir, nil, "status", "--porcelain")))
	})

	t.Run("returns empty when nothing changed", func(t *testing.T) {
		workDir := newTestWorkDir(t)

		sha, err := CommitPaths(context.Background(), workDir, "noop", []string{"README.md"})
		require.NoError(t, err)
		assert.Empty(t, sha)
	})

	t.Run("empty paths returns empty", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		require.NoError(t, os.WriteFile(filepath.Join(workDir, "new.md"), []byte("new"), 0o600))

		sha, err := CommitPaths(context.Background(), workDir, "noop", nil)
		require.NoError(t, err)
		assert.Empty(t, sha)
	})
}

func TestChangedPaths(t *testing.T) {
	t.Run("lists added, modified and deleted paths", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		require.NoError(t, os.WriteFile(filepath.Join(workDir, "gone.md"), []byte("x"), 0o600))
		gittest.RunGit(t, workDir, nil, "add", "-A")
		gittest.RunGit(t, workDir, nil, "commit", "-m", "base")
		from, err := Head(context.Background(), workDir)
		require.NoError(t, err)

		require.NoError(t, os.WriteFile(filepath.Join(workDir, "added.md"), []byte("a"), 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(workDir, "README.md"), []byte("changed"), 0o600))
		require.NoError(t, os.Remove(filepath.Join(workDir, "gone.md")))
		to, err := CommitPaths(context.Background(), workDir, "change", []string{"added.md", "README.md", "gone.md"})
		require.NoError(t, err)

		paths, err := ChangedPaths(context.Background(), workDir, from, to)
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{"added.md", "README.md", "gone.md"}, paths)
	})
}
