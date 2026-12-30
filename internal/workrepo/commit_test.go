package workrepo

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"claude-memory-sync/internal/gitutil"
	"claude-memory-sync/internal/guardrails"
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

func TestWriteAndCommit(t *testing.T) {
	options := func(t *testing.T, workDir string) WriteOptions {
		t.Helper()
		return WriteOptions{WorkDir: workDir, Lock: filepath.Join(t.TempDir(), "canonical.lock"), Message: "write notes", Pathspecs: []string{"notes"}}
	}
	writeNote := func(workDir string) error {
		if err := os.MkdirAll(filepath.Join(workDir, "notes"), 0o750); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(workDir, "notes", "a.md"), []byte("body"), 0o600)
	}

	t.Run("writes and commits", func(t *testing.T) {
		workDir := newTestWorkDir(t)

		err := WriteAndCommit(t.Context(), options(t, workDir), func() error { return writeNote(workDir) })

		require.NoError(t, err)
		assert.Equal(t, "body", gittest.RunGit(t, workDir, nil, "show", "HEAD:notes/a.md"))
	})

	t.Run("nothing to commit is not an error", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		head := gittest.RunGit(t, workDir, nil, "rev-parse", "HEAD")

		err := WriteAndCommit(t.Context(), options(t, workDir), func() error { return nil })

		require.NoError(t, err)
		assert.Equal(t, head, gittest.RunGit(t, workDir, nil, "rev-parse", "HEAD"))
	})

	t.Run("an empty directory among the pathspecs is left out", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		require.NoError(t, os.MkdirAll(filepath.Join(workDir, "empty"), 0o750))
		opts := options(t, workDir)
		opts.Pathspecs = []string{"notes", "empty"}

		err := WriteAndCommit(t.Context(), opts, func() error { return writeNote(workDir) })

		require.NoError(t, err)
		assert.Equal(t, "body", gittest.RunGit(t, workDir, nil, "show", "HEAD:notes/a.md"))
	})

	t.Run("a failed write leaves a clean tree", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		failure := errors.New("write failed")

		err := WriteAndCommit(t.Context(), options(t, workDir), func() error {
			return errors.Join(writeNote(workDir), failure)
		})

		require.ErrorIs(t, err, failure)
		assert.Empty(t, gittest.RunGit(t, workDir, nil, "status", "--porcelain"))
		assert.NoFileExists(t, filepath.Join(workDir, "notes", "a.md"))
	})

	t.Run("a failed commit leaves a clean tree", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		require.NoError(t, os.WriteFile(filepath.Join(workDir, ".git", "hooks", "pre-commit"), []byte("#!/bin/sh\nexit 1\n"), 0o700))

		err := WriteAndCommit(t.Context(), options(t, workDir), func() error { return writeNote(workDir) })

		require.Error(t, err)
		assert.Empty(t, gittest.RunGit(t, workDir, nil, "status", "--porcelain"))
		assert.NoFileExists(t, filepath.Join(workDir, "notes", "a.md"))
	})

	t.Run("a discard by another lock holder waits for the commit", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		opts := options(t, workDir)
		discarded := make(chan error, 1)

		err := WriteAndCommit(t.Context(), opts, func() error {
			if err := writeNote(workDir); err != nil {
				return err
			}
			go func() {
				discarded <- gitutil.WithFileLock(opts.Lock, func() error { return Discard(t.Context(), workDir) })
			}()
			time.Sleep(200 * time.Millisecond)
			return nil
		})

		require.NoError(t, err)
		require.NoError(t, <-discarded)
		assert.Equal(t, "body", gittest.RunGit(t, workDir, nil, "show", "HEAD:notes/a.md"))
	})
}

func TestIgnoredContent(t *testing.T) {
	write := func(t *testing.T, workDir, name, content string) {
		t.Helper()
		full := filepath.Join(workDir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o750))
		require.NoError(t, os.WriteFile(full, []byte(content), 0o600))
	}
	ignoring := func(t *testing.T) string {
		t.Helper()
		workDir := newTestWorkDir(t)
		write(t, workDir, "skill/.gitignore", "data.txt\n")
		write(t, workDir, "skill/data.txt", "data")
		return workDir
	}
	options := func(t *testing.T, workDir, pathspec string) WriteOptions {
		t.Helper()
		return WriteOptions{WorkDir: workDir, Lock: filepath.Join(t.TempDir(), "canonical.lock"), Message: "add skill", Pathspecs: []string{pathspec}}
	}

	t.Run("WriteAndCommit commits a matched file", func(t *testing.T) {
		workDir := ignoring(t)

		err := WriteAndCommit(t.Context(), options(t, workDir, "skill"), func() error { return nil })

		require.NoError(t, err)
		assert.Equal(t, "data.txt\n", gittest.RunGit(t, workDir, nil, "show", "HEAD:skill/.gitignore"))
		assert.Equal(t, "data", gittest.RunGit(t, workDir, nil, "show", "HEAD:skill/data.txt"))
	})

	t.Run("CommitPaths commits a matched file", func(t *testing.T) {
		workDir := ignoring(t)

		_, err := CommitPaths(t.Context(), workDir, "add skill", []string{"skill/.gitignore", "skill/data.txt"})

		require.NoError(t, err)
		assert.Equal(t, "data.txt\n", gittest.RunGit(t, workDir, nil, "show", "HEAD:skill/.gitignore"))
		assert.Equal(t, "data", gittest.RunGit(t, workDir, nil, "show", "HEAD:skill/data.txt"))
	})

	t.Run("a directory holding only a matched file is committed", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		write(t, workDir, ".gitignore", "data.txt\n")
		gittest.RunGit(t, workDir, nil, "add", "-A")
		gittest.RunGit(t, workDir, nil, "commit", "-m", "ignore data")

		err := WriteAndCommit(t.Context(), options(t, workDir, "skill"), func() error {
			write(t, workDir, "skill/data.txt", "data")
			return nil
		})

		require.NoError(t, err)
		assert.Equal(t, "data", gittest.RunGit(t, workDir, nil, "show", "HEAD:skill/data.txt"))
	})

	t.Run("Discard removes a matched untracked file", func(t *testing.T) {
		workDir := ignoring(t)

		err := Discard(t.Context(), workDir)

		require.NoError(t, err)
		assert.NoFileExists(t, filepath.Join(workDir, "skill", "data.txt"))
	})
}

func TestCommitContentCheck(t *testing.T) {
	const hidden = "note\u200Btext"

	write := func(t *testing.T, workDir, name, content string) {
		t.Helper()
		require.NoError(t, os.WriteFile(filepath.Join(workDir, name), []byte(content), 0o600))
	}
	commit := func(t *testing.T, workDir string) (bool, error) {
		t.Helper()
		lock := filepath.Join(t.TempDir(), "canonical.lock")
		return Commit(t.Context(), CommitOptions{WorkDir: workDir, Lock: lock, Message: "change", Pathspec: "."})
	}

	t.Run("a new file with a hidden character is refused", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		head := gittest.RunGit(t, workDir, nil, "rev-parse", "HEAD")
		write(t, workDir, "new.md", hidden)

		committed, err := commit(t, workDir)

		require.ErrorIs(t, err, guardrails.ErrHiddenCharacter)
		assert.False(t, committed)
		assert.Equal(t, head, gittest.RunGit(t, workDir, nil, "rev-parse", "HEAD"))
		assert.FileExists(t, filepath.Join(workDir, "new.md"))
		assert.Equal(t, "?? new.md", strings.TrimSpace(gittest.RunGit(t, workDir, nil, "status", "--porcelain")))
	})

	t.Run("a changed tracked file with a hidden character is refused", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		head := gittest.RunGit(t, workDir, nil, "rev-parse", "HEAD")
		write(t, workDir, "README.md", hidden)

		committed, err := commit(t, workDir)

		require.ErrorIs(t, err, guardrails.ErrHiddenCharacter)
		assert.False(t, committed)
		assert.Equal(t, head, gittest.RunGit(t, workDir, nil, "rev-parse", "HEAD"))
		assert.Empty(t, gittest.RunGit(t, workDir, nil, "diff", "--cached", "--name-only"))
	})

	t.Run("an already staged new file with a hidden character is refused", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		head := gittest.RunGit(t, workDir, nil, "rev-parse", "HEAD")
		write(t, workDir, "new.md", hidden)
		gittest.RunGit(t, workDir, nil, "add", "-A")

		committed, err := commit(t, workDir)

		require.ErrorIs(t, err, guardrails.ErrHiddenCharacter)
		assert.False(t, committed)
		assert.Equal(t, head, gittest.RunGit(t, workDir, nil, "rev-parse", "HEAD"))
		assert.Equal(t, "?? new.md", strings.TrimSpace(gittest.RunGit(t, workDir, nil, "status", "--porcelain")))
	})

	t.Run("a secret is refused", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		head := gittest.RunGit(t, workDir, nil, "rev-parse", "HEAD")
		write(t, workDir, "new.md", "ghp_"+strings.Repeat("a", 24))

		committed, err := commit(t, workDir)

		require.ErrorIs(t, err, guardrails.ErrSecretDetected)
		assert.False(t, committed)
		assert.Equal(t, head, gittest.RunGit(t, workDir, nil, "rev-parse", "HEAD"))
	})

	t.Run("an unchanged file with a hidden character does not block another file", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		commitFile(t, workDir, "old.md", hidden)
		write(t, workDir, "new.md", "new")

		committed, err := commit(t, workDir)

		require.NoError(t, err)
		assert.True(t, committed)
		assert.Equal(t, "new", gittest.RunGit(t, workDir, nil, "show", "HEAD:new.md"))
	})

	t.Run("the deletion of a file with a hidden character is committed", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		commitFile(t, workDir, "old.md", hidden)
		require.NoError(t, os.Remove(filepath.Join(workDir, "old.md")))

		committed, err := commit(t, workDir)

		require.NoError(t, err)
		assert.True(t, committed)
		assert.Empty(t, gittest.RunGit(t, workDir, nil, "ls-files", "old.md"))
	})

	t.Run("a staged file is checked when the work dir is a subdirectory", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		sub := filepath.Join(workDir, "sub")
		require.NoError(t, os.MkdirAll(sub, 0o750))
		write(t, sub, "new.md", hidden)
		gittest.RunGit(t, workDir, nil, "add", "-A")

		committed, err := commit(t, sub)

		require.ErrorIs(t, err, guardrails.ErrHiddenCharacter)
		assert.False(t, committed)
	})

	t.Run("a directory replaced by a clean file is committed", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		commitFile(t, workDir, "dir/a.md", "a")
		require.NoError(t, os.RemoveAll(filepath.Join(workDir, "dir")))
		write(t, workDir, "dir", "now a file")

		committed, err := commit(t, workDir)

		require.NoError(t, err)
		assert.True(t, committed)
		assert.Equal(t, "now a file", gittest.RunGit(t, workDir, nil, "show", "HEAD:dir"))
	})

	t.Run("a symlink to a directory is committed", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		commitFile(t, workDir, "dir/a.md", "a")
		require.NoError(t, os.Symlink("dir", filepath.Join(workDir, "link")))

		committed, err := commit(t, workDir)

		require.NoError(t, err)
		assert.True(t, committed)
		assert.Equal(t, "dir", gittest.RunGit(t, workDir, nil, "show", "HEAD:link"))
	})

	t.Run("a dangling symlink with a hidden character in its target is refused", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		require.NoError(t, os.Symlink(hidden, filepath.Join(workDir, "link")))

		committed, err := commit(t, workDir)

		require.ErrorIs(t, err, guardrails.ErrHiddenCharacter)
		assert.False(t, committed)
		assert.Empty(t, gittest.RunGit(t, workDir, nil, "diff", "--cached", "--name-only"))
	})

	t.Run("a mode change of a file with a hidden character is committed", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		commitFile(t, workDir, "old.sh", hidden)
		require.NoError(t, os.Chmod(filepath.Join(workDir, "old.sh"), 0o700))

		committed, err := commit(t, workDir)

		require.NoError(t, err)
		assert.True(t, committed)
		assert.Contains(t, gittest.RunGit(t, workDir, nil, "ls-files", "--stage", "old.sh"), "100755")
	})

	t.Run("a pure rename of a file with a hidden character is committed", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		commitFile(t, workDir, "old.md", hidden)
		require.NoError(t, os.Rename(filepath.Join(workDir, "old.md"), filepath.Join(workDir, "moved.md")))

		committed, err := commit(t, workDir)

		require.NoError(t, err)
		assert.True(t, committed)
		assert.Equal(t, "moved.md", strings.TrimSpace(gittest.RunGit(t, workDir, nil, "ls-files", "moved.md", "old.md")))
	})

	t.Run("a parent pathspec from a subdirectory checks the parent file", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		sub := filepath.Join(workDir, "sub")
		require.NoError(t, os.MkdirAll(sub, 0o750))
		write(t, workDir, "new.md", hidden)
		gittest.RunGit(t, workDir, nil, "add", "-A")
		lock := filepath.Join(t.TempDir(), "canonical.lock")

		committed, err := Commit(t.Context(), CommitOptions{WorkDir: sub, Lock: lock, Message: "change", Pathspec: ".."})

		require.ErrorIs(t, err, guardrails.ErrHiddenCharacter)
		assert.False(t, committed)
	})

	t.Run("a refusal in a repository without commits leaves nothing staged", func(t *testing.T) {
		reposDir, _, workDir := newEmptyStoreFixture(t)
		require.NoError(t, EnsureWork(t.Context(), reposDir, workDir))
		write(t, workDir, "new.md", hidden)

		committed, err := commit(t, workDir)

		require.ErrorIs(t, err, guardrails.ErrHiddenCharacter)
		assert.False(t, committed)
		assert.Empty(t, gittest.RunGit(t, workDir, nil, "ls-files", "--cached"))
	})
}
