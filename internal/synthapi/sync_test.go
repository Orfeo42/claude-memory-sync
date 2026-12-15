package synthapi

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/machines"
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

var (
	alphaPush = time.Date(2026, 11, 20, 9, 30, 0, 0, time.UTC)
	betaPush  = time.Date(2026, 11, 21, 9, 30, 0, 0, time.UTC)
)

func TestGetSyncMachines(t *testing.T) {
	t.Run("builds rules from the params and returns machines", func(t *testing.T) {
		status := &MockSyncStatus{MachinesFunc: func(_ context.Context, _ synclist.Rules) ([]syncstatus.Machine, error) {
			return []syncstatus.Machine{{
				ID:       "alpha-pc",
				LastPush: &alphaPush,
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
			}, {ID: "beta-laptop", LastPush: &betaPush, UnusedSample: []string{}}}, nil
		}}
		rec := do(t, New(Deps{Settings: syncParamsSettings(), Sync: status}), http.MethodGet, "/api/sync/machines", "")

		require.Equal(t, http.StatusOK, rec.Code)
		require.Len(t, status.MachinesCalls(), 1)
		assert.Equal(t, synclist.Rules{Include: []string{"global/skills", "projects/*/memory"}, Exclude: []string{"global/skills/.trash"}}, status.MachinesCalls()[0].Rules)
		assert.JSONEq(t, `{
			"server":{"include":["global/skills","projects/*/memory"],"exclude":["global/skills/.trash"]},
			"machines":[
				{"id":"alpha-pc","last_push":"2026-11-20T09:30:00Z","has_lists":true,"lists":{"conflict":"local","roots":[{"name":"claude","path":"~/.claude","kind":"claude","send":{"include":["skills"],"exclude":[]},"receive":{"include":[],"exclude":[]}}]},"sent":3,"unused":1,"unused_sample":["global/rules/x.md"],"access":null},
				{"id":"beta-laptop","last_push":"2026-11-21T09:30:00Z","has_lists":false,"sent":0,"unused":0,"unused_sample":[],"access":null}
			]}`, rec.Body.String())
	})

	t.Run("never pushed machine has null last push and its access", func(t *testing.T) {
		created := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
		status := &MockSyncStatus{MachinesFunc: func(_ context.Context, _ synclist.Rules) ([]syncstatus.Machine, error) {
			return []syncstatus.Machine{{ID: "alpha-pc", UnusedSample: []string{}, Access: &syncstatus.Access{ID: "9f0c", CreatedAt: created}}}, nil
		}}
		rec := do(t, New(Deps{Settings: syncParamsSettings(), Sync: status}), http.MethodGet, "/api/sync/machines", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"last_push":null`)
		assert.Contains(t, rec.Body.String(), `"access":{"id":"9f0c","created_at":"2026-12-01T08:00:00Z","rotated_at":null,"revoked_at":null}`)
		assert.NotContains(t, rec.Body.String(), "token")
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

func TestIssueMachineToken(t *testing.T) {
	created := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	issuingRegistry := func() *MockMachineRegistry {
		return &MockMachineRegistry{IssueFunc: func(_ context.Context, name string, _ time.Time) (machines.Issued, error) {
			return machines.Issued{Machine: machines.Machine{ID: "9f0c", Name: name, CreatedAt: created}, Token: "cms_test-token"}, nil
		}}
	}

	t.Run("returns the access and the token", func(t *testing.T) {
		registry := issuingRegistry()
		rec := do(t, New(Deps{Registry: registry}), http.MethodPost, "/api/sync/machines/token", `{"name":"alpha-pc"}`)

		require.Equal(t, http.StatusOK, rec.Code)
		require.Len(t, registry.IssueCalls(), 1)
		assert.Equal(t, "alpha-pc", registry.IssueCalls()[0].Name)
		assert.JSONEq(t, `{"access":{"id":"9f0c","created_at":"2026-12-01T08:00:00Z","rotated_at":null,"revoked_at":null},"token":"cms_test-token"}`, rec.Body.String())
	})

	t.Run("the list never contains the token", func(t *testing.T) {
		status := &MockSyncStatus{MachinesFunc: func(_ context.Context, _ synclist.Rules) ([]syncstatus.Machine, error) {
			access := syncstatus.AccessOf(machines.Machine{ID: "9f0c", CreatedAt: created})
			return []syncstatus.Machine{{ID: "alpha-pc", UnusedSample: []string{}, Access: &access}}, nil
		}}
		handler := New(Deps{Registry: issuingRegistry(), Settings: syncParamsSettings(), Sync: status})
		do(t, handler, http.MethodPost, "/api/sync/machines/token", `{"name":"alpha-pc"}`)

		rec := do(t, handler, http.MethodGet, "/api/sync/machines", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.NotContains(t, rec.Body.String(), "cms_test-token")
	})

	t.Run("invalid name is 422", func(t *testing.T) {
		registry := &MockMachineRegistry{IssueFunc: func(_ context.Context, _ string, _ time.Time) (machines.Issued, error) {
			return machines.Issued{}, domain.Error(domain.ErrValidation, "invalid machine name")
		}}
		rec := do(t, New(Deps{Registry: registry}), http.MethodPost, "/api/sync/machines/token", `{"name":"bad name"}`)

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})

	t.Run("empty name is 422 without reaching the registry", func(t *testing.T) {
		registry := issuingRegistry()
		rec := do(t, New(Deps{Registry: registry}), http.MethodPost, "/api/sync/machines/token", `{"name":""}`)

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Empty(t, registry.IssueCalls())
	})

	t.Run("the token is never logged", func(t *testing.T) {
		var logs bytes.Buffer
		previous := slog.Default()
		slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
		t.Cleanup(func() { slog.SetDefault(previous) })

		handler := New(Deps{Registry: issuingRegistry()})
		do(t, handler, http.MethodPost, "/api/sync/machines/token", `{"name":"alpha-pc"}`)
		failing := &MockMachineRegistry{IssueFunc: func(_ context.Context, _ string, _ time.Time) (machines.Issued, error) {
			return machines.Issued{Token: "cms_test-token"}, assert.AnError
		}}
		do(t, New(Deps{Registry: failing}), http.MethodPost, "/api/sync/machines/token", `{"name":"alpha-pc"}`)

		assert.NotContains(t, logs.String(), "cms_test-token")
	})
}

func TestRevokeMachineAccess(t *testing.T) {
	t.Run("revokes by id", func(t *testing.T) {
		registry := &MockMachineRegistry{RevokeFunc: func(_ context.Context, _ string, _ time.Time) error { return nil }}
		rec := do(t, New(Deps{Registry: registry}), http.MethodDelete, "/api/sync/machines/access/9f0c", "")

		require.Equal(t, http.StatusNoContent, rec.Code)
		require.Len(t, registry.RevokeCalls(), 1)
		assert.Equal(t, "9f0c", registry.RevokeCalls()[0].ID)
	})

	t.Run("unknown id is 404", func(t *testing.T) {
		registry := &MockMachineRegistry{RevokeFunc: func(_ context.Context, _ string, _ time.Time) error {
			return domain.Error(domain.ErrNotFound, "machine not found")
		}}
		rec := do(t, New(Deps{Registry: registry}), http.MethodDelete, "/api/sync/machines/access/nope", "")

		assert.Equal(t, http.StatusNotFound, rec.Code)
	})
}
