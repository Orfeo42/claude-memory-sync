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
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/topics"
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

var (
	undoNote = layout.Note("demo", "note.md")
	linkA    = layout.Note("demo", "a.md")
	linkB    = layout.Note("demo", "b.md")
	linkC    = layout.Note("demo", "c.md")
	undoPage = layout.Topic("demo")
)

func barePage(links ...string) string {
	view := topics.View{}
	for _, target := range links {
		view.Notes = append(view.Notes, topics.Ref{Target: target})
	}
	return string(topics.Topic{Slug: "demo", Description: "Demo"}.Render(view))
}

func factsPage(fact string, links ...string) string {
	return strings.Replace(barePage(links...), "## Notes", "## Facts\n\n- "+fact+" (sources: [["+linkA+"]])\n\n## Notes", 1)
}

func (f fixture) commitFiles(t *testing.T, files map[string]string, message string) string {
	t.Helper()
	for name, content := range files {
		full := filepath.Join(f.opts.WorkDir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o750))
		require.NoError(t, os.WriteFile(full, []byte(content), 0o600))
	}
	gittest.RunGit(t, f.opts.WorkDir, nil, "add", "-A")
	gittest.RunGit(t, f.opts.WorkDir, nil, "commit", "-m", message)
	gittest.RunGit(t, f.opts.WorkDir, nil, "push", "origin", "main")
	return f.originHead(t)
}

func (f fixture) originFile(t *testing.T, name string) string {
	t.Helper()
	return gittest.RunGit(t, f.origin, nil, "show", "main:"+name)
}

func pipelineFor(commits map[string]string) *MockPipeline {
	return &MockPipeline{
		GetChangeFunc: func(_ context.Context, id string) (changes.Change, error) {
			return changes.Change{ID: id, CommitSHA: commits[id]}, nil
		},
		MarkChangeUndoneFunc: func(_ context.Context, id, undoSHA string) (changes.Change, error) {
			return changes.Change{ID: id, UndoSHA: &undoSHA}, nil
		},
	}
}

func TestUndo(t *testing.T) {
	t.Run("undoes a note and its link after the facts sections were removed", func(t *testing.T) {
		f := newFixture(t)
		f.commitFiles(t, map[string]string{undoNote: "old\n", undoPage: factsPage("Old fact.", linkA)}, "before")
		change := f.commitFiles(t, map[string]string{undoNote: "new\n", undoPage: factsPage("New fact.", linkB)}, "dream change")
		f.commitFiles(t, map[string]string{undoPage: barePage(linkB)}, "remove facts")
		p := pipelineFor(map[string]string{"c1": change})

		_, err := Undo(context.Background(), p, f.opts, "c1")

		require.NoError(t, err)
		assert.Equal(t, "old\n", f.originFile(t, undoNote))
		assert.Equal(t, barePage(linkA), f.originFile(t, undoPage))
		require.Len(t, p.MarkChangeUndoneCalls(), 1)
		assert.Equal(t, f.originHead(t), p.MarkChangeUndoneCalls()[0].UndoSHA)
	})

	t.Run("refuses a change that only edited facts after their removal", func(t *testing.T) {
		f := newFixture(t)
		f.commitFiles(t, map[string]string{undoPage: factsPage("Old fact.", linkA)}, "before")
		change := f.commitFiles(t, map[string]string{undoPage: factsPage("New fact.", linkA)}, "facts change")
		removed := f.commitFiles(t, map[string]string{undoPage: barePage(linkA)}, "remove facts")
		p := pipelineFor(map[string]string{"c1": change})

		_, err := Undo(context.Background(), p, f.opts, "c1")

		require.ErrorIs(t, err, domain.ErrConflict)
		assert.Equal(t, removed, f.originHead(t))
		assert.Empty(t, p.MarkChangeUndoneCalls())
		assert.Empty(t, strings.TrimSpace(gittest.RunGit(t, f.opts.WorkDir, nil, "status", "--porcelain")))
	})

	t.Run("undoes two changes newest first back to the page without facts", func(t *testing.T) {
		f := newFixture(t)
		f.commitFiles(t, map[string]string{undoPage: factsPage("First fact.", linkA)}, "before")
		older := f.commitFiles(t, map[string]string{undoPage: factsPage("Second fact.", linkA, linkB)}, "older change")
		newer := f.commitFiles(t, map[string]string{undoPage: factsPage("Third fact.", linkA, linkB, linkC)}, "newer change")
		f.commitFiles(t, map[string]string{undoPage: barePage(linkA, linkB, linkC)}, "remove facts")
		p := pipelineFor(map[string]string{"older": older, "newer": newer})

		_, err := Undo(context.Background(), p, f.opts, "newer")
		require.NoError(t, err)
		_, err = Undo(context.Background(), p, f.opts, "older")
		require.NoError(t, err)

		assert.Equal(t, barePage(linkA), f.originFile(t, undoPage))
	})

	t.Run("undoes a change that added a note by deleting it", func(t *testing.T) {
		f := newFixture(t)
		change := f.commitFiles(t, map[string]string{undoNote: "lesson\n"}, "learned change")
		p := pipelineFor(map[string]string{"c1": change})

		_, err := Undo(context.Background(), p, f.opts, "c1")

		require.NoError(t, err)
		assert.Empty(t, strings.TrimSpace(gittest.RunGit(t, f.origin, nil, "ls-tree", "-r", "--name-only", "main", "--", undoNote)))
		require.Len(t, p.MarkChangeUndoneCalls(), 1)
		assert.Equal(t, f.originHead(t), p.MarkChangeUndoneCalls()[0].UndoSHA)
	})

	t.Run("refuses to delete an added note that was edited later", func(t *testing.T) {
		f := newFixture(t)
		change := f.commitFiles(t, map[string]string{undoNote: "lesson\n"}, "learned change")
		edited := f.commitFiles(t, map[string]string{undoNote: "edited\n"}, "later edit")
		p := pipelineFor(map[string]string{"c1": change})

		_, err := Undo(context.Background(), p, f.opts, "c1")

		require.ErrorIs(t, err, domain.ErrConflict)
		assert.Equal(t, edited, f.originHead(t))
		assert.Empty(t, p.MarkChangeUndoneCalls())
	})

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
