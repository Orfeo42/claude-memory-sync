package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/habits"
	"claude-memory-sync/internal/habits/httpapi"
	"claude-memory-sync/internal/pipeline"
	pipelineapi "claude-memory-sync/internal/pipeline/httpapi"
)

const (
	writerToken   = "writer-token"
	adminToken    = "admin-token"
	missingCaseID = "00000000-0000-0000-0000-000000000000"
	caseBody      = `{"machine":"m","project":"p","session":"s","at":"2026-01-01T10:00:00Z","asked":"","did":"","said":"","user":"stop","afterward":"","habit_id":null,"second_habit_id":null,"verdict":"counted"}`
)

func newHandler(repo *habits.MockRepository) http.Handler {
	return pipelineapi.New(context.Background(), pipeline.NewService(&pipeline.MockRepository{}), writerToken, adminToken,
		httpapi.Register(habits.NewService(repo)))
}

func do(t *testing.T, h http.Handler, method, path, token, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func emptyRepo() *habits.MockRepository {
	return &habits.MockRepository{
		ListHabitsFunc: func(_ context.Context) ([]habits.Habit, error) { return nil, nil },
		ListCasesFunc:  func(_ context.Context, _ habits.CaseFilter) ([]habits.Case, error) { return nil, nil },
		ListWeeksFunc:  func(_ context.Context, _ int) ([]habits.Week, error) { return nil, nil },
		AddCasesFunc:   func(_ context.Context, cases []habits.NewCase) (int, error) { return len(cases), nil },
		StoreSessionDaysFunc: func(_ context.Context, days []habits.SessionDay) (int, error) {
			return len(days), nil
		},
	}
}

func TestAuth(t *testing.T) {
	h := newHandler(emptyRepo())

	t.Run("no token is 401", func(t *testing.T) {
		assert.Equal(t, http.StatusUnauthorized, do(t, h, http.MethodGet, "/v1/habits", "", "").Code)
	})

	t.Run("writer token is accepted", func(t *testing.T) {
		assert.Equal(t, http.StatusOK, do(t, h, http.MethodGet, "/v1/habits", writerToken, "").Code)
	})
}

func TestLists(t *testing.T) {
	h := newHandler(emptyRepo())

	t.Run("no habits is an empty array", func(t *testing.T) {
		rec := do(t, h, http.MethodGet, "/v1/habits", writerToken, "")
		assert.Contains(t, rec.Body.String(), `"habits":[]`)
	})

	t.Run("no cases is an empty array", func(t *testing.T) {
		rec := do(t, h, http.MethodGet, "/v1/habit-cases", writerToken, "")
		assert.Contains(t, rec.Body.String(), `"cases":[]`)
	})

	t.Run("no weeks is an empty array", func(t *testing.T) {
		rec := do(t, h, http.MethodGet, "/v1/habit-weeks", writerToken, "")
		assert.Contains(t, rec.Body.String(), `"weeks":[]`)
	})

	t.Run("missing rates are null", func(t *testing.T) {
		repo := &habits.MockRepository{ListWeeksFunc: func(_ context.Context, _ int) ([]habits.Week, error) {
			return []habits.Week{{Start: "2026-01-05", Habits: []habits.HabitCount{{HabitID: "overbuilds"}}}}, nil
		}}

		rec := do(t, newHandler(repo), http.MethodGet, "/v1/habit-weeks", writerToken, "")
		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"commands_with_errors_per_100":null`)
		assert.Contains(t, rec.Body.String(), `"without_habit_per_100_messages":null`)
		assert.Contains(t, rec.Body.String(), `"per_100_messages":null`)
	})

	t.Run("case filters reach the repository", func(t *testing.T) {
		repo := emptyRepo()

		rec := do(t, newHandler(repo), http.MethodGet,
			"/v1/habit-cases?habit_id=overbuilds&no_habit=true&verdict=counted&before=2026-01-02T00:00:00Z&before_id="+missingCaseID+"&limit=5", writerToken, "")
		require.Equal(t, http.StatusOK, rec.Code)
		habit := "overbuilds"
		before := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
		assert.Equal(t, habits.CaseFilter{HabitID: &habit, NoHabit: true, Verdict: habits.VerdictCounted, Before: &habits.CaseCursor{At: before, ID: missingCaseID}, Limit: 5},
			repo.ListCasesCalls()[0].Filter)
	})

	t.Run("before without before_id is rejected", func(t *testing.T) {
		repo := emptyRepo()

		rec := do(t, newHandler(repo), http.MethodGet, "/v1/habit-cases?before=2026-01-02T00:00:00Z", writerToken, "")
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Empty(t, repo.ListCasesCalls())
	})

	t.Run("before_id without before is rejected", func(t *testing.T) {
		repo := emptyRepo()

		rec := do(t, newHandler(repo), http.MethodGet, "/v1/habit-cases?before_id="+missingCaseID, writerToken, "")
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Empty(t, repo.ListCasesCalls())
	})

	t.Run("malformed before_id is rejected", func(t *testing.T) {
		rec := do(t, h, http.MethodGet, "/v1/habit-cases?before=2026-01-02T00:00:00Z&before_id=nope", writerToken, "")
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})

	t.Run("limit above 500 is rejected", func(t *testing.T) {
		rec := do(t, h, http.MethodGet, "/v1/habit-cases?limit=501", writerToken, "")
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})

	t.Run("weeks above 52 are rejected", func(t *testing.T) {
		rec := do(t, h, http.MethodGet, "/v1/habit-weeks?weeks=53", writerToken, "")
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})
}

func TestCaseTotals(t *testing.T) {
	t.Run("answers the totals", func(t *testing.T) {
		repo := &habits.MockRepository{CaseTotalsFunc: func(_ context.Context) (habits.CaseTotals, error) {
			return habits.CaseTotals{Habits: []habits.HabitTotal{{HabitID: "overbuilds", Cases: 3}}, WithoutHabit: 2}, nil
		}}

		rec := do(t, newHandler(repo), http.MethodGet, "/v1/habit-cases/totals", writerToken, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"habits":[{"habit_id":"overbuilds","cases":3}]`)
		assert.Contains(t, rec.Body.String(), `"without_habit":2`)
	})

	t.Run("no habits is an empty array", func(t *testing.T) {
		repo := &habits.MockRepository{CaseTotalsFunc: func(_ context.Context) (habits.CaseTotals, error) {
			return habits.CaseTotals{}, nil
		}}

		rec := do(t, newHandler(repo), http.MethodGet, "/v1/habit-cases/totals", writerToken, "")
		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"habits":[]`)
	})

	t.Run("no token is 401", func(t *testing.T) {
		rec := do(t, newHandler(&habits.MockRepository{}), http.MethodGet, "/v1/habit-cases/totals", "", "")
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})
}

func TestWrites(t *testing.T) {
	t.Run("adds cases with null habits", func(t *testing.T) {
		rec := do(t, newHandler(emptyRepo()), http.MethodPost, "/v1/habit-cases", writerToken, `{"cases":[`+caseBody+`]}`)
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"created":1`)
	})

	t.Run("accepts a batch above one megabyte", func(t *testing.T) {
		large := strings.Replace(caseBody, `"asked":""`, `"asked":"`+strings.Repeat("a", 8000)+`"`, 1)
		body := `{"cases":[` + strings.Repeat(large+",", 199) + large + `]}`

		rec := do(t, newHandler(emptyRepo()), http.MethodPost, "/v1/habit-cases", writerToken, body)
		assert.Equal(t, http.StatusCreated, rec.Code)
	})

	t.Run("accepts a user text of two million characters", func(t *testing.T) {
		repo := emptyRepo()
		text := strings.Repeat("a", 2_000_000)
		body := `{"cases":[` + strings.Replace(caseBody, `"user":"stop"`, `"user":"`+text+`"`, 1) + `]}`

		rec := do(t, newHandler(repo), http.MethodPost, "/v1/habit-cases", writerToken, body)
		require.Equal(t, http.StatusCreated, rec.Code)
		assert.Len(t, repo.AddCasesCalls()[0].Cases[0].User, len(text))
	})

	t.Run("no cases are rejected", func(t *testing.T) {
		rec := do(t, newHandler(emptyRepo()), http.MethodPost, "/v1/habit-cases", writerToken, `{"cases":[]}`)
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})

	t.Run("stores session days", func(t *testing.T) {
		body := `{"days":[{"machine":"m","project":"p","session":"s","day":"2026-01-01","messages":1,"commands":0,"commands_with_errors":0}]}`

		rec := do(t, newHandler(emptyRepo()), http.MethodPut, "/v1/session-days", writerToken, body)
		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"stored":1`)
	})

	t.Run("deletes session data", func(t *testing.T) {
		repo := &habits.MockRepository{DeleteSessionDataFunc: func(_ context.Context, _ []habits.SessionScope) (int, error) {
			return 2, nil
		}}

		rec := do(t, newHandler(repo), http.MethodPost, "/v1/habit-cases/delete", adminToken, `{"scopes":[{"machine":"","project":"p","session":""}]}`)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"deleted":2`)
		assert.Equal(t, []habits.SessionScope{{Project: "p"}}, repo.DeleteSessionDataCalls()[0].Scopes)
	})

	t.Run("no scopes are rejected", func(t *testing.T) {
		repo := &habits.MockRepository{}

		rec := do(t, newHandler(repo), http.MethodPost, "/v1/habit-cases/delete", adminToken, `{"scopes":[]}`)
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Empty(t, repo.DeleteSessionDataCalls())
	})

	t.Run("updates a habit", func(t *testing.T) {
		repo := &habits.MockRepository{UpdateHabitFunc: func(_ context.Context, id string, text habits.HabitText) (habits.Habit, error) {
			return habits.Habit{ID: id, Name: text.Name, Signs: text.Signs, NotThis: text.NotThis}, nil
		}}

		rec := do(t, newHandler(repo), http.MethodPut, "/v1/habits/overbuilds", adminToken, `{"name":"n","definition":"d","instead":"","signs":["a"],"not_this":[]}`)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var got habits.Habit
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
		assert.Equal(t, "n", got.Name)
	})

	t.Run("unknown case is 404", func(t *testing.T) {
		repo := &habits.MockRepository{DecideCaseFunc: func(_ context.Context, _ string, _ habits.Decision) (habits.Case, error) {
			return habits.Case{}, domain.ErrNotFound
		}}

		rec := do(t, newHandler(repo), http.MethodPost, "/v1/habit-cases/x/decision", adminToken, `{"habit_id":null,"verdict":"counted"}`)
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})
}

func TestDeleteCase(t *testing.T) {
	t.Run("deletes the case", func(t *testing.T) {
		repo := &habits.MockRepository{DeleteCaseFunc: func(_ context.Context, _ string) error { return nil }}

		rec := do(t, newHandler(repo), http.MethodDelete, "/v1/habit-cases/"+missingCaseID, adminToken, "")
		require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
		assert.Equal(t, missingCaseID, repo.DeleteCaseCalls()[0].ID)
	})

	t.Run("unknown case is 404", func(t *testing.T) {
		repo := &habits.MockRepository{DeleteCaseFunc: func(_ context.Context, _ string) error { return domain.ErrNotFound }}

		rec := do(t, newHandler(repo), http.MethodDelete, "/v1/habit-cases/"+missingCaseID, adminToken, "")
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})
}

func TestAdminRoutes(t *testing.T) {
	t.Run("writer cannot delete a case", func(t *testing.T) {
		repo := &habits.MockRepository{}

		rec := do(t, newHandler(repo), http.MethodDelete, "/v1/habit-cases/"+missingCaseID, writerToken, "")
		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.Empty(t, repo.DeleteCaseCalls())
	})

	t.Run("writer cannot update a habit", func(t *testing.T) {
		repo := &habits.MockRepository{}

		rec := do(t, newHandler(repo), http.MethodPut, "/v1/habits/overbuilds", writerToken, `{"name":"n","definition":"d","instead":"","signs":["a"],"not_this":[]}`)
		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.Empty(t, repo.UpdateHabitCalls())
	})

	t.Run("writer cannot decide a case", func(t *testing.T) {
		repo := &habits.MockRepository{}

		rec := do(t, newHandler(repo), http.MethodPost, "/v1/habit-cases/x/decision", writerToken, `{"habit_id":null,"verdict":"counted"}`)
		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.Empty(t, repo.DecideCaseCalls())
	})

	t.Run("writer cannot delete session data", func(t *testing.T) {
		repo := &habits.MockRepository{}

		rec := do(t, newHandler(repo), http.MethodPost, "/v1/habit-cases/delete", writerToken, `{"scopes":[{"machine":"","project":"p","session":""}]}`)
		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.Empty(t, repo.DeleteSessionDataCalls())
	})
}

func TestSuggestionRoutes(t *testing.T) {
	suggestionRepo := func() *habits.MockRepository {
		return &habits.MockRepository{
			ListHabitsFunc: func(_ context.Context) ([]habits.Habit, error) { return nil, nil },
			ReviewStateFunc: func(_ context.Context) (habits.ReviewState, error) {
				return habits.ReviewState{Now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}, nil
			},
			AddReviewFunc:       func(_ context.Context, _ habits.Review) ([]habits.Suggestion, error) { return nil, nil },
			ListSuggestionsFunc: func(_ context.Context, _ habits.SuggestionStatus) ([]habits.Suggestion, error) { return nil, nil },
			GetSuggestionFunc: func(_ context.Context, id string) (habits.Suggestion, error) {
				return habits.Suggestion{ID: id}, nil
			},
			SuggestionCasesFunc: func(_ context.Context, _ string) ([]habits.Case, error) { return nil, nil },
			DecideSuggestionFunc: func(_ context.Context, id string, _ habits.SuggestionDecision) (habits.Suggestion, error) {
				return habits.Suggestion{ID: id}, nil
			},
		}
	}

	t.Run("state has a null last time", func(t *testing.T) {
		rec := do(t, newHandler(suggestionRepo()), http.MethodGet, "/v1/habit-reviews/state", writerToken, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"last_until":null`)
	})

	t.Run("writer adds a review", func(t *testing.T) {
		repo := suggestionRepo()
		body := `{"until":"2026-01-01T00:00:00Z","suggestions":[{"kind":"new","habit_id":null,"name":"n","definition":"d","instead":"","signs":[],"not_this":[],"reason":"","case_ids":["c"],"runs_found":1}]}`

		rec := do(t, newHandler(repo), http.MethodPost, "/v1/habit-reviews", writerToken, body)
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"suggestions":[]`)
		assert.Equal(t, "n", repo.AddReviewCalls()[0].Review.Suggestions[0].Name)
	})

	t.Run("status filter reaches the repository", func(t *testing.T) {
		repo := suggestionRepo()

		rec := do(t, newHandler(repo), http.MethodGet, "/v1/habit-suggestions?status=pending", writerToken, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Equal(t, habits.SuggestionPending, repo.ListSuggestionsCalls()[0].Status)
	})

	t.Run("unknown status is rejected", func(t *testing.T) {
		rec := do(t, newHandler(suggestionRepo()), http.MethodGet, "/v1/habit-suggestions?status=other", writerToken, "")
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})

	t.Run("gets a suggestion", func(t *testing.T) {
		rec := do(t, newHandler(suggestionRepo()), http.MethodGet, "/v1/habit-suggestions/s1", writerToken, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"id":"s1"`)
	})

	t.Run("lists its cases", func(t *testing.T) {
		rec := do(t, newHandler(suggestionRepo()), http.MethodGet, "/v1/habit-suggestions/s1/cases", writerToken, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"cases":[]`)
	})

	t.Run("admin decides without text", func(t *testing.T) {
		repo := suggestionRepo()

		rec := do(t, newHandler(repo), http.MethodPost, "/v1/habit-suggestions/s1/decide", adminToken, `{"approve":true,"reason":""}`)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Nil(t, repo.DecideSuggestionCalls()[0].Decision.Text)
	})

	t.Run("a null text is accepted", func(t *testing.T) {
		rec := do(t, newHandler(suggestionRepo()), http.MethodPost, "/v1/habit-suggestions/s1/decide", adminToken, `{"approve":false,"text":null,"reason":"no"}`)
		assert.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	})

	t.Run("writer cannot decide", func(t *testing.T) {
		repo := suggestionRepo()

		rec := do(t, newHandler(repo), http.MethodPost, "/v1/habit-suggestions/s1/decide", writerToken, `{"approve":true,"reason":""}`)
		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.Empty(t, repo.DecideSuggestionCalls())
	})

	t.Run("no token cannot decide", func(t *testing.T) {
		rec := do(t, newHandler(suggestionRepo()), http.MethodPost, "/v1/habit-suggestions/s1/decide", "", `{"approve":true,"reason":""}`)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	t.Run("changed bounds reach the repository", func(t *testing.T) {
		repo := emptyRepo()

		rec := do(t, newHandler(repo), http.MethodGet, "/v1/habit-cases?changed_after=2026-01-01T00:00:00Z&changed_until=2026-01-02T00:00:00Z", writerToken, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		filter := repo.ListCasesCalls()[0].Filter
		require.NotNil(t, filter.ChangedAfter)
		require.NotNil(t, filter.ChangedUntil)
		assert.True(t, filter.ChangedAfter.Equal(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)))
		assert.True(t, filter.ChangedUntil.Equal(time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)))
		assert.Empty(t, filter.Verdict)
	})
}
