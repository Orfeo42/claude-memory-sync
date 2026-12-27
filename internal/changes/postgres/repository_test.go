package postgres

import (
	"sync"
	"testing"
	"time"

	"claude-memory-sync/internal/layout"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/changes"
	"claude-memory-sync/internal/domain"
)

const (
	runA      = "11111111-1111-1111-1111-111111111111"
	runB      = "22222222-2222-2222-2222-222222222222"
	missingID = "00000000-0000-0000-0000-000000000000"
	undoSHA   = "fedcba9876543210fedcba9876543210fedcba98"
)

func TestRepositoryCreateChange(t *testing.T) {
	t.Run("stores and returns every field", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)

		got := mustCreate(ctx, t, repo, runA, "dream")
		assert.NotEmpty(t, got.ID)
		assert.Equal(t, runA, got.RunID)
		assert.Equal(t, "dream", got.Flow)
		assert.Equal(t, changes.KindMerged, got.Kind)
		assert.Equal(t, "duplicate", got.Reason)
		assert.Equal(t, "merged a and b", got.Summary)
		assert.Equal(t, []string{layout.Rule("a.md"), layout.Note("x", "b.md")}, got.Paths)
		assert.Equal(t, testSHA, got.CommitSHA)
		assert.False(t, got.CreatedAt.IsZero())
		assert.Nil(t, got.UndoneAt)
		assert.Nil(t, got.UndoSHA)
	})

	t.Run("paths with commas and quotes round trip", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		n := newChange(runA, "dream")
		n.Paths = []string{layout.RulesDir() + `/a,b "c".md`, layout.RulesDir() + "/{x}.md"}

		created, err := repo.CreateChange(ctx, n)
		require.NoError(t, err)
		got, err := repo.GetChange(ctx, created.ID)
		require.NoError(t, err)
		assert.Equal(t, n.Paths, got.Paths)
	})

	t.Run("rewritten kind is stored", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		n := newChange(runA, "dream")
		n.Kind = changes.KindRewritten

		got, err := repo.CreateChange(ctx, n)
		require.NoError(t, err)
		assert.Equal(t, changes.KindRewritten, got.Kind)
	})

	t.Run("topics kind is stored", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		n := newChange(runA, "dream")
		n.Kind = changes.KindTopics

		got, err := repo.CreateChange(ctx, n)
		require.NoError(t, err)
		assert.Equal(t, changes.KindTopics, got.Kind)
	})

	t.Run("facts kind is stored", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		n := newChange(runA, "dream")
		n.Kind = changes.KindFacts

		got, err := repo.CreateChange(ctx, n)
		require.NoError(t, err)
		assert.Equal(t, changes.KindFacts, got.Kind)
	})

	t.Run("learned kind is stored", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		n := newChange(runA, "lessons")
		n.Kind = changes.KindLearned

		got, err := repo.CreateChange(ctx, n)
		require.NoError(t, err)
		assert.Equal(t, changes.KindLearned, got.Kind)
	})

	t.Run("unknown kind violates the check constraint", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		n := newChange(runA, "dream")
		n.Kind = changes.Kind("deleted")

		_, err := repo.CreateChange(ctx, n)
		require.Error(t, err)
	})
}

func TestRepositoryGetChange(t *testing.T) {
	t.Run("returns the stored change", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		created := mustCreate(ctx, t, repo, runA, "dream")

		got, err := repo.GetChange(ctx, created.ID)
		require.NoError(t, err)
		assert.Equal(t, created, got)
	})

	t.Run("unknown id is not found", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)

		_, err := repo.GetChange(ctx, missingID)
		require.ErrorIs(t, err, domain.ErrNotFound)
	})

	t.Run("malformed id is not found", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)

		_, err := repo.GetChange(ctx, "not-a-uuid")
		require.ErrorIs(t, err, domain.ErrNotFound)
	})
}

func TestRepositoryListChanges(t *testing.T) {
	t.Run("lists newest first", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		old := mustCreate(ctx, t, repo, runA, "dream")
		backdateCreated(ctx, t, old.ID, time.Hour)
		recent := mustCreate(ctx, t, repo, runA, "dream")

		got, err := repo.ListChanges(ctx, changes.ListFilter{Limit: 10})
		require.NoError(t, err)
		require.Len(t, got, 2)
		assert.Equal(t, recent.ID, got[0].ID)
		assert.Equal(t, old.ID, got[1].ID)
	})

	t.Run("empty result is an empty slice", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)

		got, err := repo.ListChanges(ctx, changes.ListFilter{Limit: 10})
		require.NoError(t, err)
		assert.NotNil(t, got)
		assert.Empty(t, got)
	})

	t.Run("filters by run id", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		target := mustCreate(ctx, t, repo, runA, "dream")
		mustCreate(ctx, t, repo, runB, "dream")
		run := runA

		got, err := repo.ListChanges(ctx, changes.ListFilter{RunID: &run, Limit: 10})
		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, target.ID, got[0].ID)
	})

	t.Run("filters by flow", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		target := mustCreate(ctx, t, repo, runA, "dream")
		mustCreate(ctx, t, repo, runA, "other")
		flow := "dream"

		got, err := repo.ListChanges(ctx, changes.ListFilter{Flow: &flow, Limit: 10})
		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, target.ID, got[0].ID)
	})

	t.Run("filters undone and not undone", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		open := mustCreate(ctx, t, repo, runA, "dream")
		reverted := mustCreate(ctx, t, repo, runA, "dream")
		_, err := repo.MarkUndone(ctx, changes.Undo{ID: reverted.ID, UndoSHA: undoSHA})
		require.NoError(t, err)
		yes, no := true, false

		undone, err := repo.ListChanges(ctx, changes.ListFilter{Undone: &yes, Limit: 10})
		require.NoError(t, err)
		require.Len(t, undone, 1)
		assert.Equal(t, reverted.ID, undone[0].ID)

		pending, err := repo.ListChanges(ctx, changes.ListFilter{Undone: &no, Limit: 10})
		require.NoError(t, err)
		require.Len(t, pending, 1)
		assert.Equal(t, open.ID, pending[0].ID)
	})

	t.Run("before is an exclusive keyset bound", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		old := mustCreate(ctx, t, repo, runA, "dream")
		backdateCreated(ctx, t, old.ID, 2*time.Hour)
		recent := mustCreate(ctx, t, repo, runA, "dream")

		got, err := repo.ListChanges(ctx, changes.ListFilter{Before: &recent.CreatedAt, Limit: 10})
		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, old.ID, got[0].ID)
	})

	t.Run("limit caps the result", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		mustCreate(ctx, t, repo, runA, "dream")
		mustCreate(ctx, t, repo, runA, "dream")
		mustCreate(ctx, t, repo, runA, "dream")

		got, err := repo.ListChanges(ctx, changes.ListFilter{Limit: 2})
		require.NoError(t, err)
		assert.Len(t, got, 2)
	})
}

func TestRepositoryMarkUndone(t *testing.T) {
	t.Run("marks the change undone", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		created := mustCreate(ctx, t, repo, runA, "dream")

		got, err := repo.MarkUndone(ctx, changes.Undo{ID: created.ID, UndoSHA: undoSHA})
		require.NoError(t, err)
		assert.NotNil(t, got.UndoneAt)
		require.NotNil(t, got.UndoSHA)
		assert.Equal(t, undoSHA, *got.UndoSHA)
		assert.Equal(t, created.Paths, got.Paths)
	})

	t.Run("second undo is a conflict and keeps the first", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		created := mustCreate(ctx, t, repo, runA, "dream")
		_, err := repo.MarkUndone(ctx, changes.Undo{ID: created.ID, UndoSHA: undoSHA})
		require.NoError(t, err)

		_, err = repo.MarkUndone(ctx, changes.Undo{ID: created.ID, UndoSHA: testSHA})
		require.ErrorIs(t, err, domain.ErrConflict)

		got, err := repo.GetChange(ctx, created.ID)
		require.NoError(t, err)
		require.NotNil(t, got.UndoSHA)
		assert.Equal(t, undoSHA, *got.UndoSHA)
	})

	t.Run("unknown id is not found", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)

		_, err := repo.MarkUndone(ctx, changes.Undo{ID: missingID, UndoSHA: undoSHA})
		require.ErrorIs(t, err, domain.ErrNotFound)
	})

	t.Run("malformed id is not found", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)

		_, err := repo.MarkUndone(ctx, changes.Undo{ID: "not-a-uuid", UndoSHA: undoSHA})
		require.ErrorIs(t, err, domain.ErrNotFound)
	})

	t.Run("concurrent undos succeed exactly once", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		created := mustCreate(ctx, t, repo, runA, "dream")

		const workers = 8
		errs := make([]error, workers)
		var wg sync.WaitGroup
		for i := range workers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, errs[i] = repo.MarkUndone(ctx, changes.Undo{ID: created.ID, UndoSHA: undoSHA})
			}()
		}
		wg.Wait()

		succeeded := 0
		for _, err := range errs {
			if err == nil {
				succeeded++
				continue
			}
			require.ErrorIs(t, err, domain.ErrConflict)
		}
		assert.Equal(t, 1, succeeded)
	})
}
