package gitutil

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitutil/gittest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWithFileLock(t *testing.T) {
	t.Run("serializes concurrent critical sections", func(t *testing.T) {
		lockPath := filepath.Join(t.TempDir(), "test.lock")

		const goroutines = 20
		counter := 0
		var wg sync.WaitGroup
		errs := make([]error, goroutines)

		for i := range goroutines {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				errs[idx] = WithFileLock(lockPath, func() error {
					current := counter
					time.Sleep(time.Millisecond)
					counter = current + 1
					return nil
				})
			}(i)
		}

		wg.Wait()

		for _, err := range errs {
			require.NoError(t, err)
		}
		assert.Equal(t, goroutines, counter)
	})

	t.Run("propagates the callback error", func(t *testing.T) {
		lockPath := filepath.Join(t.TempDir(), "test.lock")
		sentinelErr := errors.New("boom")

		err := WithFileLock(lockPath, func() error {
			return sentinelErr
		})

		require.Error(t, err)
		assert.ErrorIs(t, err, sentinelErr)
	})

	t.Run("creates missing parent dir", func(t *testing.T) {
		lockPath := filepath.Join(t.TempDir(), "state", "nested", "test.lock")

		called := false
		err := WithFileLock(lockPath, func() error {
			called = true
			return nil
		})

		require.NoError(t, err)
		assert.True(t, called)
		assert.FileExists(t, lockPath)
	})
}

func TestMergeFile(t *testing.T) {
	write := func(t *testing.T, dir, name, content string) {
		t.Helper()
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600))
	}

	t.Run("merges changes of both sides", func(t *testing.T) {
		dir := t.TempDir()
		write(t, dir, "base", "one\ntwo\nthree\nfour\nfive\n")
		write(t, dir, "ours", "ONE\ntwo\nthree\nfour\nfive\n")
		write(t, dir, "theirs", "one\ntwo\nthree\nfour\nFIVE\n")

		merged, err := MergeFile(context.Background(), dir, "ours", "base", "theirs")

		require.NoError(t, err)
		assert.Equal(t, "ONE\ntwo\nthree\nfour\nFIVE\n", string(merged))
	})

	t.Run("overlapping changes are a conflict", func(t *testing.T) {
		dir := t.TempDir()
		write(t, dir, "base", "one\n")
		write(t, dir, "ours", "ours\n")
		write(t, dir, "theirs", "theirs\n")

		_, err := MergeFile(context.Background(), dir, "ours", "base", "theirs")

		require.ErrorIs(t, err, domain.ErrConflict)
	})

	t.Run("missing file is an error but not a conflict", func(t *testing.T) {
		dir := t.TempDir()
		write(t, dir, "ours", "ours\n")
		write(t, dir, "theirs", "theirs\n")

		_, err := MergeFile(context.Background(), dir, "ours", "base", "theirs")

		require.Error(t, err)
		require.NotErrorIs(t, err, domain.ErrConflict)
	})
}

func TestIsAncestor(t *testing.T) {
	ctx := context.Background()

	repo := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", repo}, args...)...).CombinedOutput()
		require.NoErrorf(t, err, "git %v: %s", args, out)
	}
	git("init", "--initial-branch=main")
	git("config", "user.name", "t")
	git("config", "user.email", "t@t")
	git("commit", "--allow-empty", "-m", "first")
	git("commit", "--allow-empty", "-m", "second")

	t.Run("parent is ancestor of child", func(t *testing.T) {
		ok, err := IsAncestor(ctx, repo, "HEAD~1", "HEAD")
		require.NoError(t, err)
		assert.True(t, ok)
	})

	t.Run("child is not ancestor of parent", func(t *testing.T) {
		ok, err := IsAncestor(ctx, repo, "HEAD", "HEAD~1")
		require.NoError(t, err)
		assert.False(t, ok)
	})

	t.Run("bad ref returns error", func(t *testing.T) {
		_, err := IsAncestor(ctx, repo, "nope", "HEAD")
		require.Error(t, err)
	})
}

func TestRunInput(t *testing.T) {
	t.Run("cat-file batch returns exact content", func(t *testing.T) {
		ctx := context.Background()
		dir := t.TempDir()
		require.NoError(t, Run(ctx, dir, "init", "-q"))
		require.NoError(t, Run(ctx, dir, "config", "user.name", "test"))
		require.NoError(t, Run(ctx, dir, "config", "user.email", "test@example.com"))
		content := "line one\n\n\n"
		require.NoError(t, os.WriteFile(filepath.Join(dir, "a.md"), []byte(content), 0o600))
		require.NoError(t, Run(ctx, dir, "add", "a.md"))
		require.NoError(t, Run(ctx, dir, "commit", "-q", "-m", "init"))

		out, err := RunInput(ctx, dir, []byte("HEAD:a.md\n"), "cat-file", "--batch")
		require.NoError(t, err)

		header, rest, found := bytes.Cut(out, []byte("\n"))
		require.True(t, found)
		assert.Contains(t, string(header), " blob 11")
		assert.Equal(t, content+"\n", string(rest))
	})

	t.Run("invalid args return error", func(t *testing.T) {
		_, err := RunInput(context.Background(), t.TempDir(), nil, "no-such-subcommand")
		require.Error(t, err)
	})
}

func TestClientRepoDirs(t *testing.T) {
	t.Run("missing clients directory yields nothing", func(t *testing.T) {
		names, err := ClientRepoDirs(t.TempDir())
		require.NoError(t, err)
		assert.Empty(t, names)
	})

	t.Run("lists sorted git directories only", func(t *testing.T) {
		reposDir := t.TempDir()
		require.NoError(t, os.MkdirAll(filepath.Join(reposDir, "clients", "b.git"), 0o750))
		require.NoError(t, os.MkdirAll(filepath.Join(reposDir, "clients", "a.git"), 0o750))
		require.NoError(t, os.MkdirAll(filepath.Join(reposDir, "clients", "other"), 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(reposDir, "clients", "c.git"), nil, 0o600))

		names, err := ClientRepoDirs(reposDir)
		require.NoError(t, err)
		assert.Equal(t, []string{"a.git", "b.git"}, names)
	})
}

func TestDiffDirs(t *testing.T) {
	t.Run("returns the unified diff of two directories", func(t *testing.T) {
		root := t.TempDir()
		require.NoError(t, os.MkdirAll(filepath.Join(root, "old"), 0o750))
		require.NoError(t, os.MkdirAll(filepath.Join(root, "new"), 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(root, "old", "a.md"), []byte("x\ny\n"), 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(root, "new", "a.md"), []byte("x\nz\n"), 0o600))

		got, err := DiffDirs(context.Background(), root, "old", "new")

		require.NoError(t, err)
		assert.Contains(t, got, "-y")
		assert.Contains(t, got, "+z")
	})

	t.Run("identical directories give an empty diff", func(t *testing.T) {
		root := t.TempDir()
		require.NoError(t, os.MkdirAll(filepath.Join(root, "old"), 0o750))
		require.NoError(t, os.MkdirAll(filepath.Join(root, "new"), 0o750))

		got, err := DiffDirs(context.Background(), root, "old", "new")

		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("a missing directory is an error", func(t *testing.T) {
		_, err := DiffDirs(context.Background(), t.TempDir(), "old", "new")
		require.Error(t, err)
	})
}

func TestHasCommit(t *testing.T) {
	ctx := context.Background()

	newRepo := func(t *testing.T) string {
		t.Helper()
		dir := t.TempDir()
		gittest.RunGit(t, dir, nil, "init", "--initial-branch=main")
		return dir
	}
	commit := func(t *testing.T, dir string) string {
		t.Helper()
		gittest.RunGit(t, dir, nil, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "--allow-empty", "-m", "first")
		return strings.TrimSpace(gittest.RunGit(t, dir, nil, "rev-parse", "HEAD"))
	}

	t.Run("a commit is found", func(t *testing.T) {
		dir := newRepo(t)
		commit(t, dir)

		got, err := HasCommit(ctx, dir, "HEAD")

		require.NoError(t, err)
		assert.True(t, got)
	})

	t.Run("a repo without commits has none", func(t *testing.T) {
		got, err := HasCommit(ctx, newRepo(t), "HEAD")

		require.NoError(t, err)
		assert.False(t, got)
	})

	t.Run("a missing remote branch has none", func(t *testing.T) {
		dir := newRepo(t)
		commit(t, dir)

		got, err := HasCommit(ctx, dir, "origin/main")

		require.NoError(t, err)
		assert.False(t, got)
	})

	t.Run("outside a repo is an error", func(t *testing.T) {
		_, err := HasCommit(ctx, t.TempDir(), "HEAD")

		require.Error(t, err)
	})

	t.Run("a missing commit object is an error", func(t *testing.T) {
		dir := newRepo(t)
		sha := commit(t, dir)
		require.NoError(t, os.Remove(filepath.Join(dir, ".git", "objects", sha[:2], sha[2:])))

		_, err := HasCommit(ctx, dir, "HEAD")

		require.Error(t, err)
	})

	t.Run("an empty ref file is an error", func(t *testing.T) {
		dir := newRepo(t)
		commit(t, dir)
		require.NoError(t, os.WriteFile(filepath.Join(dir, ".git", "refs", "heads", "main"), nil, 0o600))

		_, err := HasCommit(ctx, dir, "HEAD")

		require.ErrorIs(t, err, domain.ErrInternal)
	})
}
