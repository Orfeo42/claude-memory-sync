package synthapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"testing"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/extractstore"
	"claude-memory-sync/internal/habits"
	"claude-memory-sync/internal/sessionextract"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const extractID = "0123456789abcdef0123456789abcdef"

func TestListExtracts(t *testing.T) {
	listingExtracts := func() *MockExtracts {
		return &MockExtracts{ListFunc: func(context.Context, extractstore.Query) (extractstore.Listing, error) {
			return extractstore.Listing{
				Sessions: []extractstore.Session{{ID: extractID, Machine: "alpha-pc", Project: "HOME-alpha-project"}},
				Total:    1,
				Projects: []extractstore.ProjectTotal{{Project: "HOME-alpha-project", Sessions: 1, Bytes: 10}},
				Machines: []string{"alpha-pc"},
			}, nil
		}}
	}

	t.Run("passes filters and paging to the store", func(t *testing.T) {
		extracts := listingExtracts()
		rec := do(t, New(Deps{Extracts: extracts}), http.MethodGet, "/api/extracts?machine=alpha-pc&project=HOME-alpha-project&offset=20&limit=10", "")

		require.Equal(t, http.StatusOK, rec.Code)
		require.Len(t, extracts.ListCalls(), 1)
		assert.Equal(t, extractstore.Query{Machine: "alpha-pc", Project: "HOME-alpha-project", Offset: 20, Limit: 10}, extracts.ListCalls()[0].Query)
		assert.Contains(t, rec.Body.String(), `"id":"`+extractID+`"`)
		assert.Contains(t, rec.Body.String(), `"total":1`)
		assert.Contains(t, rec.Body.String(), `"machines":["alpha-pc"]`)
	})

	t.Run("applies the default paging", func(t *testing.T) {
		extracts := listingExtracts()
		rec := do(t, New(Deps{Extracts: extracts}), http.MethodGet, "/api/extracts", "")

		require.Equal(t, http.StatusOK, rec.Code)
		require.Len(t, extracts.ListCalls(), 1)
		assert.Equal(t, extractstore.Query{Limit: 50}, extracts.ListCalls()[0].Query)
	})

	t.Run("returns the tool of each session", func(t *testing.T) {
		extracts := &MockExtracts{ListFunc: func(context.Context, extractstore.Query) (extractstore.Listing, error) {
			return extractstore.Listing{Sessions: []extractstore.Session{{ID: extractID, Tool: "claude"}}}, nil
		}}
		rec := do(t, New(Deps{Extracts: extracts}), http.MethodGet, "/api/extracts", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"tool":"claude"`)
	})

	t.Run("an empty listing has empty arrays", func(t *testing.T) {
		extracts := &MockExtracts{ListFunc: func(context.Context, extractstore.Query) (extractstore.Listing, error) {
			return extractstore.Listing{}, nil
		}}
		rec := do(t, New(Deps{Extracts: extracts}), http.MethodGet, "/api/extracts", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"sessions":[]`)
		assert.Contains(t, rec.Body.String(), `"projects":[]`)
		assert.Contains(t, rec.Body.String(), `"machines":[]`)
	})

	t.Run("a limit above the maximum is 422", func(t *testing.T) {
		rec := do(t, New(Deps{Extracts: &MockExtracts{}}), http.MethodGet, "/api/extracts?limit=201", "")
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})

	t.Run("a negative offset is 422", func(t *testing.T) {
		rec := do(t, New(Deps{Extracts: &MockExtracts{}}), http.MethodGet, "/api/extracts?offset=-1", "")
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})

	t.Run("a store error is 500 without details", func(t *testing.T) {
		extracts := &MockExtracts{ListFunc: func(context.Context, extractstore.Query) (extractstore.Listing, error) {
			return extractstore.Listing{}, domain.Error(errors.New("open /data/extracts: permission denied"), "read extracts failed", slog.String("dir", "/data/extracts"))
		}}
		rec := do(t, New(Deps{Extracts: extracts}), http.MethodGet, "/api/extracts", "")

		require.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.NotContains(t, rec.Body.String(), "/data/extracts")
	})
}

func TestGetExtract(t *testing.T) {
	t.Run("returns the session with its logs", func(t *testing.T) {
		extracts := &MockExtracts{GetFunc: func(context.Context, string) (extractstore.SessionDetail, error) {
			return extractstore.SessionDetail{Session: extractstore.Session{ID: extractID}, Logs: []extractstore.LogSummary{{Log: extractstore.MainLog, Entries: 3}}}, nil
		}}
		rec := do(t, New(Deps{Extracts: extracts}), http.MethodGet, "/api/extracts/"+extractID, "")

		require.Equal(t, http.StatusOK, rec.Code)
		require.Len(t, extracts.GetCalls(), 1)
		assert.Equal(t, extractID, extracts.GetCalls()[0].ID)
		assert.Contains(t, rec.Body.String(), `"logs":[{"log":"main"`)
	})

	t.Run("returns the tool of the session and its logs", func(t *testing.T) {
		extracts := &MockExtracts{GetFunc: func(context.Context, string) (extractstore.SessionDetail, error) {
			return extractstore.SessionDetail{Session: extractstore.Session{ID: extractID, Tool: "alpha-tool"}, Logs: []extractstore.LogSummary{{Log: extractstore.MainLog, Tool: "beta-tool"}}}, nil
		}}
		rec := do(t, New(Deps{Extracts: extracts}), http.MethodGet, "/api/extracts/"+extractID, "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"tool":"alpha-tool"`)
		assert.Contains(t, rec.Body.String(), `"tool":"beta-tool"`)
	})

	t.Run("a malformed id is 422", func(t *testing.T) {
		extracts := &MockExtracts{}
		rec := do(t, New(Deps{Extracts: extracts}), http.MethodGet, "/api/extracts/NOT-AN-ID", "")

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Empty(t, extracts.GetCalls())
	})

	t.Run("an unknown id is 404", func(t *testing.T) {
		extracts := &MockExtracts{GetFunc: func(context.Context, string) (extractstore.SessionDetail, error) {
			return extractstore.SessionDetail{}, domain.Error(domain.ErrNotFound, "no session")
		}}
		rec := do(t, New(Deps{Extracts: extracts}), http.MethodGet, "/api/extracts/"+extractID, "")
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})
}

func TestGetExtractEntries(t *testing.T) {
	pagingExtracts := func() *MockExtracts {
		return &MockExtracts{EntriesFunc: func(context.Context, string, string, int, int) (extractstore.EntryPage, error) {
			return extractstore.EntryPage{Total: 7}, nil
		}}
	}

	t.Run("reads the main log with the default paging", func(t *testing.T) {
		extracts := pagingExtracts()
		rec := do(t, New(Deps{Extracts: extracts}), http.MethodGet, "/api/extracts/"+extractID+"/entries", "")

		require.Equal(t, http.StatusOK, rec.Code)
		require.Len(t, extracts.EntriesCalls(), 1)
		call := extracts.EntriesCalls()[0]
		assert.Equal(t, extractID, call.ID)
		assert.Equal(t, extractstore.MainLog, call.Log)
		assert.Zero(t, call.Offset)
		assert.Equal(t, 100, call.Limit)
		assert.Contains(t, rec.Body.String(), `"entries":[]`)
		assert.Contains(t, rec.Body.String(), `"total":7`)
	})

	t.Run("passes the log and paging", func(t *testing.T) {
		extracts := pagingExtracts()
		rec := do(t, New(Deps{Extracts: extracts}), http.MethodGet, "/api/extracts/"+extractID+"/entries?log=agent-1&offset=100&limit=500", "")

		require.Equal(t, http.StatusOK, rec.Code)
		require.Len(t, extracts.EntriesCalls(), 1)
		call := extracts.EntriesCalls()[0]
		assert.Equal(t, "agent-1", call.Log)
		assert.Equal(t, 100, call.Offset)
		assert.Equal(t, 500, call.Limit)
	})

	t.Run("returns the entries of the store", func(t *testing.T) {
		extracts := &MockExtracts{EntriesFunc: func(context.Context, string, string, int, int) (extractstore.EntryPage, error) {
			return extractstore.EntryPage{Entries: []sessionextract.Entry{{}}, Total: 1}, nil
		}}
		rec := do(t, New(Deps{Extracts: extracts}), http.MethodGet, "/api/extracts/"+extractID+"/entries", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.NotContains(t, rec.Body.String(), `"entries":[]`)
	})

	t.Run("a limit above the maximum is 422", func(t *testing.T) {
		rec := do(t, New(Deps{Extracts: &MockExtracts{}}), http.MethodGet, "/api/extracts/"+extractID+"/entries?limit=501", "")
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})

	t.Run("an unknown id is 404", func(t *testing.T) {
		extracts := &MockExtracts{EntriesFunc: func(context.Context, string, string, int, int) (extractstore.EntryPage, error) {
			return extractstore.EntryPage{}, domain.Error(domain.ErrNotFound, "no session")
		}}
		rec := do(t, New(Deps{Extracts: extracts}), http.MethodGet, "/api/extracts/"+extractID+"/entries", "")
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})
}

func TestDeleteExtract(t *testing.T) {
	stored := func(order *[]string) *MockExtracts {
		return &MockExtracts{
			GetFunc: func(context.Context, string) (extractstore.SessionDetail, error) {
				return extractstore.SessionDetail{Session: extractstore.Session{ID: extractID, Machine: "alpha-pc", Project: "HOME-alpha-project", Session: "alpha-session"}}, nil
			},
			DeleteFunc: func(context.Context, string) error {
				*order = append(*order, "session")
				return nil
			},
		}
	}
	corrections := func(order *[]string) *MockHabits {
		return &MockHabits{DeleteSessionDataFunc: func(context.Context, habits.SessionScope) (int, error) {
			*order = append(*order, "corrections")
			return 2, nil
		}}
	}

	t.Run("deletes the corrections before and after the session and answers 204", func(t *testing.T) {
		var order []string
		extracts := stored(&order)
		found := corrections(&order)
		rec := do(t, New(Deps{Extracts: extracts, Habits: found}), http.MethodDelete, "/api/extracts/"+extractID, "")

		require.Equal(t, http.StatusNoContent, rec.Code)
		assert.Equal(t, []string{"corrections", "session", "corrections"}, order)
		require.Len(t, found.DeleteSessionDataCalls(), 2)
		assert.Equal(t, habits.SessionScope{Machine: "alpha-pc", Project: "HOME-alpha-project", Session: "alpha-session"}, found.DeleteSessionDataCalls()[0].Scope)
		assert.Equal(t, found.DeleteSessionDataCalls()[0].Scope, found.DeleteSessionDataCalls()[1].Scope)
		require.Len(t, extracts.DeleteCalls(), 1)
		assert.Equal(t, extractID, extracts.DeleteCalls()[0].ID)
	})

	t.Run("keeps the session when the corrections cannot be deleted", func(t *testing.T) {
		var order []string
		extracts := stored(&order)
		found := &MockHabits{DeleteSessionDataFunc: func(context.Context, habits.SessionScope) (int, error) {
			return 0, domain.Error(domain.ErrUpstream, "pipeline-api down")
		}}
		rec := do(t, New(Deps{Extracts: extracts, Habits: found}), http.MethodDelete, "/api/extracts/"+extractID, "")

		assert.Equal(t, http.StatusBadGateway, rec.Code)
		assert.Empty(t, extracts.DeleteCalls())
	})

	t.Run("an unknown id is 404 and deletes nothing", func(t *testing.T) {
		extracts := &MockExtracts{GetFunc: func(context.Context, string) (extractstore.SessionDetail, error) {
			return extractstore.SessionDetail{}, domain.Error(domain.ErrNotFound, "no session")
		}}
		found := &MockHabits{}
		rec := do(t, New(Deps{Extracts: extracts, Habits: found}), http.MethodDelete, "/api/extracts/"+extractID, "")

		assert.Equal(t, http.StatusNotFound, rec.Code)
		assert.Empty(t, found.DeleteSessionDataCalls())
		assert.Empty(t, extracts.DeleteCalls())
	})
}

func TestDeleteProjectExtracts(t *testing.T) {
	deletingCorrections := func() *MockHabits {
		return &MockHabits{DeleteSessionDataFunc: func(context.Context, habits.SessionScope) (int, error) { return 2, nil }}
	}

	t.Run("deletes the corrections before and after the sessions and returns the deleted count", func(t *testing.T) {
		var order []string
		extracts := &MockExtracts{DeleteProjectFunc: func(context.Context, string) (int, error) {
			order = append(order, "sessions")
			return 4, nil
		}}
		found := &MockHabits{DeleteSessionDataFunc: func(context.Context, habits.SessionScope) (int, error) {
			order = append(order, "corrections")
			return 2, nil
		}}
		rec := do(t, New(Deps{Extracts: extracts, Habits: found}), http.MethodPost, "/api/extracts/delete-project", `{"project":"HOME-alpha-project"}`)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, []string{"corrections", "sessions", "corrections"}, order)
		require.Len(t, found.DeleteSessionDataCalls(), 2)
		assert.Equal(t, habits.SessionScope{Project: "HOME-alpha-project"}, found.DeleteSessionDataCalls()[0].Scope)
		assert.Equal(t, habits.SessionScope{Project: "HOME-alpha-project"}, found.DeleteSessionDataCalls()[1].Scope)
		require.Len(t, extracts.DeleteProjectCalls(), 1)
		assert.Equal(t, "HOME-alpha-project", extracts.DeleteProjectCalls()[0].Project)
		assert.JSONEq(t, `{"deleted":4}`, rec.Body.String())
	})

	t.Run("keeps the sessions when the corrections cannot be deleted", func(t *testing.T) {
		extracts := &MockExtracts{}
		found := &MockHabits{DeleteSessionDataFunc: func(context.Context, habits.SessionScope) (int, error) {
			return 0, domain.Error(domain.ErrUpstream, "pipeline-api down")
		}}
		rec := do(t, New(Deps{Extracts: extracts, Habits: found}), http.MethodPost, "/api/extracts/delete-project", `{"project":"HOME-alpha-project"}`)

		assert.Equal(t, http.StatusBadGateway, rec.Code)
		assert.Empty(t, extracts.DeleteProjectCalls())
	})

	t.Run("an empty name is 422", func(t *testing.T) {
		extracts := &MockExtracts{}
		found := &MockHabits{}
		rec := do(t, New(Deps{Extracts: extracts, Habits: found}), http.MethodPost, "/api/extracts/delete-project", `{"project":""}`)

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Empty(t, found.DeleteSessionDataCalls())
		assert.Empty(t, extracts.DeleteProjectCalls())
	})

	t.Run("a store error is 500 without details", func(t *testing.T) {
		extracts := &MockExtracts{DeleteProjectFunc: func(context.Context, string) (int, error) {
			return 0, domain.Error(errors.New("remove /data/extracts: permission denied"), "delete extracts failed", slog.String("dir", "/data/extracts"))
		}}
		rec := do(t, New(Deps{Extracts: extracts, Habits: deletingCorrections()}), http.MethodPost, "/api/extracts/delete-project", `{"project":"HOME-alpha-project"}`)

		require.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.NotContains(t, rec.Body.String(), "/data/extracts")
	})
}
