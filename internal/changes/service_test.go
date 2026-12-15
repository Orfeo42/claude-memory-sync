package changes

import (
	"context"
	"testing"

	"claude-memory-sync/internal/layout"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
)

const testSHA = "0123456789abcdef0123456789abcdef01234567"

func validChange() NewChange {
	return NewChange{
		RunID:     "11111111-1111-1111-1111-111111111111",
		Flow:      "dream",
		Kind:      KindMerged,
		Reason:    "duplicate",
		Summary:   "merged a and b",
		Paths:     []string{layout.Rule("a.md"), layout.Note("x", "b.md")},
		CommitSHA: testSHA,
	}
}

func TestServiceCreate(t *testing.T) {
	t.Run("stores a valid change", func(t *testing.T) {
		repo := &MockRepository{
			CreateChangeFunc: func(_ context.Context, n NewChange) (Change, error) {
				return Change{ID: "c1", Flow: n.Flow, Kind: n.Kind, Paths: n.Paths}, nil
			},
		}

		got, err := NewService(repo).Create(t.Context(), validChange())
		require.NoError(t, err)
		assert.Equal(t, "c1", got.ID)
		assert.Equal(t, validChange(), repo.CreateChangeCalls()[0].N)
	})

	t.Run("unknown kind is a validation error", func(t *testing.T) {
		repo := &MockRepository{}
		n := validChange()
		n.Kind = Kind("deleted")

		_, err := NewService(repo).Create(t.Context(), n)
		require.ErrorIs(t, err, domain.ErrValidation)
		assert.Empty(t, repo.CreateChangeCalls())
	})

	t.Run("absolute path is a validation error", func(t *testing.T) {
		repo := &MockRepository{}
		n := validChange()
		n.Paths = []string{"/etc/passwd"}

		_, err := NewService(repo).Create(t.Context(), n)
		require.ErrorIs(t, err, domain.ErrValidation)
		assert.Empty(t, repo.CreateChangeCalls())
	})

	t.Run("parent traversal is a validation error", func(t *testing.T) {
		repo := &MockRepository{}
		n := validChange()
		n.Paths = []string{"../outside.md"}

		_, err := NewService(repo).Create(t.Context(), n)
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("embedded parent segment is a validation error", func(t *testing.T) {
		repo := &MockRepository{}
		n := validChange()
		n.Paths = []string{layout.RulesDir() + "/../a.md"}

		_, err := NewService(repo).Create(t.Context(), n)
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("unclean path is a validation error", func(t *testing.T) {
		repo := &MockRepository{}
		n := validChange()
		n.Paths = []string{layout.RulesDir() + "//a.md"}

		_, err := NewService(repo).Create(t.Context(), n)
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("empty path is a validation error", func(t *testing.T) {
		repo := &MockRepository{}
		n := validChange()
		n.Paths = []string{""}

		_, err := NewService(repo).Create(t.Context(), n)
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("dot path is a validation error", func(t *testing.T) {
		repo := &MockRepository{}
		n := validChange()
		n.Paths = []string{"."}

		_, err := NewService(repo).Create(t.Context(), n)
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("repository error is wrapped", func(t *testing.T) {
		repo := &MockRepository{
			CreateChangeFunc: func(_ context.Context, _ NewChange) (Change, error) { return Change{}, domain.ErrInternal },
		}

		_, err := NewService(repo).Create(t.Context(), validChange())
		require.ErrorIs(t, err, domain.ErrInternal)
	})
}

func TestServiceGet(t *testing.T) {
	t.Run("returns the change with non-nil paths", func(t *testing.T) {
		repo := &MockRepository{
			GetChangeFunc: func(_ context.Context, id string) (Change, error) { return Change{ID: id}, nil },
		}

		got, err := NewService(repo).Get(t.Context(), "c1")
		require.NoError(t, err)
		assert.Equal(t, "c1", got.ID)
		assert.NotNil(t, got.Paths)
	})

	t.Run("not found is preserved", func(t *testing.T) {
		repo := &MockRepository{
			GetChangeFunc: func(_ context.Context, _ string) (Change, error) {
				return Change{}, domain.Error(domain.ErrNotFound, "change not found")
			},
		}

		_, err := NewService(repo).Get(t.Context(), "c1")
		require.ErrorIs(t, err, domain.ErrNotFound)
	})
}

func TestServiceList(t *testing.T) {
	t.Run("applies the default limit", func(t *testing.T) {
		repo := &MockRepository{
			ListChangesFunc: func(_ context.Context, _ ListFilter) ([]Change, error) { return nil, nil },
		}

		_, err := NewService(repo).List(t.Context(), ListFilter{})
		require.NoError(t, err)
		assert.Equal(t, 100, repo.ListChangesCalls()[0].F.Limit)
	})

	t.Run("keeps an explicit limit", func(t *testing.T) {
		repo := &MockRepository{
			ListChangesFunc: func(_ context.Context, _ ListFilter) ([]Change, error) { return nil, nil },
		}

		_, err := NewService(repo).List(t.Context(), ListFilter{Limit: 7})
		require.NoError(t, err)
		assert.Equal(t, 7, repo.ListChangesCalls()[0].F.Limit)
	})

	t.Run("paths are never nil", func(t *testing.T) {
		repo := &MockRepository{
			ListChangesFunc: func(_ context.Context, _ ListFilter) ([]Change, error) { return []Change{{ID: "c1"}}, nil },
		}

		got, err := NewService(repo).List(t.Context(), ListFilter{})
		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.NotNil(t, got[0].Paths)
	})

	t.Run("repository error is wrapped", func(t *testing.T) {
		repo := &MockRepository{
			ListChangesFunc: func(_ context.Context, _ ListFilter) ([]Change, error) { return nil, domain.ErrInternal },
		}

		_, err := NewService(repo).List(t.Context(), ListFilter{})
		require.ErrorIs(t, err, domain.ErrInternal)
	})
}

func TestServiceMarkUndone(t *testing.T) {
	t.Run("marks the change undone", func(t *testing.T) {
		repo := &MockRepository{
			MarkUndoneFunc: func(_ context.Context, u Undo) (Change, error) {
				return Change{ID: u.ID, UndoSHA: &u.UndoSHA}, nil
			},
		}

		got, err := NewService(repo).MarkUndone(t.Context(), Undo{ID: "c1", UndoSHA: testSHA})
		require.NoError(t, err)
		assert.Equal(t, "c1", got.ID)
		assert.NotNil(t, got.Paths)
		assert.Equal(t, Undo{ID: "c1", UndoSHA: testSHA}, repo.MarkUndoneCalls()[0].U)
	})

	t.Run("conflict is preserved", func(t *testing.T) {
		repo := &MockRepository{
			MarkUndoneFunc: func(_ context.Context, _ Undo) (Change, error) {
				return Change{}, domain.Error(domain.ErrConflict, "change already undone")
			},
		}

		_, err := NewService(repo).MarkUndone(t.Context(), Undo{ID: "c1", UndoSHA: testSHA})
		require.ErrorIs(t, err, domain.ErrConflict)
	})

	t.Run("not found is preserved", func(t *testing.T) {
		repo := &MockRepository{
			MarkUndoneFunc: func(_ context.Context, _ Undo) (Change, error) {
				return Change{}, domain.Error(domain.ErrNotFound, "change not found")
			},
		}

		_, err := NewService(repo).MarkUndone(t.Context(), Undo{ID: "c1", UndoSHA: testSHA})
		require.ErrorIs(t, err, domain.ErrNotFound)
	})
}
