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

		got, err := c.ListCases(t.Context(), habits.CaseFilter{HabitID: &habit, NoHabit: true, Verdict: habits.VerdictCounted, Before: &before, Limit: 5})
		require.NoError(t, err)
		assert.Equal(t, []habits.Case{}, got)
		assert.Equal(t, "before=2026-01-02T00%3A00%3A00Z&habit_id=overbuilds&limit=5&no_habit=true&verdict=counted", rec.query)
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

func TestListWeeks(t *testing.T) {
	t.Run("sends the number of weeks", func(t *testing.T) {
		c, rec := fakeServer(t, http.StatusOK, `{"weeks":[{"start":"2026-01-05"}]}`)

		got, err := c.ListWeeks(t.Context(), 4)
		require.NoError(t, err)
		assert.Equal(t, "2026-01-05", got[0].Start)
		assert.Equal(t, "weeks=4", rec.query)
	})
}
