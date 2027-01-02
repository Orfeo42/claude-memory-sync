package synthapi

import (
	"context"
	"net/http"
	"testing"
	"time"

	"claude-memory-sync/internal/changes"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/overview"
	"claude-memory-sync/internal/runs"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func overviewStatus(t *testing.T, err error) int {
	t.Helper()
	service := &MockOverview{BuildFunc: func(_ context.Context, _ time.Time) (overview.Overview, error) {
		return overview.Overview{}, err
	}}
	return do(t, New(Deps{Overview: service}), http.MethodGet, "/api/overview", "").Code
}

func TestGetOverview(t *testing.T) {
	t.Run("returns the built overview", func(t *testing.T) {
		service := &MockOverview{BuildFunc: func(_ context.Context, _ time.Time) (overview.Overview, error) {
			return overview.Overview{
				GeneratedAt: time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC),
				Attention: overview.Attention{
					PendingProposals:        1,
					PendingHabitSuggestions: 4,
					FailedRuns:              []runs.Run{},
					HeldFiles:               []overview.HeldFile{{Machine: "alpha-pc", Path: "global/a.md", Reason: "bad"}},
					MachinesWithoutToken:    []string{"alpha-pc"},
					BrokenLinks:             2,
					Total:                   5,
				},
				Flows:         []overview.Flow{{Name: "intake", Running: true}},
				Machines:      []overview.MachineState{{Name: "alpha-pc", Conflict: "local", HeldFiles: 1}},
				Store:         overview.Store{Files: 3, Topics: 1, Projects: 1, Bytes: 30, AlwaysLoadedBytes: 10},
				LatestChanges: []changes.Change{},
			}, nil
		}}

		rec := do(t, New(Deps{Overview: service}), http.MethodGet, "/api/overview", "")

		require.Equal(t, http.StatusOK, rec.Code)
		require.Len(t, service.BuildCalls(), 1)
		assert.JSONEq(t, `{
			"generated_at":"2026-12-22T10:00:00Z",
			"attention":{"pending_proposals":1,"pending_habit_suggestions":4,"failed_runs":[],"held_files":[{"machine":"alpha-pc","path":"global/a.md","reason":"bad"}],"machines_without_token":["alpha-pc"],"broken_links":2,"total":5},
			"flows":[{"name":"intake","running":true,"last_run":null,"next_run":null}],
			"machines":[{"name":"alpha-pc","last_push":null,"conflict":"local","active_token":false,"held_files":1}],
			"store":{"files":3,"topics":1,"projects":1,"bytes":30,"always_loaded_bytes":10},
			"latest_changes":[]
		}`, rec.Body.String())
	})

	t.Run("upstream error is 502", func(t *testing.T) {
		assert.Equal(t, http.StatusBadGateway, overviewStatus(t, domain.Error(domain.ErrUpstream, "down")))
	})

	t.Run("not found error is 404", func(t *testing.T) {
		assert.Equal(t, http.StatusNotFound, overviewStatus(t, domain.Error(domain.ErrNotFound, "gone")))
	})

	t.Run("unknown error is 500", func(t *testing.T) {
		assert.Equal(t, http.StatusInternalServerError, overviewStatus(t, assert.AnError))
	})
}
