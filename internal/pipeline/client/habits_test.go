package client

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/habits"
)

func TestListHabits(t *testing.T) {
	t.Run("decodes habits", func(t *testing.T) {
		c, rec := fakeServer(t, http.StatusOK, `{"habits":[{"id":"overbuilds"}]}`)

		got, err := c.ListHabits(t.Context())
		require.NoError(t, err)
		assert.Equal(t, "overbuilds", got[0].ID)
		assert.Equal(t, "/v1/habits", rec.path)
	})

	t.Run("null becomes empty", func(t *testing.T) {
		c, _ := fakeServer(t, http.StatusOK, `{"habits":null}`)

		got, err := c.ListHabits(t.Context())
		require.NoError(t, err)
		assert.Equal(t, []habits.Habit{}, got)
	})
}

func TestUpdateHabit(t *testing.T) {
	t.Run("puts the text", func(t *testing.T) {
		c, rec := fakeServer(t, http.StatusOK, `{"id":"overbuilds","name":"n"}`)

		got, err := c.UpdateHabit(t.Context(), "overbuilds", habits.HabitText{Name: "n"})
		require.NoError(t, err)
		assert.Equal(t, "n", got.Name)
		assert.Equal(t, http.MethodPut, rec.method)
		assert.Equal(t, "/v1/habits/overbuilds", rec.path)
		assert.Equal(t, "n", rec.body["name"])
	})

	t.Run("404 maps to not found", func(t *testing.T) {
		c, _ := fakeServer(t, http.StatusNotFound, `{"detail":"habit not found"}`)

		_, err := c.UpdateHabit(t.Context(), "nope", habits.HabitText{})
		require.ErrorIs(t, err, domain.ErrNotFound)
	})
}

func TestAddCases(t *testing.T) {
	t.Run("posts cases and returns the count", func(t *testing.T) {
		c, rec := fakeServer(t, http.StatusCreated, `{"created":1}`)

		got, err := c.AddCases(t.Context(), []habits.NewCase{{Moment: habits.Moment{User: "u"}}})
		require.NoError(t, err)
		assert.Equal(t, 1, got)
		assert.Equal(t, "/v1/habit-cases", rec.path)
		assert.Len(t, rec.body["cases"], 1)
	})
}

func TestListCases(t *testing.T) {
	t.Run("sends every filter", func(t *testing.T) {
		c, rec := fakeServer(t, http.StatusOK, `{"cases":null}`)
		habit := "overbuilds"
		before := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)

		got, err := c.ListCases(t.Context(), habits.CaseFilter{HabitID: &habit, NoHabit: true, Verdict: habits.VerdictCounted, Before: &habits.CaseCursor{At: before, ID: "c1"}, Limit: 5})
		require.NoError(t, err)
		assert.Equal(t, []habits.Case{}, got)
		assert.Equal(t, "before=2026-01-02T00%3A00%3A00Z&before_id=c1&habit_id=overbuilds&limit=5&no_habit=true&verdict=counted", rec.query)
	})
}

func TestDecideCase(t *testing.T) {
	t.Run("posts the decision", func(t *testing.T) {
		c, rec := fakeServer(t, http.StatusOK, `{"id":"c1","verdict":"not_correction"}`)

		got, err := c.DecideCase(t.Context(), "c1", habits.Decision{Verdict: habits.VerdictNotCorrection})
		require.NoError(t, err)
		assert.Equal(t, habits.VerdictNotCorrection, got.Verdict)
		assert.Equal(t, "/v1/habit-cases/c1/decision", rec.path)
		assert.Equal(t, "not_correction", rec.body["verdict"])
	})
}

func TestStoreSessionDays(t *testing.T) {
	t.Run("puts days and returns the count", func(t *testing.T) {
		c, rec := fakeServer(t, http.StatusOK, `{"stored":1}`)

		got, err := c.StoreSessionDays(t.Context(), []habits.SessionDay{{Day: "2026-01-01"}})
		require.NoError(t, err)
		assert.Equal(t, 1, got)
		assert.Equal(t, http.MethodPut, rec.method)
		assert.Equal(t, "/v1/session-days", rec.path)
	})
}

func TestDeleteSessionData(t *testing.T) {
	t.Run("posts the scope and returns the count", func(t *testing.T) {
		c, rec := fakeServer(t, http.StatusOK, `{"deleted":3}`)

		got, err := c.DeleteSessionData(t.Context(), []habits.SessionScope{{Machine: "m1", Project: "p", Session: "s1"}, {Project: "q"}})
		require.NoError(t, err)
		assert.Equal(t, 3, got)
		assert.Equal(t, http.MethodPost, rec.method)
		assert.Equal(t, "/v1/habit-cases/delete", rec.path)
		assert.Equal(t, map[string]any{"scopes": []any{
			map[string]any{"machine": "m1", "project": "p", "session": "s1"},
			map[string]any{"machine": "", "project": "q", "session": ""},
		}}, rec.body)
	})

	t.Run("rejection is returned", func(t *testing.T) {
		c, _ := fakeServer(t, http.StatusBadRequest, `{"detail":"project is required"}`)

		_, err := c.DeleteSessionData(t.Context(), []habits.SessionScope{{}})
		require.Error(t, err)
	})
}

func TestListWeeks(t *testing.T) {
	t.Run("sends the number of weeks", func(t *testing.T) {
		c, rec := fakeServer(t, http.StatusOK, `{"weeks":[{"start":"2026-01-05"}]}`)

		got, err := c.ListWeeks(t.Context(), 4)
		require.NoError(t, err)
		assert.Equal(t, "2026-01-05", got[0].Start)
		assert.Equal(t, "weeks=4", rec.query)
	})
}

func TestDeleteCase(t *testing.T) {
	t.Run("deletes the case", func(t *testing.T) {
		c, rec := fakeServer(t, http.StatusNoContent, "")

		require.NoError(t, c.DeleteCase(t.Context(), "c1"))
		assert.Equal(t, http.MethodDelete, rec.method)
		assert.Equal(t, "/v1/habit-cases/c1", rec.path)
	})

	t.Run("404 maps to not found", func(t *testing.T) {
		c, _ := fakeServer(t, http.StatusNotFound, `{"detail":"habit case not found"}`)

		require.ErrorIs(t, c.DeleteCase(t.Context(), "nope"), domain.ErrNotFound)
	})
}

func TestHabitReviewState(t *testing.T) {
	t.Run("decodes the state", func(t *testing.T) {
		c, rec := fakeServer(t, http.StatusOK, `{"last_until":null,"now":"2026-01-01T00:00:00Z"}`)

		got, err := c.HabitReviewState(t.Context())
		require.NoError(t, err)
		assert.Nil(t, got.LastUntil)
		assert.Equal(t, 2026, got.Now.Year())
		assert.Equal(t, "/v1/habit-reviews/state", rec.path)
	})
}

func TestAddHabitReview(t *testing.T) {
	t.Run("posts the review", func(t *testing.T) {
		c, rec := fakeServer(t, http.StatusCreated, `{"suggestions":null}`)

		got, err := c.AddHabitReview(t.Context(), habits.Review{Suggestions: []habits.NewSuggestion{{Kind: habits.SuggestionNew}}})
		require.NoError(t, err)
		assert.Equal(t, []habits.Suggestion{}, got)
		assert.Equal(t, http.MethodPost, rec.method)
		assert.Equal(t, "/v1/habit-reviews", rec.path)
		assert.Len(t, rec.body["suggestions"], 1)
	})
}

func TestListHabitSuggestions(t *testing.T) {
	t.Run("sends the status", func(t *testing.T) {
		c, rec := fakeServer(t, http.StatusOK, `{"suggestions":[{"id":"s1","name":"n"}]}`)

		got, err := c.ListHabitSuggestions(t.Context(), habits.SuggestionPending)
		require.NoError(t, err)
		assert.Equal(t, "n", got[0].Name)
		assert.Equal(t, "status=pending", rec.query)
	})

	t.Run("no status sends no query", func(t *testing.T) {
		c, rec := fakeServer(t, http.StatusOK, `{"suggestions":null}`)

		got, err := c.ListHabitSuggestions(t.Context(), "")
		require.NoError(t, err)
		assert.Equal(t, []habits.Suggestion{}, got)
		assert.Empty(t, rec.query)
	})
}

func TestGetHabitSuggestion(t *testing.T) {
	t.Run("gets by id", func(t *testing.T) {
		c, rec := fakeServer(t, http.StatusOK, `{"id":"s1"}`)

		got, err := c.GetHabitSuggestion(t.Context(), "s1")
		require.NoError(t, err)
		assert.Equal(t, "s1", got.ID)
		assert.Equal(t, "/v1/habit-suggestions/s1", rec.path)
	})

	t.Run("404 maps to not found", func(t *testing.T) {
		c, _ := fakeServer(t, http.StatusNotFound, `{"detail":"not found"}`)

		_, err := c.GetHabitSuggestion(t.Context(), "s1")
		require.ErrorIs(t, err, domain.ErrNotFound)
	})
}

func TestListHabitSuggestionCases(t *testing.T) {
	t.Run("gets the cases", func(t *testing.T) {
		c, rec := fakeServer(t, http.StatusOK, `{"cases":null}`)

		got, err := c.ListHabitSuggestionCases(t.Context(), "s1")
		require.NoError(t, err)
		assert.Equal(t, []habits.Case{}, got)
		assert.Equal(t, "/v1/habit-suggestions/s1/cases", rec.path)
	})
}

func TestDecideHabitSuggestion(t *testing.T) {
	t.Run("posts the decision", func(t *testing.T) {
		c, rec := fakeServer(t, http.StatusOK, `{"id":"s1","status":"approved"}`)

		got, err := c.DecideHabitSuggestion(t.Context(), "s1", habits.SuggestionDecision{Approve: true})
		require.NoError(t, err)
		assert.Equal(t, habits.SuggestionApproved, got.Status)
		assert.Equal(t, "/v1/habit-suggestions/s1/decide", rec.path)
		assert.Equal(t, true, rec.body["approve"])
	})

	t.Run("409 maps to conflict", func(t *testing.T) {
		c, _ := fakeServer(t, http.StatusConflict, `{"detail":"decided"}`)

		_, err := c.DecideHabitSuggestion(t.Context(), "s1", habits.SuggestionDecision{})
		require.ErrorIs(t, err, domain.ErrConflict)
	})
}

func TestListChangedCases(t *testing.T) {
	t.Run("sends the bounds", func(t *testing.T) {
		c, rec := fakeServer(t, http.StatusOK, `{"cases":[]}`)
		from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		until := from.AddDate(0, 0, 1)

		_, err := c.ListCases(t.Context(), habits.CaseFilter{ChangedAfter: &from, ChangedUntil: &until})
		require.NoError(t, err)
		assert.Equal(t, "changed_after=2026-01-01T00%3A00%3A00Z&changed_until=2026-01-02T00%3A00%3A00Z", rec.query)
	})
}

func TestHabitCaseTotals(t *testing.T) {
	t.Run("decodes the totals", func(t *testing.T) {
		c, rec := fakeServer(t, http.StatusOK, `{"habits":[{"habit_id":"overbuilds","cases":3}],"without_habit":2}`)

		got, err := c.HabitCaseTotals(t.Context())
		require.NoError(t, err)
		assert.Equal(t, habits.CaseTotals{Habits: []habits.HabitTotal{{HabitID: "overbuilds", Cases: 3}}, WithoutHabit: 2}, got)
		assert.Equal(t, http.MethodGet, rec.method)
		assert.Equal(t, "/v1/habit-cases/totals", rec.path)
	})

	t.Run("null becomes empty", func(t *testing.T) {
		c, _ := fakeServer(t, http.StatusOK, `{"habits":null}`)

		got, err := c.HabitCaseTotals(t.Context())
		require.NoError(t, err)
		assert.Equal(t, []habits.HabitTotal{}, got.Habits)
	})

	t.Run("404 maps to not found", func(t *testing.T) {
		c, _ := fakeServer(t, http.StatusNotFound, `{"detail":"no"}`)

		_, err := c.HabitCaseTotals(t.Context())
		require.ErrorIs(t, err, domain.ErrNotFound)
	})
}
