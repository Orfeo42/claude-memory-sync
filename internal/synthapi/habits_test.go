package synthapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/extractstore"
	"claude-memory-sync/internal/habits"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	habitID     = "guesses-instead-of-checking"
	habitCaseID = "0f8fad5b-d9cb-469f-a165-70867728950e"
	habitText   = `{"name":"Guesses","definition":"Says without reading","instead":"Read first","signs":["no source"],"not_this":["asked to guess"]}`
)

func habitCaseOfSession() habits.Case {
	return habits.Case{ID: habitCaseID, NewCase: habits.NewCase{Moment: habits.Moment{Machine: "alpha-pc", Project: "HOME-alpha-project", Session: "alpha-session"}}}
}

func habitCaseSessionID() string {
	return extractstore.Key{Machine: "alpha-pc", Project: "HOME-alpha-project", Session: "alpha-session"}.ID()
}

func TestListHabits(t *testing.T) {
	stored := func() *MockHabits {
		return &MockHabits{
			ListHabitsFunc: func(context.Context) ([]habits.Habit, error) {
				return []habits.Habit{{ID: habitID}}, nil
			},
			ListWeeksFunc: func(context.Context, int) ([]habits.Week, error) {
				return []habits.Week{{Start: "2026-12-28", Corrections: 3}}, nil
			},
		}
	}

	t.Run("answers habits and weeks with empty arrays inside", func(t *testing.T) {
		found := stored()
		rec := do(t, New(Deps{Habits: found}), http.MethodGet, "/api/habits?weeks=52", "")

		require.Equal(t, http.StatusOK, rec.Code)
		require.Len(t, found.ListWeeksCalls(), 1)
		assert.Equal(t, 52, found.ListWeeksCalls()[0].Weeks)
		assert.Contains(t, rec.Body.String(), `"id":"`+habitID+`"`)
		assert.Contains(t, rec.Body.String(), `"signs":[],"not_this":[]`)
		assert.Contains(t, rec.Body.String(), `"corrections":3`)
		assert.Contains(t, rec.Body.String(), `"habits":[]}]`)
	})

	t.Run("answers the instruction and the trend of each habit", func(t *testing.T) {
		week := func(start string, cases int) habits.Week {
			return habits.Week{Start: start, Complete: true, Messages: 100, Habits: []habits.HabitCount{{HabitID: habitID, Cases: cases}}}
		}
		found := &MockHabits{
			ListHabitsFunc: func(context.Context) ([]habits.Habit, error) {
				return []habits.Habit{{ID: habitID, Instead: "Read first"}}, nil
			},
			ListWeeksFunc: func(context.Context, int) ([]habits.Week, error) {
				return []habits.Week{week("2026-12-14", 2), week("2026-12-21", 30)}, nil
			},
		}
		rec := do(t, New(Deps{Habits: found}), http.MethodGet, "/api/habits", "")

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"instead":"Read first"`)
		assert.Contains(t, rec.Body.String(), `"trend":"worse"`)
	})

	t.Run("asks for 12 weeks by default", func(t *testing.T) {
		found := stored()
		rec := do(t, New(Deps{Habits: found}), http.MethodGet, "/api/habits", "")

		require.Equal(t, http.StatusOK, rec.Code)
		require.Len(t, found.ListWeeksCalls(), 1)
		assert.Equal(t, 12, found.ListWeeksCalls()[0].Weeks)
	})

	t.Run("no habits and no weeks are empty arrays", func(t *testing.T) {
		found := &MockHabits{
			ListHabitsFunc: func(context.Context) ([]habits.Habit, error) { return nil, nil },
			ListWeeksFunc:  func(context.Context, int) ([]habits.Week, error) { return nil, nil },
		}
		rec := do(t, New(Deps{Habits: found}), http.MethodGet, "/api/habits", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"habits":[]`)
		assert.Contains(t, rec.Body.String(), `"weeks":[]`)
	})

	t.Run("0 weeks is 422", func(t *testing.T) {
		rec := do(t, New(Deps{Habits: &MockHabits{}}), http.MethodGet, "/api/habits?weeks=0", "")
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})

	t.Run("53 weeks is 422", func(t *testing.T) {
		rec := do(t, New(Deps{Habits: &MockHabits{}}), http.MethodGet, "/api/habits?weeks=53", "")
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})

	t.Run("an upstream error on habits is 502", func(t *testing.T) {
		found := &MockHabits{ListHabitsFunc: func(context.Context) ([]habits.Habit, error) {
			return nil, domain.Error(domain.ErrUpstream, "pipeline-api down")
		}}
		rec := do(t, New(Deps{Habits: found}), http.MethodGet, "/api/habits", "")

		assert.Equal(t, http.StatusBadGateway, rec.Code)
		assert.Empty(t, found.ListWeeksCalls())
	})

	t.Run("an error on weeks is 500 without details", func(t *testing.T) {
		found := &MockHabits{
			ListHabitsFunc: func(context.Context) ([]habits.Habit, error) { return nil, nil },
			ListWeeksFunc: func(context.Context, int) ([]habits.Week, error) {
				return nil, errors.New("secret detail")
			},
		}
		rec := do(t, New(Deps{Habits: found}), http.MethodGet, "/api/habits", "")

		require.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.NotContains(t, rec.Body.String(), "secret detail")
	})
}

func TestUpdateHabit(t *testing.T) {
	saving := func() *MockHabits {
		return &MockHabits{UpdateHabitFunc: func(_ context.Context, id string, text habits.HabitText) (habits.Habit, error) {
			return habits.Habit{ID: id, Name: text.Name, Instead: text.Instead}, nil
		}}
	}
	rejected := func(t *testing.T, body string) {
		t.Helper()
		found := saving()
		rec := do(t, New(Deps{Habits: found}), http.MethodPut, "/api/habits/"+habitID, body)

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Empty(t, found.UpdateHabitCalls())
	}

	t.Run("passes the text and answers the habit with empty arrays", func(t *testing.T) {
		found := saving()
		rec := do(t, New(Deps{Habits: found}), http.MethodPut, "/api/habits/"+habitID, habitText)

		require.Equal(t, http.StatusOK, rec.Code)
		require.Len(t, found.UpdateHabitCalls(), 1)
		assert.Equal(t, habitID, found.UpdateHabitCalls()[0].ID)
		assert.Equal(t, habits.HabitText{Name: "Guesses", Definition: "Says without reading", Instead: "Read first", Signs: []string{"no source"}, NotThis: []string{"asked to guess"}}, found.UpdateHabitCalls()[0].Text)
		assert.Contains(t, rec.Body.String(), `"signs":[],"not_this":[]`)
		assert.Contains(t, rec.Body.String(), `"instead":"Read first"`)
		assert.NotContains(t, rec.Body.String(), `"trend"`)
	})

	t.Run("accepts texts at the limits", func(t *testing.T) {
		found := saving()
		entries := `[` + strings.Repeat(`"`+strings.Repeat("é", 1000)+`",`, 19) + `"x"]`
		body := `{"name":"` + strings.Repeat("é", 100) + `","definition":"` + strings.Repeat("é", 4000) + `","instead":"` + strings.Repeat("é", 2000) + `","signs":` + entries + `,"not_this":` + entries + `}`
		rec := do(t, New(Deps{Habits: found}), http.MethodPut, "/api/habits/"+habitID, body)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Len(t, found.UpdateHabitCalls(), 1)
	})

	t.Run("a blank name is 422", func(t *testing.T) {
		rejected(t, `{"name":"  ","definition":"d","instead":"","signs":[],"not_this":[]}`)
	})

	t.Run("a name above 100 characters is 422", func(t *testing.T) {
		rejected(t, `{"name":"`+strings.Repeat("a", 101)+`","definition":"d","instead":"","signs":[],"not_this":[]}`)
	})

	t.Run("an instruction above 2000 characters is 422", func(t *testing.T) {
		rejected(t, `{"name":"n","definition":"d","instead":"`+strings.Repeat("a", 2001)+`","signs":[],"not_this":[]}`)
	})

	t.Run("a blank definition is 422", func(t *testing.T) {
		rejected(t, `{"name":"n","definition":"\n","instead":"","signs":[],"not_this":[]}`)
	})

	t.Run("a definition above 4000 characters is 422", func(t *testing.T) {
		rejected(t, `{"name":"n","definition":"`+strings.Repeat("a", 4001)+`","instead":"","signs":[],"not_this":[]}`)
	})

	t.Run("21 signs are 422", func(t *testing.T) {
		rejected(t, `{"name":"n","definition":"d","instead":"","signs":[`+strings.Repeat(`"a",`, 20)+`"a"],"not_this":[]}`)
	})

	t.Run("21 not_this entries are 422", func(t *testing.T) {
		rejected(t, `{"name":"n","definition":"d","instead":"","signs":[],"not_this":[`+strings.Repeat(`"a",`, 20)+`"a"]}`)
	})

	t.Run("an empty sign is 422", func(t *testing.T) {
		rejected(t, `{"name":"n","definition":"d","instead":"","signs":[""],"not_this":[]}`)
	})

	t.Run("a not_this entry above 1000 characters is 422", func(t *testing.T) {
		rejected(t, `{"name":"n","definition":"d","instead":"","signs":[],"not_this":["`+strings.Repeat("a", 1001)+`"]}`)
	})

	t.Run("a malformed id is 422", func(t *testing.T) {
		found := saving()
		rec := do(t, New(Deps{Habits: found}), http.MethodPut, "/api/habits/Not_An_ID", habitText)

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Empty(t, found.UpdateHabitCalls())
	})

	t.Run("an unknown habit is 404", func(t *testing.T) {
		found := &MockHabits{UpdateHabitFunc: func(context.Context, string, habits.HabitText) (habits.Habit, error) {
			return habits.Habit{}, domain.Error(domain.ErrNotFound, "no habit")
		}}
		rec := do(t, New(Deps{Habits: found}), http.MethodPut, "/api/habits/"+habitID, habitText)
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})
}

func TestListHabitCases(t *testing.T) {
	listing := func() *MockHabits {
		return &MockHabits{ListCasesFunc: func(context.Context, habits.CaseFilter) ([]habits.Case, error) {
			return []habits.Case{habitCaseOfSession()}, nil
		}}
	}
	rejected := func(t *testing.T, query string) {
		t.Helper()
		found := listing()
		rec := do(t, New(Deps{Habits: found}), http.MethodGet, "/api/habit-cases?"+query, "")

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Empty(t, found.ListCasesCalls())
	}

	t.Run("passes the filters", func(t *testing.T) {
		found := listing()
		rec := do(t, New(Deps{Habits: found}), http.MethodGet, "/api/habit-cases?habit_id="+habitID+"&verdict=counted&before=2026-12-30T10:00:00Z&before_id="+habitCaseID+"&limit=100", "")

		require.Equal(t, http.StatusOK, rec.Code)
		require.Len(t, found.ListCasesCalls(), 1)
		id := habitID
		before := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
		assert.Equal(t, habits.CaseFilter{HabitID: &id, Verdict: habits.VerdictCounted, Before: &habits.CaseCursor{At: before, ID: habitCaseID}, Limit: 100}, found.ListCasesCalls()[0].Filter)
		assert.Contains(t, rec.Body.String(), `"id":"`+habitCaseID+`"`)
		assert.Contains(t, rec.Body.String(), `"session":"alpha-session"`)
		assert.Contains(t, rec.Body.String(), `"session_id":"`+habitCaseSessionID()+`"`)
	})

	t.Run("applies the defaults", func(t *testing.T) {
		found := listing()
		rec := do(t, New(Deps{Habits: found}), http.MethodGet, "/api/habit-cases", "")

		require.Equal(t, http.StatusOK, rec.Code)
		require.Len(t, found.ListCasesCalls(), 1)
		assert.Equal(t, habits.CaseFilter{Limit: 20}, found.ListCasesCalls()[0].Filter)
	})

	t.Run("passes no_habit", func(t *testing.T) {
		found := listing()
		rec := do(t, New(Deps{Habits: found}), http.MethodGet, "/api/habit-cases?no_habit=true", "")

		require.Equal(t, http.StatusOK, rec.Code)
		require.Len(t, found.ListCasesCalls(), 1)
		assert.Equal(t, habits.CaseFilter{NoHabit: true, Limit: 20}, found.ListCasesCalls()[0].Filter)
	})

	t.Run("no cases is an empty array", func(t *testing.T) {
		found := &MockHabits{ListCasesFunc: func(context.Context, habits.CaseFilter) ([]habits.Case, error) { return nil, nil }}
		rec := do(t, New(Deps{Habits: found}), http.MethodGet, "/api/habit-cases", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"cases":[]`)
	})

	t.Run("habit_id with no_habit is 422", func(t *testing.T) {
		rejected(t, "habit_id="+habitID+"&no_habit=true")
	})

	t.Run("a malformed habit_id is 422", func(t *testing.T) {
		rejected(t, "habit_id=Not_An_ID")
	})

	t.Run("an unknown verdict is 422", func(t *testing.T) {
		rejected(t, "verdict=maybe")
	})

	t.Run("a malformed before is 422", func(t *testing.T) {
		rejected(t, "before=yesterday")
	})

	t.Run("before without before_id is 422", func(t *testing.T) {
		rejected(t, "before=2026-12-30T10:00:00Z")
	})

	t.Run("before_id without before is 422", func(t *testing.T) {
		rejected(t, "before_id="+habitCaseID)
	})

	t.Run("a malformed before_id is 422", func(t *testing.T) {
		rejected(t, "before=2026-12-30T10:00:00Z&before_id=not-a-uuid")
	})

	t.Run("a limit of 0 is 422", func(t *testing.T) {
		rejected(t, "limit=0")
	})

	t.Run("a limit above 100 is 422", func(t *testing.T) {
		rejected(t, "limit=101")
	})

	t.Run("an upstream error is 502", func(t *testing.T) {
		found := &MockHabits{ListCasesFunc: func(context.Context, habits.CaseFilter) ([]habits.Case, error) {
			return nil, domain.Error(domain.ErrUpstream, "pipeline-api down")
		}}
		rec := do(t, New(Deps{Habits: found}), http.MethodGet, "/api/habit-cases", "")
		assert.Equal(t, http.StatusBadGateway, rec.Code)
	})
}

func TestDecideHabitCase(t *testing.T) {
	path := "/api/habit-cases/" + habitCaseID + "/decision"
	deciding := func() *MockHabits {
		return &MockHabits{DecideCaseFunc: func(_ context.Context, id string, _ habits.Decision) (habits.Case, error) {
			found := habitCaseOfSession()
			found.ID = id
			return found, nil
		}}
	}

	t.Run("passes a counted decision with its habit", func(t *testing.T) {
		found := deciding()
		rec := do(t, New(Deps{Habits: found}), http.MethodPost, path, `{"habit_id":"`+habitID+`","verdict":"counted"}`)

		require.Equal(t, http.StatusOK, rec.Code)
		require.Len(t, found.DecideCaseCalls(), 1)
		id := habitID
		assert.Equal(t, habitCaseID, found.DecideCaseCalls()[0].ID)
		assert.Equal(t, habits.Decision{HabitID: &id, Verdict: habits.VerdictCounted}, found.DecideCaseCalls()[0].Decision)
		assert.Contains(t, rec.Body.String(), `"id":"`+habitCaseID+`"`)
		assert.Contains(t, rec.Body.String(), `"session_id":"`+habitCaseSessionID()+`"`)
	})

	t.Run("passes a decision without a habit", func(t *testing.T) {
		found := deciding()
		rec := do(t, New(Deps{Habits: found}), http.MethodPost, path, `{"habit_id":null,"verdict":"not_correction"}`)

		require.Equal(t, http.StatusOK, rec.Code)
		require.Len(t, found.DecideCaseCalls(), 1)
		assert.Equal(t, habits.Decision{Verdict: habits.VerdictNotCorrection}, found.DecideCaseCalls()[0].Decision)
	})

	t.Run("an unknown verdict is 422", func(t *testing.T) {
		found := deciding()
		rec := do(t, New(Deps{Habits: found}), http.MethodPost, path, `{"habit_id":null,"verdict":"maybe"}`)

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Empty(t, found.DecideCaseCalls())
	})

	t.Run("a malformed id is 422", func(t *testing.T) {
		found := deciding()
		rec := do(t, New(Deps{Habits: found}), http.MethodPost, "/api/habit-cases/not-a-uuid/decision", `{"habit_id":null,"verdict":"counted"}`)

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Empty(t, found.DecideCaseCalls())
	})

	t.Run("an unknown case is 404", func(t *testing.T) {
		found := &MockHabits{DecideCaseFunc: func(context.Context, string, habits.Decision) (habits.Case, error) {
			return habits.Case{}, domain.Error(domain.ErrNotFound, "no case")
		}}
		rec := do(t, New(Deps{Habits: found}), http.MethodPost, path, `{"habit_id":null,"verdict":"counted"}`)
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})
}

func TestDeleteHabitCase(t *testing.T) {
	path := "/api/habit-cases/" + habitCaseID

	t.Run("deletes the case and answers 204", func(t *testing.T) {
		found := &MockHabits{DeleteCaseFunc: func(context.Context, string) error { return nil }}
		rec := do(t, New(Deps{Habits: found}), http.MethodDelete, path, "")

		require.Equal(t, http.StatusNoContent, rec.Code)
		require.Len(t, found.DeleteCaseCalls(), 1)
		assert.Equal(t, habitCaseID, found.DeleteCaseCalls()[0].ID)
	})

	t.Run("a malformed id is 422", func(t *testing.T) {
		found := &MockHabits{}
		rec := do(t, New(Deps{Habits: found}), http.MethodDelete, "/api/habit-cases/not-a-uuid", "")

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Empty(t, found.DeleteCaseCalls())
	})

	t.Run("an unknown case is 404", func(t *testing.T) {
		found := &MockHabits{DeleteCaseFunc: func(context.Context, string) error {
			return domain.Error(domain.ErrNotFound, "no case")
		}}
		rec := do(t, New(Deps{Habits: found}), http.MethodDelete, path, "")

		assert.Equal(t, http.StatusNotFound, rec.Code)
	})
}
