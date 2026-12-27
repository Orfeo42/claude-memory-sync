package workrepo

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitutil/gittest"
)

func newEnsureWorkFixture(t *testing.T) (string, string, string) {
	t.Helper()

	reposDir := filepath.Join(t.TempDir(), "repos")
	bare := filepath.Join(reposDir, "canonical.git")
	gittest.InitBareRepo(t, bare)
	gittest.CommitFiles(t, bare, map[string]string{"README.md": "seed"}, "seed", time.Now())

	workDir := filepath.Join(t.TempDir(), "work")

	return reposDir, bare, workDir
}

func newEmptyStoreFixture(t *testing.T) (string, string, string) {
	t.Helper()

	reposDir := filepath.Join(t.TempDir(), "repos")
	bare := filepath.Join(reposDir, "canonical.git")
	gittest.InitBareRepo(t, bare)

	return reposDir, bare, filepath.Join(t.TempDir(), "work")
}

func headOf(t *testing.T, dir string) string {
	t.Helper()
	return strings.TrimSpace(gittest.RunGit(t, dir, nil, "rev-parse", "HEAD"))
}

func localCommit(t *testing.T, workDir, name string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(workDir, name), []byte(name), 0o600))
	gittest.RunGit(t, workDir, nil, "add", "-A")
	gittest.RunGit(t, workDir, nil, "commit", "-m", name)
}

func TestEnsureWork(t *testing.T) {
	ctx := context.Background()

	t.Run("a file in place of the work dir is a stat error", func(t *testing.T) {
		reposDir, _, workDir := newEnsureWorkFixture(t)
		require.NoError(t, os.WriteFile(workDir, nil, 0o600))

		err := EnsureWork(ctx, reposDir, workDir)

		assert.ErrorContains(t, err, "stat work clone failed")
	})

	t.Run("fresh clones the canonical repo", func(t *testing.T) {
		reposDir, bare, workDir := newEnsureWorkFixture(t)

		require.NoError(t, EnsureWork(ctx, reposDir, workDir))

		assert.FileExists(t, filepath.Join(workDir, "README.md"))
		assert.Equal(t, strings.TrimSpace(gittest.RunGit(t, bare, nil, "rev-parse", "main")), headOf(t, workDir))
		assert.Equal(t, "memory-synthesizer", strings.TrimSpace(gittest.RunGit(t, workDir, nil, "config", "user.name")))
	})

	t.Run("behind is fast-forwarded to origin main", func(t *testing.T) {
		reposDir, bare, workDir := newEnsureWorkFixture(t)
		require.NoError(t, EnsureWork(ctx, reposDir, workDir))

		newHead := gittest.CommitFiles(t, bare, map[string]string{"new.md": "new"}, "new", time.Now())

		require.NoError(t, EnsureWork(ctx, reposDir, workDir))

		assert.Equal(t, newHead, headOf(t, workDir))
		assert.FileExists(t, filepath.Join(workDir, "new.md"))
	})

	t.Run("equal and dirty is cleaned", func(t *testing.T) {
		reposDir, _, workDir := newEnsureWorkFixture(t)
		require.NoError(t, EnsureWork(ctx, reposDir, workDir))
		require.NoError(t, os.WriteFile(filepath.Join(workDir, "README.md"), []byte("dirty"), 0o600))

		require.NoError(t, EnsureWork(ctx, reposDir, workDir))

		content, err := os.ReadFile(filepath.Join(workDir, "README.md"))
		require.NoError(t, err)
		assert.Equal(t, "seed", string(content))
	})

	t.Run("ahead keeps unpushed commit and discards junk", func(t *testing.T) {
		reposDir, _, workDir := newEnsureWorkFixture(t)
		require.NoError(t, EnsureWork(ctx, reposDir, workDir))
		localCommit(t, workDir, "unpushed.md")
		head := headOf(t, workDir)
		require.NoError(t, os.WriteFile(filepath.Join(workDir, "junk.md"), []byte("junk"), 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(workDir, "README.md"), []byte("dirty"), 0o600))

		require.NoError(t, EnsureWork(ctx, reposDir, workDir))

		assert.Equal(t, head, headOf(t, workDir))
		assert.FileExists(t, filepath.Join(workDir, "unpushed.md"))
		assert.NoFileExists(t, filepath.Join(workDir, "junk.md"))
		content, err := os.ReadFile(filepath.Join(workDir, "README.md"))
		require.NoError(t, err)
		assert.Equal(t, "seed", string(content))
	})

	t.Run("diverged returns conflict and leaves HEAD untouched", func(t *testing.T) {
		reposDir, bare, workDir := newEnsureWorkFixture(t)
		require.NoError(t, EnsureWork(ctx, reposDir, workDir))
		localCommit(t, workDir, "local.md")
		head := headOf(t, workDir)
		gittest.CommitFiles(t, bare, map[string]string{"remote.md": "remote"}, "remote", time.Now())

		err := EnsureWork(ctx, reposDir, workDir)

		require.ErrorIs(t, err, domain.ErrConflict)
		assert.Equal(t, head, headOf(t, workDir))
	})

	t.Run("empty store succeeds again on an existing clone", func(t *testing.T) {
		reposDir, _, workDir := newEmptyStoreFixture(t)
		require.NoError(t, EnsureWork(ctx, reposDir, workDir))

		require.NoError(t, EnsureWork(ctx, reposDir, workDir))

		assert.Equal(t, "refs/heads/main", strings.TrimSpace(gittest.RunGit(t, workDir, nil, "symbolic-ref", "HEAD")))
	})

	t.Run("empty store removes leftovers of a failed run", func(t *testing.T) {
		reposDir, _, workDir := newEmptyStoreFixture(t)
		require.NoError(t, EnsureWork(ctx, reposDir, workDir))
		require.NoError(t, os.WriteFile(filepath.Join(workDir, "staged.md"), []byte("staged"), 0o600))
		gittest.RunGit(t, workDir, nil, "add", "-A")
		require.NoError(t, os.WriteFile(filepath.Join(workDir, "junk.md"), []byte("junk"), 0o600))

		require.NoError(t, EnsureWork(ctx, reposDir, workDir))

		assert.NoFileExists(t, filepath.Join(workDir, "staged.md"))
		assert.NoFileExists(t, filepath.Join(workDir, "junk.md"))
		assert.Empty(t, gittest.RunGit(t, workDir, nil, "ls-files"))
	})

	t.Run("first commit made elsewhere is checked out on main", func(t *testing.T) {
		reposDir, bare, workDir := newEmptyStoreFixture(t)
		require.NoError(t, EnsureWork(ctx, reposDir, workDir))
		require.NoError(t, os.WriteFile(filepath.Join(workDir, "junk.md"), []byte("junk"), 0o600))
		head := gittest.CommitFiles(t, bare, map[string]string{"first.md": "first"}, "first", time.Now())

		require.NoError(t, EnsureWork(ctx, reposDir, workDir))

		assert.Equal(t, head, headOf(t, workDir))
		assert.Equal(t, "refs/heads/main", strings.TrimSpace(gittest.RunGit(t, workDir, nil, "symbolic-ref", "HEAD")))
		assert.FileExists(t, filepath.Join(workDir, "first.md"))
		assert.NoFileExists(t, filepath.Join(workDir, "junk.md"))
	})

	t.Run("first commit not yet pushed is kept", func(t *testing.T) {
		reposDir, _, workDir := newEmptyStoreFixture(t)
		require.NoError(t, EnsureWork(ctx, reposDir, workDir))
		localCommit(t, workDir, "unpushed.md")
		head := headOf(t, workDir)
		require.NoError(t, os.WriteFile(filepath.Join(workDir, "junk.md"), []byte("junk"), 0o600))

		require.NoError(t, EnsureWork(ctx, reposDir, workDir))

		assert.Equal(t, head, headOf(t, workDir))
		assert.FileExists(t, filepath.Join(workDir, "unpushed.md"))
		assert.NoFileExists(t, filepath.Join(workDir, "junk.md"))
	})

	t.Run("another default branch of the clone does not matter", func(t *testing.T) {
		t.Setenv("GIT_CONFIG_COUNT", "2")
		t.Setenv("GIT_CONFIG_KEY_0", "protocol.version")
		t.Setenv("GIT_CONFIG_VALUE_0", "0")
		t.Setenv("GIT_CONFIG_KEY_1", "init.defaultBranch")
		t.Setenv("GIT_CONFIG_VALUE_1", "trunk")
		reposDir, _, workDir := newEmptyStoreFixture(t)

		require.NoError(t, EnsureWork(ctx, reposDir, workDir))

		assert.Equal(t, "refs/heads/main", strings.TrimSpace(gittest.RunGit(t, workDir, nil, "symbolic-ref", "HEAD")))
	})

	t.Run("a damaged clone is an error and keeps its files", func(t *testing.T) {
		reposDir, _, workDir := newEmptyStoreFixture(t)
		require.NoError(t, EnsureWork(ctx, reposDir, workDir))
		localCommit(t, workDir, "unpushed.md")
		require.NoError(t, os.WriteFile(filepath.Join(workDir, ".git", "refs", "heads", "main"), nil, 0o600))

		err := EnsureWork(ctx, reposDir, workDir)

		require.Error(t, err)
		assert.FileExists(t, filepath.Join(workDir, "unpushed.md"))
	})
}

func TestDiscard(t *testing.T) {
	ctx := context.Background()

	t.Run("restores tracked files and removes untracked files", func(t *testing.T) {
		reposDir, _, workDir := newEnsureWorkFixture(t)
		require.NoError(t, EnsureWork(ctx, reposDir, workDir))
		require.NoError(t, os.WriteFile(filepath.Join(workDir, "README.md"), []byte("changed"), 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(workDir, "extra.md"), []byte("extra"), 0o600))

		require.NoError(t, Discard(ctx, workDir))

		got, err := os.ReadFile(filepath.Join(workDir, "README.md"))
		require.NoError(t, err)
		assert.Equal(t, "seed", string(got))
		assert.NoFileExists(t, filepath.Join(workDir, "extra.md"))
	})

	t.Run("a cancelled context leaves no file behind", func(t *testing.T) {
		reposDir, _, workDir := newEnsureWorkFixture(t)
		require.NoError(t, EnsureWork(ctx, reposDir, workDir))
		require.NoError(t, os.WriteFile(filepath.Join(workDir, "extra.md"), []byte("extra"), 0o600))
		cancelled, cancel := context.WithCancel(ctx)
		cancel()

		require.NoError(t, Discard(cancelled, workDir))

		assert.NoFileExists(t, filepath.Join(workDir, "extra.md"))
	})

	t.Run("fails outside a git repository", func(t *testing.T) {
		require.Error(t, Discard(ctx, t.TempDir()))
	})

	t.Run("empties a clone without commits", func(t *testing.T) {
		reposDir, _, workDir := newEmptyStoreFixture(t)
		require.NoError(t, EnsureWork(ctx, reposDir, workDir))
		require.NoError(t, os.WriteFile(filepath.Join(workDir, "staged.md"), []byte("staged"), 0o600))
		gittest.RunGit(t, workDir, nil, "add", "-A")
		require.NoError(t, os.WriteFile(filepath.Join(workDir, "extra.md"), []byte("extra"), 0o600))

		require.NoError(t, Discard(ctx, workDir))

		assert.NoFileExists(t, filepath.Join(workDir, "staged.md"))
		assert.NoFileExists(t, filepath.Join(workDir, "extra.md"))
	})
}

func TestFetchRefs(t *testing.T) {
	ctx := context.Background()
	const existingRef = "refs/alpha/existing"
	const missingRef = "refs/alpha/missing"

	t.Run("fetches a ref that main does not reach", func(t *testing.T) {
		reposDir, bare, workDir := newEnsureWorkFixture(t)
		require.NoError(t, EnsureWork(ctx, reposDir, workDir))
		tree := strings.TrimSpace(gittest.RunGit(t, bare, nil, "rev-parse", "main^{tree}"))
		orphan := strings.TrimSpace(gittest.RunGit(t, bare, nil, "-c", "user.name=alpha", "-c", "user.email=alpha@local", "commit-tree", tree, "-m", "orphan"))
		gittest.RunGit(t, bare, nil, "update-ref", existingRef, orphan)

		require.NoError(t, FetchRefs(ctx, workDir, []string{existingRef, missingRef}))

		assert.Equal(t, orphan, strings.TrimSpace(gittest.RunGit(t, workDir, nil, "rev-parse", existingRef)))
	})

	t.Run("refs absent on origin are skipped", func(t *testing.T) {
		reposDir, _, workDir := newEnsureWorkFixture(t)
		require.NoError(t, EnsureWork(ctx, reposDir, workDir))

		require.NoError(t, FetchRefs(ctx, workDir, []string{missingRef}))
	})
}

func TestHasClone(t *testing.T) {
	t.Run("missing work dir has no clone", func(t *testing.T) {
		got, err := HasClone(filepath.Join(t.TempDir(), "none"))

		require.NoError(t, err)
		assert.False(t, got)
	})

	t.Run("plain directory has no clone", func(t *testing.T) {
		got, err := HasClone(t.TempDir())

		require.NoError(t, err)
		assert.False(t, got)
	})

	t.Run("cloned work dir has a clone", func(t *testing.T) {
		reposDir, _, workDir := newEnsureWorkFixture(t)
		require.NoError(t, EnsureWork(t.Context(), reposDir, workDir))

		got, err := HasClone(workDir)

		require.NoError(t, err)
		assert.True(t, got)
	})

	t.Run("a file in place of the work dir is an error", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "work")
		require.NoError(t, os.WriteFile(file, nil, 0o600))

		_, err := HasClone(file)

		assert.Error(t, err)
	})
}
