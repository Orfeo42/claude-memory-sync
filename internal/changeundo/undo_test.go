package changeundo

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/changes"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitutil/gittest"
)

type fixture struct {
	opts   Options
	origin string
}

func newFixture(t *testing.T) fixture {
	t.Helper()

	reposDir := filepath.Join(t.TempDir(), "repos")
	origin := filepath.Join(reposDir, "canonical.git")
	gittest.InitBareRepo(t, origin)

	workDir := filepath.Join(t.TempDir(), "work")
	gittest.RunGit(t, "", nil, "clone", origin, workDir)
	gittest.RunGit(t, workDir, nil, "config", "user.name", "memory-synthesizer")
	gittest.RunGit(t, workDir, nil, "config", "user.email", "memory-synthesizer@local")
	require.NoError(t, os.WriteFile(filepath.Join(workDir, "a.md"), []byte("seed"), 0o600))
	gittest.RunGit(t, workDir, nil, "add", "-A")
	gittest.RunGit(t, workDir, nil, "commit", "-m", "seed")
	gittest.RunGit(t, workDir, nil, "push", "origin", "main")

	return fixture{
		opts:   Options{WorkDir: workDir, ReposDir: reposDir, Lock: filepath.Join(t.TempDir(), "canonical.lock")},
		origin: origin,
	}
}

func (f fixture) commitPush(t *testing.T, content, message string) string {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(f.opts.WorkDir, "a.md"), []byte(content), 0o600))
	gittest.RunGit(t, f.opts.WorkDir, nil, "add", "-A")
	gittest.RunGit(t, f.opts.WorkDir, nil, "commit", "-m", message)
	gittest.RunGit(t, f.opts.WorkDir, nil, "push", "origin", "main")
	return f.originHead(t)
}

func (f fixture) originHead(t *testing.T) string {
	t.Helper()
	return strings.TrimSpace(gittest.RunGit(t, f.origin, nil, "rev-parse", "main"))
}

func TestUndo(t *testing.T) {
	t.Run("reverts, pushes and marks the change undone", func(t *testing.T) {
		f := newFixture(t)
		commit := f.commitPush(t, "changed", "dream change")
		var marked string
		p := &MockPipeline{
			GetChangeFunc: func(_ context.Context, id string) (changes.Change, error) {
				return changes.Change{ID: id, CommitSHA: commit}, nil
			},
			MarkChangeUndoneFunc: func(_ context.Context, id, undoSHA string) (changes.Change, error) {
				marked = undoSHA
				return changes.Change{ID: id, UndoSHA: &undoSHA}, nil
			},
		}

		got, err := Undo(context.Background(), p, f.opts, "c1")
		require.NoError(t, err)

		head := f.originHead(t)
		assert.NotEqual(t, commit, head)
		assert.Equal(t, head, marked)
		require.NotNil(t, got.UndoSHA)
		assert.Equal(t, head, *got.UndoSHA)
		assert.Equal(t, "seed", strings.TrimSpace(gittest.RunGit(t, f.origin, nil, "show", "main:a.md")))
	})

	t.Run("already undone is a conflict without git activity", func(t *testing.T) {
		f := newFixture(t)
		before := f.originHead(t)
		now := time.Now()
		p := &MockPipeline{
			GetChangeFunc: func(_ context.Context, id string) (changes.Change, error) {
				return changes.Change{ID: id, UndoneAt: &now}, nil
			},
		}
		opts := Options{WorkDir: filepath.Join(t.TempDir(), "never-cloned"), ReposDir: f.opts.ReposDir, Lock: f.opts.Lock}

		_, err := Undo(context.Background(), p, opts, "c1")
		require.ErrorIs(t, err, domain.ErrConflict)

		assert.NoDirExists(t, opts.WorkDir)
		assert.Equal(t, before, f.originHead(t))
		assert.Empty(t, p.MarkChangeUndoneCalls())
	})

	t.Run("revert conflict leaves origin unchanged and does not mark", func(t *testing.T) {
		f := newFixture(t)
		commit := f.commitPush(t, "first", "dream change")
		later := f.commitPush(t, "second", "later edit")
		p := &MockPipeline{
			GetChangeFunc: func(_ context.Context, id string) (changes.Change, error) {
				return changes.Change{ID: id, CommitSHA: commit}, nil
			},
		}

		_, err := Undo(context.Background(), p, f.opts, "c1")
		require.ErrorIs(t, err, domain.ErrConflict)

		assert.Equal(t, later, f.originHead(t))
		assert.Empty(t, p.MarkChangeUndoneCalls())
		assert.Empty(t, strings.TrimSpace(gittest.RunGit(t, f.opts.WorkDir, nil, "status", "--porcelain")))
	})

	t.Run("mark failure after push returns the error and origin keeps the revert", func(t *testing.T) {
		f := newFixture(t)
		commit := f.commitPush(t, "changed", "dream change")
		p := &MockPipeline{
			GetChangeFunc: func(_ context.Context, id string) (changes.Change, error) {
				return changes.Change{ID: id, CommitSHA: commit}, nil
			},
			MarkChangeUndoneFunc: func(_ context.Context, _, _ string) (changes.Change, error) {
				return changes.Change{}, domain.Error(domain.ErrUpstream, "pipeline down")
			},
		}

		_, err := Undo(context.Background(), p, f.opts, "c1")
		require.ErrorIs(t, err, domain.ErrUpstream)

		head := f.originHead(t)
		assert.NotEqual(t, commit, head)
		var found string
		for _, attr := range domain.ErrorAttrs(err) {
			if attr.Key == "undo_sha" {
				found = attr.Value.String()
			}
		}
		assert.Equal(t, head, found)
	})

	t.Run("push failure drops the local revert commit", func(t *testing.T) {
		f := newFixture(t)
		commit := f.commitPush(t, "changed", "dream change")
		hook := filepath.Join(f.origin, "hooks", "pre-receive")
		require.NoError(t, os.WriteFile(hook, []byte("#!/bin/sh\nexit 1\n"), 0o700))
		p := &MockPipeline{
			GetChangeFunc: func(_ context.Context, id string) (changes.Change, error) {
				return changes.Change{ID: id, CommitSHA: commit}, nil
			},
		}

		_, err := Undo(context.Background(), p, f.opts, "c1")
		require.Error(t, err)

		assert.Equal(t, commit, f.originHead(t))
		assert.Equal(t, commit, strings.TrimSpace(gittest.RunGit(t, f.opts.WorkDir, nil, "rev-parse", "HEAD")))
		assert.Empty(t, p.MarkChangeUndoneCalls())
	})
}
