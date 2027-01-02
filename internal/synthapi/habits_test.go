package synthapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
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

func noTotals(context.Context) (habits.CaseTotals, error) {
	return habits.CaseTotals{}, nil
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
			HabitCaseTotalsFunc: noTotals,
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
			return habits.Week{Start: start, Complete: true, Messages: 100, Habits: []habits.HabitCount{{HabitID: habitID, Cases: cases, Comparable: true}}}
		}
		found := &MockHabits{
			ListHabitsFunc: func(context.Context) ([]habits.Habit, error) {
				return []habits.Habit{{ID: habitID, Instead: "Read first"}}, nil
			},
			ListWeeksFunc: func(context.Context, int) ([]habits.Week, error) {
				return []habits.Week{week("2026-12-14", 2), week("2026-12-21", 30)}, nil
			},
			HabitCaseTotalsFunc: noTotals,
		}
		rec := do(t, New(Deps{Habits: found}), http.MethodGet, "/api/habits", "")

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"instead":"Read first"`)
		assert.Contains(t, rec.Body.String(), `"trend":"worse"`)
	})

	t.Run("answers the case totals of each habit and of no habit", func(t *testing.T) {
		found := stored()
		found.ListHabitsFunc = func(context.Context) ([]habits.Habit, error) {
			return []habits.Habit{{ID: habitID}, {ID: "overbuilds"}}, nil
		}
		found.HabitCaseTotalsFunc = func(context.Context) (habits.CaseTotals, error) {
			return habits.CaseTotals{Habits: []habits.HabitTotal{{HabitID: habitID, Cases: 7}}, WithoutHabit: 5}, nil
		}
		rec := do(t, New(Deps{Habits: found}), http.MethodGet, "/api/habits", "")

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"trend":"unknown","cases":7`)
		assert.Contains(t, rec.Body.String(), `"trend":"unknown","cases":0`)
		assert.Contains(t, rec.Body.String(), `"without_habit":5`)
	})

	t.Run("an error on the case totals is 502", func(t *testing.T) {
		found := stored()
		found.HabitCaseTotalsFunc = func(context.Context) (habits.CaseTotals, error) {
			return habits.CaseTotals{}, domain.Error(domain.ErrUpstream, "pipeline-api down")
		}
		rec := do(t, New(Deps{Habits: found}), http.MethodGet, "/api/habits", "")

		assert.Equal(t, http.StatusBadGateway, rec.Code)
	})

	t.Run("2 weeks have the same trend as 12 and answer two weeks", func(t *testing.T) {
		stored := func(_ context.Context, count int) ([]habits.Week, error) {
			all := make([]habits.Week, 0, 12)
			for i := range 12 {
				cases := 2
				if i >= 10 {
					cases = 30
				}
				all = append(all, habits.Week{Start: "week-" + strconv.Itoa(i), Complete: true, Messages: 100, Habits: []habits.HabitCount{{HabitID: habitID, Cases: cases, Comparable: true}}})
			}
			return all[12-count:], nil
		}
		answer := func(t *testing.T, query string) listHabitsOutput {
			t.Helper()
			found := &MockHabits{
				ListHabitsFunc: func(context.Context) ([]habits.Habit, error) {
					return []habits.Habit{{ID: habitID}}, nil
				},
				ListWeeksFunc:       stored,
				HabitCaseTotalsFunc: noTotals,
			}
			rec := do(t, New(Deps{Habits: found}), http.MethodGet, "/api/habits?"+query, "")
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			require.Len(t, found.ListWeeksCalls(), 1)
			assert.Equal(t, 12, found.ListWeeksCalls()[0].Weeks)
			var out listHabitsOutput
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out.Body))
			return out
		}

		short := answer(t, "weeks=2")
		long := answer(t, "weeks=12")

		assert.Equal(t, habits.TrendWorse, long.Body.Habits[0].Trend)
		assert.Equal(t, long.Body.Habits[0].Trend, short.Body.Habits[0].Trend)
		require.Len(t, short.Body.Weeks, 2)
		assert.Equal(t, "week-10", short.Body.Weeks[0].Start)
		assert.Equal(t, "week-11", short.Body.Weeks[1].Start)
		assert.Len(t, long.Body.Weeks, 12)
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
			ListHabitsFunc:      func(context.Context) ([]habits.Habit, error) { return nil, nil },
			ListWeeksFunc:       func(context.Context, int) ([]habits.Week, error) { return nil, nil },
			HabitCaseTotalsFunc: noTotals,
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
		assert.Contains(t, rec.Body.String(), `"sorted_habit_id":null`)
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

const suggestionID = "7c9e6679-7425-40de-944b-e07fc1f90ae7"

func TestListHabitSuggestions(t *testing.T) {
	listing := func(list []habits.Suggestion) *MockHabits {
		return &MockHabits{ListHabitSuggestionsFunc: func(context.Context, habits.SuggestionStatus) ([]habits.Suggestion, error) {
			return list, nil
		}}
	}

	t.Run("passes the status and answers empty arrays inside", func(t *testing.T) {
		found := listing([]habits.Suggestion{{ID: suggestionID}})
		rec := do(t, New(Deps{Habits: found}), http.MethodGet, "/api/habit-suggestions?status=pending", "")

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		require.Len(t, found.ListHabitSuggestionsCalls(), 1)
		assert.Equal(t, habits.SuggestionPending, found.ListHabitSuggestionsCalls()[0].Status)
		assert.Contains(t, rec.Body.String(), `"id":"`+suggestionID+`"`)
		assert.Contains(t, rec.Body.String(), `"signs":[],"not_this":[]`)
		assert.Contains(t, rec.Body.String(), `"case_ids":[]`)
	})

	t.Run("no status and no suggestions are an empty array", func(t *testing.T) {
		found := listing(nil)
		rec := do(t, New(Deps{Habits: found}), http.MethodGet, "/api/habit-suggestions", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, habits.SuggestionStatus(""), found.ListHabitSuggestionsCalls()[0].Status)
		assert.Contains(t, rec.Body.String(), `"suggestions":[]`)
	})

	t.Run("an unknown status is 422", func(t *testing.T) {
		found := listing(nil)
		rec := do(t, New(Deps{Habits: found}), http.MethodGet, "/api/habit-suggestions?status=open", "")

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Empty(t, found.ListHabitSuggestionsCalls())
	})

	t.Run("an upstream error is 502", func(t *testing.T) {
		found := &MockHabits{ListHabitSuggestionsFunc: func(context.Context, habits.SuggestionStatus) ([]habits.Suggestion, error) {
			return nil, domain.Error(domain.ErrUpstream, "pipeline-api down")
		}}
		rec := do(t, New(Deps{Habits: found}), http.MethodGet, "/api/habit-suggestions", "")

		assert.Equal(t, http.StatusBadGateway, rec.Code)
	})
}

func TestGetHabitSuggestion(t *testing.T) {
	path := "/api/habit-suggestions/" + suggestionID
	getting := func(kind habits.SuggestionKind, habit *string) *MockHabits {
		return &MockHabits{
			GetHabitSuggestionFunc: func(_ context.Context, id string) (habits.Suggestion, error) {
				return habits.Suggestion{ID: id, NewSuggestion: habits.NewSuggestion{Kind: kind, HabitID: habit}}, nil
			},
			ListHabitSuggestionCasesFunc: func(context.Context, string) ([]habits.Case, error) {
				return []habits.Case{habitCaseOfSession()}, nil
			},
			ListHabitsFunc: func(context.Context) ([]habits.Habit, error) {
				return []habits.Habit{{ID: "overbuilds"}, {ID: habitID, Name: "Current name"}}, nil
			},
		}
	}
	id := habitID
	suggested := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)

	t.Run("answers the current habit of a definition", func(t *testing.T) {
		found := getting(habits.SuggestionDefinition, &id)
		rec := do(t, New(Deps{Habits: found}), http.MethodGet, path, "")

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Equal(t, suggestionID, found.GetHabitSuggestionCalls()[0].ID)
		assert.Equal(t, suggestionID, found.ListHabitSuggestionCasesCalls()[0].ID)
		assert.Contains(t, rec.Body.String(), `"name":"Current name"`)
		assert.Contains(t, rec.Body.String(), `"session_id":"`+habitCaseSessionID()+`"`)
		assert.Contains(t, rec.Body.String(), `"case_ids":[]`)
		assert.NotContains(t, rec.Body.String(), `null,"not_this"`)
	})

	changedAt := func(status habits.SuggestionStatus, updated time.Time) *MockHabits {
		found := getting(habits.SuggestionDefinition, &id)
		found.GetHabitSuggestionFunc = func(_ context.Context, suggestion string) (habits.Suggestion, error) {
			return habits.Suggestion{
				ID: suggestion, Status: status, CreatedAt: suggested.Add(time.Hour), BasedOn: suggested,
				NewSuggestion: habits.NewSuggestion{Kind: habits.SuggestionDefinition, HabitID: &id},
			}, nil
		}
		found.ListHabitsFunc = func(context.Context) ([]habits.Habit, error) {
			return []habits.Habit{{ID: habitID, UpdatedAt: updated}}, nil
		}
		return found
	}

	t.Run("a habit updated after a pending definition has changed", func(t *testing.T) {
		found := changedAt(habits.SuggestionPending, suggested.Add(2*time.Hour))
		rec := do(t, New(Deps{Habits: found}), http.MethodGet, path, "")

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"habit_changed":true`)
	})

	t.Run("a habit edited during the review has changed", func(t *testing.T) {
		found := changedAt(habits.SuggestionPending, suggested.Add(time.Second))
		rec := do(t, New(Deps{Habits: found}), http.MethodGet, path, "")

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"habit_changed":true`)
	})

	t.Run("a habit not updated after the suggestion has not changed", func(t *testing.T) {
		found := changedAt(habits.SuggestionPending, suggested)
		rec := do(t, New(Deps{Habits: found}), http.MethodGet, path, "")

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"habit_changed":false`)
	})

	t.Run("a decided suggestion reports no change", func(t *testing.T) {
		found := changedAt(habits.SuggestionApproved, suggested.Add(time.Second))
		rec := do(t, New(Deps{Habits: found}), http.MethodGet, path, "")

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"habit_changed":false`)
	})

	t.Run("a new habit has no current habit", func(t *testing.T) {
		found := getting(habits.SuggestionNew, nil)
		rec := do(t, New(Deps{Habits: found}), http.MethodGet, path, "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"habit":null`)
		assert.Empty(t, found.ListHabitsCalls())
	})

	t.Run("no cases are an empty array", func(t *testing.T) {
		found := getting(habits.SuggestionNew, nil)
		found.ListHabitSuggestionCasesFunc = func(context.Context, string) ([]habits.Case, error) { return nil, nil }
		rec := do(t, New(Deps{Habits: found}), http.MethodGet, path, "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"cases":[]`)
	})

	t.Run("a malformed id is 422", func(t *testing.T) {
		found := &MockHabits{}
		rec := do(t, New(Deps{Habits: found}), http.MethodGet, "/api/habit-suggestions/not-a-uuid", "")

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Empty(t, found.GetHabitSuggestionCalls())
	})

	t.Run("an unknown suggestion is 404", func(t *testing.T) {
		found := &MockHabits{GetHabitSuggestionFunc: func(context.Context, string) (habits.Suggestion, error) {
			return habits.Suggestion{}, domain.Error(domain.ErrNotFound, "no suggestion")
		}}
		rec := do(t, New(Deps{Habits: found}), http.MethodGet, path, "")

		assert.Equal(t, http.StatusNotFound, rec.Code)
	})
}

func TestDecideHabitSuggestion(t *testing.T) {
	path := "/api/habit-suggestions/" + suggestionID + "/decide"
	deciding := func(err error) *MockHabits {
		return &MockHabits{DecideHabitSuggestionFunc: func(_ context.Context, id string, _ habits.SuggestionDecision) (habits.Suggestion, error) {
			return habits.Suggestion{ID: id}, err
		}}
	}
	rejected := func(t *testing.T, body string) {
		t.Helper()
		found := deciding(nil)
		rec := do(t, New(Deps{Habits: found}), http.MethodPost, path, body)

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Empty(t, found.DecideHabitSuggestionCalls())
	}
	failing := func(t *testing.T, cause error) int {
		t.Helper()
		found := deciding(domain.Error(cause, "refused"))
		return do(t, New(Deps{Habits: found}), http.MethodPost, path, `{"approve":true,"text":null,"reason":""}`).Code
	}

	t.Run("passes an edited approval", func(t *testing.T) {
		found := deciding(nil)
		rec := do(t, New(Deps{Habits: found}), http.MethodPost, path, `{"approve":true,"text":`+habitText+`,"reason":"ok"}`)

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		require.Len(t, found.DecideHabitSuggestionCalls(), 1)
		assert.Equal(t, suggestionID, found.DecideHabitSuggestionCalls()[0].ID)
		assert.Equal(t, habits.SuggestionDecision{Approve: true, Reason: "ok", Text: &habits.HabitText{Name: "Guesses", Definition: "Says without reading", Instead: "Read first", Signs: []string{"no source"}, NotThis: []string{"asked to guess"}}}, found.DecideHabitSuggestionCalls()[0].Decision)
		assert.Contains(t, rec.Body.String(), `"case_ids":[]`)
	})

	t.Run("passes a null text", func(t *testing.T) {
		found := deciding(nil)
		rec := do(t, New(Deps{Habits: found}), http.MethodPost, path, `{"approve":false,"text":null,"reason":"no"}`)

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Equal(t, habits.SuggestionDecision{Reason: "no"}, found.DecideHabitSuggestionCalls()[0].Decision)
	})

	t.Run("a blank name is 422", func(t *testing.T) {
		rejected(t, `{"approve":true,"reason":"","text":{"name":" ","definition":"d","instead":"","signs":[],"not_this":[]}}`)
	})

	t.Run("a blank definition is 422", func(t *testing.T) {
		rejected(t, `{"approve":true,"reason":"","text":{"name":"n","definition":" ","instead":"","signs":[],"not_this":[]}}`)
	})

	t.Run("an empty sign is 422", func(t *testing.T) {
		rejected(t, `{"approve":true,"reason":"","text":{"name":"n","definition":"d","instead":"","signs":[""],"not_this":[]}}`)
	})

	t.Run("a name above 100 characters is 422", func(t *testing.T) {
		rejected(t, `{"approve":true,"reason":"","text":{"name":"`+strings.Repeat("a", 101)+`","definition":"d","instead":"","signs":[],"not_this":[]}}`)
	})

	t.Run("a reason above 2000 characters is 422", func(t *testing.T) {
		rejected(t, `{"approve":false,"text":null,"reason":"`+strings.Repeat("a", 2001)+`"}`)
	})

	t.Run("a malformed id is 422", func(t *testing.T) {
		found := deciding(nil)
		rec := do(t, New(Deps{Habits: found}), http.MethodPost, "/api/habit-suggestions/not-a-uuid/decide", `{"approve":true,"text":null,"reason":""}`)

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Empty(t, found.DecideHabitSuggestionCalls())
	})

	t.Run("an unknown suggestion is 404", func(t *testing.T) {
		assert.Equal(t, http.StatusNotFound, failing(t, domain.ErrNotFound))
	})

	t.Run("a decided suggestion is 409", func(t *testing.T) {
		assert.Equal(t, http.StatusConflict, failing(t, domain.ErrConflict))
	})

	t.Run("a validation error is 422", func(t *testing.T) {
		assert.Equal(t, http.StatusUnprocessableEntity, failing(t, domain.ErrValidation))
	})

	t.Run("a refused name is explained without the upstream text", func(t *testing.T) {
		refused := &domain.UpstreamError{API: "pipeline", StatusCode: http.StatusConflict, Body: "upstream text"}
		found := deciding(domain.Error(refused, "pipeline request rejected"))

		rec := do(t, New(Deps{Habits: found}), http.MethodPost, path, `{"approve":true,"text":null,"reason":""}`)

		assert.Equal(t, http.StatusConflict, rec.Code)
		assert.Contains(t, rec.Body.String(), "another habit already has this name")
		assert.NotContains(t, rec.Body.String(), "upstream text")
	})
}
