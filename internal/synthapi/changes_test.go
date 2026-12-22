package synthapi

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"claude-memory-sync/internal/changes"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitutil/gittest"
	"claude-memory-sync/internal/pipeline/client"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestListChanges(t *testing.T) {
	t.Run("maps query params to the client", func(t *testing.T) {
		var got client.ListChangesParams
		c := &MockChanges{ListChangesFunc: func(_ context.Context, p client.ListChangesParams) ([]changes.Change, error) {
			got = p
			return []changes.Change{{ID: "c1", Flow: "dream"}}, nil
		}}
		rec := do(t, New(Deps{Changes: c}), http.MethodGet, "/api/changes?run_id=0b5f5f0e-7f0a-4d2e-9f3a-0123456789ab&flow=dream&undone=false&limit=5", "")

		require.Equal(t, http.StatusOK, rec.Code)
		require.NotNil(t, got.Undone)
		assert.False(t, *got.Undone)
		assert.Equal(t, "0b5f5f0e-7f0a-4d2e-9f3a-0123456789ab", got.RunID)
		assert.Equal(t, "dream", got.Flow)
		assert.Equal(t, 5, got.Limit)
		assert.Contains(t, rec.Body.String(), `"id":"c1"`)
	})

	t.Run("before is forwarded with its fraction", func(t *testing.T) {
		var got client.ListChangesParams
		c := &MockChanges{ListChangesFunc: func(_ context.Context, p client.ListChangesParams) ([]changes.Change, error) {
			got = p
			return nil, nil
		}}
		rec := do(t, New(Deps{Changes: c}), http.MethodGet, "/api/changes?before=2026-01-02T03:04:05.123456Z", "")

		require.Equal(t, http.StatusOK, rec.Code)
		require.NotNil(t, got.Before)
		assert.True(t, time.Date(2026, 1, 2, 3, 4, 5, 123456000, time.UTC).Equal(*got.Before))
	})

	t.Run("no params leaves before unset", func(t *testing.T) {
		var got client.ListChangesParams
		c := &MockChanges{ListChangesFunc: func(_ context.Context, p client.ListChangesParams) ([]changes.Change, error) {
			got = p
			return nil, nil
		}}
		rec := do(t, New(Deps{Changes: c}), http.MethodGet, "/api/changes", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Nil(t, got.Before)
	})

	t.Run("no params leaves undone unset and defaults the limit", func(t *testing.T) {
		var got client.ListChangesParams
		c := &MockChanges{ListChangesFunc: func(_ context.Context, p client.ListChangesParams) ([]changes.Change, error) {
			got = p
			return nil, nil
		}}
		rec := do(t, New(Deps{Changes: c}), http.MethodGet, "/api/changes", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Nil(t, got.Undone)
		assert.Equal(t, 100, got.Limit)
		assert.Contains(t, rec.Body.String(), `"changes":[]`)
	})

	t.Run("invalid undone is 422 and client not called", func(t *testing.T) {
		c := &MockChanges{}
		rec := do(t, New(Deps{Changes: c}), http.MethodGet, "/api/changes?undone=maybe", "")

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Empty(t, c.ListChangesCalls())
	})

	t.Run("upstream error is 502", func(t *testing.T) {
		c := &MockChanges{ListChangesFunc: func(_ context.Context, _ client.ListChangesParams) ([]changes.Change, error) {
			return nil, domain.Error(domain.ErrUpstream, "down")
		}}
		rec := do(t, New(Deps{Changes: c}), http.MethodGet, "/api/changes", "")

		assert.Equal(t, http.StatusBadGateway, rec.Code)
	})
}

func TestGetChange(t *testing.T) {
	t.Run("returns the change", func(t *testing.T) {
		c := &MockChanges{GetChangeFunc: func(_ context.Context, id string) (changes.Change, error) {
			return changes.Change{ID: id, Summary: "merged two"}, nil
		}}
		rec := do(t, New(Deps{Changes: c}), http.MethodGet, "/api/changes/c1", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"summary":"merged two"`)
	})

	t.Run("includes the diff of the commit limited to the change paths", func(t *testing.T) {
		workDir := t.TempDir()
		gittest.RunGit(t, workDir, nil, "init", "--initial-branch=main")
		gittest.RunGit(t, workDir, nil, "config", "user.name", "alice")
		gittest.RunGit(t, workDir, nil, "config", "user.email", "alice@local")
		require.NoError(t, os.WriteFile(filepath.Join(workDir, "a.md"), []byte("alpha\n"), 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(workDir, "b.md"), []byte("beta\n"), 0o600))
		gittest.RunGit(t, workDir, nil, "add", "-A")
		gittest.RunGit(t, workDir, nil, "commit", "-m", "both")
		sha := strings.TrimSpace(gittest.RunGit(t, workDir, nil, "rev-parse", "HEAD"))
		c := &MockChanges{GetChangeFunc: func(_ context.Context, id string) (changes.Change, error) {
			return changes.Change{ID: id, CommitSHA: sha, Paths: []string{"a.md"}}, nil
		}}
		rec := do(t, New(Deps{Changes: c, WorkDir: workDir}), http.MethodGet, "/api/changes/c1", "")

		require.Equal(t, http.StatusOK, rec.Code)
		var body struct {
			ID   string `json:"id"`
			Diff string `json:"diff"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.Equal(t, "c1", body.ID)
		assert.Contains(t, body.Diff, "+alpha")
		assert.NotContains(t, body.Diff, "beta")
	})

	t.Run("an unknown commit gives an empty diff, not an error", func(t *testing.T) {
		c := &MockChanges{GetChangeFunc: func(_ context.Context, id string) (changes.Change, error) {
			return changes.Change{ID: id, CommitSHA: "0123456789abcdef0123456789abcdef01234567", Paths: []string{"a.md"}}, nil
		}}
		rec := do(t, New(Deps{Changes: c, WorkDir: t.TempDir()}), http.MethodGet, "/api/changes/c1", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"diff":""`)
	})

	t.Run("not found is 404", func(t *testing.T) {
		c := &MockChanges{GetChangeFunc: func(_ context.Context, _ string) (changes.Change, error) {
			return changes.Change{}, domain.Error(domain.ErrNotFound, "no such change")
		}}
		rec := do(t, New(Deps{Changes: c}), http.MethodGet, "/api/changes/missing", "")

		assert.Equal(t, http.StatusNotFound, rec.Code)
	})
}

func TestUndoChange(t *testing.T) {
	t.Run("returns the updated change", func(t *testing.T) {
		sha := "abc"
		u := &MockChangeUndo{UndoFunc: func(_ context.Context, id string) (changes.Change, error) {
			return changes.Change{ID: id, UndoSHA: &sha}, nil
		}}
		rec := do(t, New(Deps{ChangeUndo: u}), http.MethodPost, "/api/changes/c1/undo", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"undo_sha":"abc"`)
		require.Len(t, u.UndoCalls(), 1)
		assert.Equal(t, "c1", u.UndoCalls()[0].ID)
	})

	t.Run("conflict is 409", func(t *testing.T) {
		u := &MockChangeUndo{UndoFunc: func(_ context.Context, _ string) (changes.Change, error) {
			return changes.Change{}, domain.Error(domain.ErrConflict, "already undone")
		}}
		rec := do(t, New(Deps{ChangeUndo: u}), http.MethodPost, "/api/changes/c1/undo", "")

		assert.Equal(t, http.StatusConflict, rec.Code)
	})

	t.Run("not found is 404", func(t *testing.T) {
		u := &MockChangeUndo{UndoFunc: func(_ context.Context, _ string) (changes.Change, error) {
			return changes.Change{}, domain.Error(domain.ErrNotFound, "no such change")
		}}
		rec := do(t, New(Deps{ChangeUndo: u}), http.MethodPost, "/api/changes/c1/undo", "")

		assert.Equal(t, http.StatusNotFound, rec.Code)
	})
}
