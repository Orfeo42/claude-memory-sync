package client

import (
	"net/http"
	"testing"
	"time"

	"claude-memory-sync/internal/layout"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/changes"
	"claude-memory-sync/internal/domain"
)

const changeSHA = "0123456789abcdef0123456789abcdef01234567"

var (
	changedPath = layout.Rule("a.md")
	changeJSON  = `{"id":"c1","run_id":"r1","flow":"dream","kind":"merged","reason":"duplicate","summary":"merged a and b","paths":["` + changedPath + `"],"commit_sha":"` + changeSHA + `","created_at":"2026-01-01T00:00:00Z"}`
)

func TestCreateChange(t *testing.T) {
	t.Run("posts body and returns change", func(t *testing.T) {
		c, rec := fakeServer(t, http.StatusCreated, changeJSON)

		got, err := c.CreateChange(t.Context(), CreateChangeRequest{
			RunID:     "r1",
			Flow:      "dream",
			Kind:      changes.KindMerged,
			Reason:    "duplicate",
			Summary:   "merged a and b",
			Paths:     []string{changedPath},
			CommitSHA: changeSHA,
		})
		require.NoError(t, err)
		assert.Equal(t, "c1", got.ID)
		assert.Equal(t, changes.KindMerged, got.Kind)
		assert.Equal(t, http.MethodPost, rec.method)
		assert.Equal(t, "/v1/changes", rec.path)
		assert.Equal(t, "Bearer "+testToken, rec.auth)
		assert.Equal(t, "dream", rec.body["flow"])
		assert.Equal(t, "merged", rec.body["kind"])
		assert.Equal(t, changeSHA, rec.body["commit_sha"])
		assert.Equal(t, []any{changedPath}, rec.body["paths"])
	})

	t.Run("400 maps to validation", func(t *testing.T) {
		c, _ := fakeServer(t, http.StatusBadRequest, `{"detail":"bad"}`)

		_, err := c.CreateChange(t.Context(), CreateChangeRequest{})
		require.ErrorIs(t, err, domain.ErrValidation)
	})
}

func TestListChanges(t *testing.T) {
	t.Run("sends filters and decodes wrapped changes", func(t *testing.T) {
		c, rec := fakeServer(t, http.StatusOK, `{"changes":[`+changeJSON+`]}`)
		undone := false
		before := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)

		got, err := c.ListChanges(t.Context(), ListChangesParams{RunID: "r1", Flow: "dream", Undone: &undone, Before: &before, Limit: 5})
		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, http.MethodGet, rec.method)
		assert.Equal(t, "/v1/changes", rec.path)
		assert.Contains(t, rec.query, "run_id=r1")
		assert.Contains(t, rec.query, "flow=dream")
		assert.Contains(t, rec.query, "undone=false")
		assert.Contains(t, rec.query, "limit=5")
		assert.Contains(t, rec.query, "before=2026-01-02T00%3A00%3A00Z")
	})

	t.Run("sends before with its fraction", func(t *testing.T) {
		c, rec := fakeServer(t, http.StatusOK, `{"changes":[]}`)
		before := time.Date(2026, 1, 2, 3, 4, 5, 123456000, time.UTC)

		_, err := c.ListChanges(t.Context(), ListChangesParams{Before: &before})
		require.NoError(t, err)
		assert.Equal(t, "before=2026-01-02T03%3A04%3A05.123456Z", rec.query)
	})

	t.Run("null changes becomes empty slice", func(t *testing.T) {
		c, _ := fakeServer(t, http.StatusOK, `{"changes":null}`)

		got, err := c.ListChanges(t.Context(), ListChangesParams{})
		require.NoError(t, err)
		assert.NotNil(t, got)
		assert.Empty(t, got)
	})
}

func TestGetChange(t *testing.T) {
	t.Run("decodes change", func(t *testing.T) {
		c, rec := fakeServer(t, http.StatusOK, changeJSON)

		got, err := c.GetChange(t.Context(), "c1")
		require.NoError(t, err)
		assert.Equal(t, "c1", got.ID)
		assert.Equal(t, []string{changedPath}, got.Paths)
		assert.Equal(t, "/v1/changes/c1", rec.path)
	})

	t.Run("404 maps to not found", func(t *testing.T) {
		c, _ := fakeServer(t, http.StatusNotFound, `{"detail":"missing"}`)

		_, err := c.GetChange(t.Context(), "nope")
		require.ErrorIs(t, err, domain.ErrNotFound)
	})
}

func TestMarkChangeUndone(t *testing.T) {
	t.Run("posts undo sha", func(t *testing.T) {
		c, rec := fakeServer(t, http.StatusOK, changeJSON)

		_, err := c.MarkChangeUndone(t.Context(), "c1", changeSHA)
		require.NoError(t, err)
		assert.Equal(t, http.MethodPost, rec.method)
		assert.Equal(t, "/v1/changes/c1/undone", rec.path)
		assert.Equal(t, changeSHA, rec.body["undo_sha"])
	})

	t.Run("409 maps to conflict", func(t *testing.T) {
		c, _ := fakeServer(t, http.StatusConflict, `{"detail":"already undone"}`)

		_, err := c.MarkChangeUndone(t.Context(), "c1", changeSHA)
		require.ErrorIs(t, err, domain.ErrConflict)
	})
}
