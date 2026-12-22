package synthapi

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"claude-memory-sync/internal/changes"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/pipeline/client"
	"claude-memory-sync/internal/runs"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestListRuns(t *testing.T) {
	t.Run("passes filters and default limit", func(t *testing.T) {
		pl := &MockPipeline{ListRunsFunc: func(_ context.Context, _ client.ListRunsParams) ([]runs.Run, error) {
			return []runs.Run{{ID: "r1"}}, nil
		}}
		rec := do(t, New(Deps{Pipeline: pl}), http.MethodGet, "/api/runs?flow=intake&status=failed", "")

		require.Equal(t, http.StatusOK, rec.Code)
		params := pl.ListRunsCalls()[0].Params
		assert.Equal(t, "intake", params.Flow)
		assert.Equal(t, runs.StatusFailed, *params.Status)
		assert.Equal(t, 50, params.Limit)
		assert.Nil(t, params.Before)
		assert.False(t, params.HideIdle)
	})

	t.Run("hide_idle is forwarded", func(t *testing.T) {
		pl := &MockPipeline{ListRunsFunc: func(_ context.Context, _ client.ListRunsParams) ([]runs.Run, error) { return nil, nil }}
		rec := do(t, New(Deps{Pipeline: pl}), http.MethodGet, "/api/runs?hide_idle=true", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.True(t, pl.ListRunsCalls()[0].Params.HideIdle)
	})

	t.Run("before is forwarded", func(t *testing.T) {
		pl := &MockPipeline{ListRunsFunc: func(_ context.Context, _ client.ListRunsParams) ([]runs.Run, error) { return nil, nil }}
		rec := do(t, New(Deps{Pipeline: pl}), http.MethodGet, "/api/runs?before=2026-01-01T00:00:00Z&limit=5", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.JSONEq(t, `{"runs":[]}`, rec.Body.String())
		assert.True(t, t0.Equal(*pl.ListRunsCalls()[0].Params.Before))
		assert.Equal(t, 5, pl.ListRunsCalls()[0].Params.Limit)
	})

	t.Run("before keeps its fraction", func(t *testing.T) {
		pl := &MockPipeline{ListRunsFunc: func(_ context.Context, _ client.ListRunsParams) ([]runs.Run, error) { return nil, nil }}
		rec := do(t, New(Deps{Pipeline: pl}), http.MethodGet, "/api/runs?before=2026-01-01T00:00:00.123456Z&limit=5", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.JSONEq(t, `{"runs":[]}`, rec.Body.String())
		assert.True(t, t0.Add(123456*time.Microsecond).Equal(*pl.ListRunsCalls()[0].Params.Before))
		assert.Equal(t, 5, pl.ListRunsCalls()[0].Params.Limit)
	})

	t.Run("limit over 200 is 422", func(t *testing.T) {
		rec := do(t, New(Deps{Pipeline: &MockPipeline{}}), http.MethodGet, "/api/runs?limit=201", "")
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})

	t.Run("invalid status is 422", func(t *testing.T) {
		rec := do(t, New(Deps{Pipeline: &MockPipeline{}}), http.MethodGet, "/api/runs?status=bogus", "")
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})

	t.Run("upstream error is 502", func(t *testing.T) {
		pl := &MockPipeline{ListRunsFunc: func(_ context.Context, _ client.ListRunsParams) ([]runs.Run, error) {
			return nil, domain.Error(domain.ErrUpstream, "down")
		}}
		rec := do(t, New(Deps{Pipeline: pl}), http.MethodGet, "/api/runs", "")
		assert.Equal(t, http.StatusBadGateway, rec.Code)
	})
}

func TestGetRun(t *testing.T) {
	t.Run("returns run with empty steps and changes lists", func(t *testing.T) {
		pl := &MockPipeline{GetRunFunc: func(_ context.Context, id string) (runs.RunDetail, error) {
			return runs.RunDetail{Run: runs.Run{ID: id}}, nil
		}}
		c := &MockChanges{ListChangesFunc: func(_ context.Context, _ client.ListChangesParams) ([]changes.Change, error) {
			return nil, nil
		}}
		rec := do(t, New(Deps{Pipeline: pl, Changes: c}), http.MethodGet, "/api/runs/r1", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"steps":[]`)
		assert.Contains(t, rec.Body.String(), `"changes":[]`)
		assert.Contains(t, rec.Body.String(), `"run":{"id":"r1"`)
	})

	t.Run("includes the changes of the run", func(t *testing.T) {
		pl := &MockPipeline{GetRunFunc: func(_ context.Context, id string) (runs.RunDetail, error) {
			return runs.RunDetail{Run: runs.Run{ID: id}}, nil
		}}
		c := &MockChanges{ListChangesFunc: func(_ context.Context, _ client.ListChangesParams) ([]changes.Change, error) {
			return []changes.Change{{ID: "c1", RunID: "r1", Summary: "merged two"}}, nil
		}}
		rec := do(t, New(Deps{Pipeline: pl, Changes: c}), http.MethodGet, "/api/runs/r1", "")

		require.Equal(t, http.StatusOK, rec.Code)
		var body struct {
			Run     runs.Run         `json:"run"`
			Changes []changes.Change `json:"changes"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.Equal(t, "r1", body.Run.ID)
		require.Len(t, body.Changes, 1)
		assert.Equal(t, "c1", body.Changes[0].ID)
		require.Len(t, c.ListChangesCalls(), 1)
		assert.Equal(t, client.ListChangesParams{RunID: "r1", Limit: 500}, c.ListChangesCalls()[0].Params)
	})

	t.Run("changes upstream error is 502", func(t *testing.T) {
		pl := &MockPipeline{GetRunFunc: func(_ context.Context, id string) (runs.RunDetail, error) {
			return runs.RunDetail{Run: runs.Run{ID: id}}, nil
		}}
		c := &MockChanges{ListChangesFunc: func(_ context.Context, _ client.ListChangesParams) ([]changes.Change, error) {
			return nil, domain.Error(domain.ErrUpstream, "down")
		}}
		rec := do(t, New(Deps{Pipeline: pl, Changes: c}), http.MethodGet, "/api/runs/r1", "")

		assert.Equal(t, http.StatusBadGateway, rec.Code)
	})

	t.Run("not found is 404", func(t *testing.T) {
		pl := &MockPipeline{GetRunFunc: func(_ context.Context, _ string) (runs.RunDetail, error) {
			return runs.RunDetail{}, domain.Error(domain.ErrNotFound, "no run")
		}}
		rec := do(t, New(Deps{Pipeline: pl}), http.MethodGet, "/api/runs/x", "")
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})
}
