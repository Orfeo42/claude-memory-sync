package synthapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"testing"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/repeats"
	"claude-memory-sync/internal/synthsettings"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const repeatID = "fedcba9876543210fedcba9876543210"

func repeatSettings(value string) *MockSettings {
	return &MockSettings{ParamsFunc: func(context.Context) ([]synthsettings.Param, error) {
		return []synthsettings.Param{{Key: synthsettings.ParamRepeatMinSessions, Value: value}}, nil
	}}
}

func TestListRepeats(t *testing.T) {
	listingRepeats := func() *MockRepeats {
		return &MockRepeats{ListFunc: func(context.Context, repeats.Query) (repeats.Listing, error) {
			return repeats.Listing{
				Candidates:   []repeats.Candidate{{ID: repeatID, Kind: repeats.KindError, Sessions: 4}},
				Total:        1,
				SessionsRead: 9,
				MinSessions:  4,
			}, nil
		}}
	}

	t.Run("passes filters, paging and the minimum from the setting", func(t *testing.T) {
		found := listingRepeats()
		rec := do(t, New(Deps{Repeats: found, Settings: repeatSettings("4")}), http.MethodGet, "/api/repeats?kind=sequence&project=HOME-alpha-project&dismissed=true&offset=20&limit=10", "")

		require.Equal(t, http.StatusOK, rec.Code)
		require.Len(t, found.ListCalls(), 1)
		assert.Equal(t, repeats.Query{Kind: repeats.KindSequence, Project: "HOME-alpha-project", Dismissed: true, MinSessions: 4, Offset: 20, Limit: 10}, found.ListCalls()[0].Query)
		assert.Contains(t, rec.Body.String(), `"id":"`+repeatID+`"`)
		assert.Contains(t, rec.Body.String(), `"sessions_read":9`)
		assert.Contains(t, rec.Body.String(), `"projects":[],"machines":[]`)
	})

	t.Run("applies the defaults", func(t *testing.T) {
		found := listingRepeats()
		rec := do(t, New(Deps{Repeats: found, Settings: repeatSettings("3")}), http.MethodGet, "/api/repeats", "")

		require.Equal(t, http.StatusOK, rec.Code)
		require.Len(t, found.ListCalls(), 1)
		assert.Equal(t, repeats.Query{MinSessions: 3, Limit: 50}, found.ListCalls()[0].Query)
	})

	t.Run("an empty listing has empty arrays", func(t *testing.T) {
		found := &MockRepeats{ListFunc: func(context.Context, repeats.Query) (repeats.Listing, error) {
			return repeats.Listing{}, nil
		}}
		rec := do(t, New(Deps{Repeats: found, Settings: repeatSettings("3")}), http.MethodGet, "/api/repeats", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"candidates":[]`)
		assert.Contains(t, rec.Body.String(), `"projects":[]`)
	})

	t.Run("an unknown kind is 422", func(t *testing.T) {
		found := &MockRepeats{}
		rec := do(t, New(Deps{Repeats: found}), http.MethodGet, "/api/repeats?kind=other", "")

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Empty(t, found.ListCalls())
	})

	t.Run("a limit above the maximum is 422", func(t *testing.T) {
		rec := do(t, New(Deps{Repeats: &MockRepeats{}}), http.MethodGet, "/api/repeats?limit=201", "")
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})

	t.Run("a negative offset is 422", func(t *testing.T) {
		rec := do(t, New(Deps{Repeats: &MockRepeats{}}), http.MethodGet, "/api/repeats?offset=-1", "")
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})

	t.Run("a setting that cannot be read is an error", func(t *testing.T) {
		found := &MockRepeats{}
		settings := &MockSettings{ParamsFunc: func(context.Context) ([]synthsettings.Param, error) {
			return nil, domain.Error(errors.New("connection refused"), "list settings failed")
		}}
		rec := do(t, New(Deps{Repeats: found, Settings: settings}), http.MethodGet, "/api/repeats", "")

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Empty(t, found.ListCalls())
	})

	t.Run("a search error is 500 without details", func(t *testing.T) {
		found := &MockRepeats{ListFunc: func(context.Context, repeats.Query) (repeats.Listing, error) {
			return repeats.Listing{}, domain.Error(errors.New("open /data/extracts: permission denied"), "read extracts failed", slog.String("dir", "/data/extracts"))
		}}
		rec := do(t, New(Deps{Repeats: found, Settings: repeatSettings("3")}), http.MethodGet, "/api/repeats", "")

		require.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.NotContains(t, rec.Body.String(), "/data/extracts")
	})
}

func TestGetRepeat(t *testing.T) {
	t.Run("returns the finding with empty arrays", func(t *testing.T) {
		found := &MockRepeats{GetFunc: func(context.Context, string, int) (repeats.Detail, error) {
			return repeats.Detail{Candidate: repeats.Candidate{ID: repeatID}}, nil
		}}
		rec := do(t, New(Deps{Repeats: found, Settings: repeatSettings("5")}), http.MethodGet, "/api/repeats/"+repeatID, "")

		require.Equal(t, http.StatusOK, rec.Code)
		require.Len(t, found.GetCalls(), 1)
		assert.Equal(t, repeatID, found.GetCalls()[0].ID)
		assert.Equal(t, 5, found.GetCalls()[0].MinSessions)
		assert.Contains(t, rec.Body.String(), `"projects":[]`)
		assert.Contains(t, rec.Body.String(), `"machines":[]`)
		assert.Contains(t, rec.Body.String(), `"places":[]`)
	})

	t.Run("a malformed id is 422", func(t *testing.T) {
		found := &MockRepeats{}
		rec := do(t, New(Deps{Repeats: found}), http.MethodGet, "/api/repeats/NOT-AN-ID", "")

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Empty(t, found.GetCalls())
	})

	t.Run("an unknown id is 404", func(t *testing.T) {
		found := &MockRepeats{GetFunc: func(context.Context, string, int) (repeats.Detail, error) {
			return repeats.Detail{}, domain.Error(domain.ErrNotFound, "no repetition")
		}}
		rec := do(t, New(Deps{Repeats: found, Settings: repeatSettings("3")}), http.MethodGet, "/api/repeats/"+repeatID, "")
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})
}

func TestDismissRepeat(t *testing.T) {
	t.Run("dismisses and answers 204", func(t *testing.T) {
		found := &MockRepeats{DismissFunc: func(context.Context, string) error { return nil }}
		rec := do(t, New(Deps{Repeats: found}), http.MethodPost, "/api/repeats/"+repeatID+"/dismiss", "")

		require.Equal(t, http.StatusNoContent, rec.Code)
		require.Len(t, found.DismissCalls(), 1)
		assert.Equal(t, repeatID, found.DismissCalls()[0].ID)
	})

	t.Run("an unknown id is 404", func(t *testing.T) {
		found := &MockRepeats{DismissFunc: func(context.Context, string) error { return domain.Error(domain.ErrNotFound, "no repetition") }}
		rec := do(t, New(Deps{Repeats: found}), http.MethodPost, "/api/repeats/"+repeatID+"/dismiss", "")
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})
}

func TestRestoreRepeat(t *testing.T) {
	t.Run("restores and answers 204", func(t *testing.T) {
		found := &MockRepeats{RestoreFunc: func(context.Context, string) error { return nil }}
		rec := do(t, New(Deps{Repeats: found}), http.MethodPost, "/api/repeats/"+repeatID+"/restore", "")

		require.Equal(t, http.StatusNoContent, rec.Code)
		require.Len(t, found.RestoreCalls(), 1)
		assert.Equal(t, repeatID, found.RestoreCalls()[0].ID)
	})

	t.Run("a malformed id is 422", func(t *testing.T) {
		found := &MockRepeats{}
		rec := do(t, New(Deps{Repeats: found}), http.MethodPost, "/api/repeats/NOT-AN-ID/restore", "")

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Empty(t, found.RestoreCalls())
	})
}
