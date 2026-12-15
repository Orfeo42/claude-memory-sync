package synthapi

import (
	"context"
	"net/http"
	"testing"
	"time"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/synclist"
	"claude-memory-sync/internal/syncstatus"
	"claude-memory-sync/internal/synthsettings"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func syncParamsSettings() *MockSettings {
	return &MockSettings{ParamsFunc: func(_ context.Context) ([]synthsettings.Param, error) {
		return []synthsettings.Param{
			{Key: "synth_model", Value: "sonnet"},
			{Key: "sync_include", Value: "global/skills\n# note\n\nprojects/*/memory\n"},
			{Key: "sync_exclude", Value: "global/skills/.trash"},
		}, nil
	}}
}

func TestGetSyncMachines(t *testing.T) {
	t.Run("builds rules from the params and returns machines", func(t *testing.T) {
		status := &MockSyncStatus{MachinesFunc: func(_ context.Context, _ synclist.Rules) ([]syncstatus.Machine, error) {
			return []syncstatus.Machine{{
				ID:       "alpha-pc",
				LastPush: time.Date(2026, 11, 20, 9, 30, 0, 0, time.UTC),
				HasLists: true,
				Lists: &syncstatus.Lists{Conflict: "local", Roots: []syncstatus.Root{{
					Name:    "claude",
					Path:    "~/.claude",
					Kind:    "claude",
					Send:    syncstatus.Patterns{Include: []string{"skills"}, Exclude: []string{}},
					Receive: syncstatus.Patterns{Include: []string{}, Exclude: []string{}},
				}}},
				Sent:         3,
				Unused:       1,
				UnusedSample: []string{"global/rules/x.md"},
			}, {ID: "beta-laptop", LastPush: time.Date(2026, 11, 21, 9, 30, 0, 0, time.UTC), UnusedSample: []string{}}}, nil
		}}
		rec := do(t, New(Deps{Settings: syncParamsSettings(), Sync: status}), http.MethodGet, "/api/sync/machines", "")

		require.Equal(t, http.StatusOK, rec.Code)
		require.Len(t, status.MachinesCalls(), 1)
		assert.Equal(t, synclist.Rules{Include: []string{"global/skills", "projects/*/memory"}, Exclude: []string{"global/skills/.trash"}}, status.MachinesCalls()[0].Rules)
		assert.JSONEq(t, `{
			"server":{"include":["global/skills","projects/*/memory"],"exclude":["global/skills/.trash"]},
			"machines":[
				{"id":"alpha-pc","last_push":"2026-11-20T09:30:00Z","has_lists":true,"lists":{"conflict":"local","roots":[{"name":"claude","path":"~/.claude","kind":"claude","send":{"include":["skills"],"exclude":[]},"receive":{"include":[],"exclude":[]}}]},"sent":3,"unused":1,"unused_sample":["global/rules/x.md"]},
				{"id":"beta-laptop","last_push":"2026-11-21T09:30:00Z","has_lists":false,"sent":0,"unused":0,"unused_sample":[]}
			]}`, rec.Body.String())
	})

	t.Run("no machines is an empty array", func(t *testing.T) {
		status := &MockSyncStatus{MachinesFunc: func(_ context.Context, _ synclist.Rules) ([]syncstatus.Machine, error) { return nil, nil }}
		rec := do(t, New(Deps{Settings: syncParamsSettings(), Sync: status}), http.MethodGet, "/api/sync/machines", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"machines":[]`)
	})

	t.Run("params error is 502 when upstream", func(t *testing.T) {
		st := &MockSettings{ParamsFunc: func(_ context.Context) ([]synthsettings.Param, error) {
			return nil, domain.Error(domain.ErrUpstream, "down")
		}}
		rec := do(t, New(Deps{Settings: st, Sync: &MockSyncStatus{}}), http.MethodGet, "/api/sync/machines", "")
		assert.Equal(t, http.StatusBadGateway, rec.Code)
	})

	t.Run("machines error is 500", func(t *testing.T) {
		status := &MockSyncStatus{MachinesFunc: func(_ context.Context, _ synclist.Rules) ([]syncstatus.Machine, error) {
			return nil, assert.AnError
		}}
		rec := do(t, New(Deps{Settings: syncParamsSettings(), Sync: status}), http.MethodGet, "/api/sync/machines", "")
		assert.Equal(t, http.StatusInternalServerError, rec.Code)
	})
}
