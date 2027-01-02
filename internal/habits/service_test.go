package habits

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
)

func validCase() NewCase {
	habit := "overbuilds"
	return NewCase{
		Moment: Moment{
			Machine: "m1",
			Project: "p",
			Session: "s",
			At:      time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC),
			User:    "stop",
		},
		HabitID: &habit,
		Verdict: VerdictCounted,
	}
}

func repoWithHabits() *MockRepository {
	return &MockRepository{
		ListHabitsFunc: func(_ context.Context) ([]Habit, error) {
			return []Habit{{ID: "overbuilds"}, {ID: "wrong-form"}}, nil
		},
		AddCasesFunc: func(_ context.Context, cases []NewCase) (int, error) { return len(cases), nil },
		DecideCaseFunc: func(_ context.Context, id string, d Decision) (Case, error) {
			return Case{ID: id, NewCase: NewCase{HabitID: d.HabitID, Verdict: d.Verdict}}, nil
		},
		StoreSessionDaysFunc: func(_ context.Context, days []SessionDay) (int, error) { return len(days), nil },
	}
}

func TestServiceListHabits(t *testing.T) {
	t.Run("nil becomes empty", func(t *testing.T) {
		repo := &MockRepository{ListHabitsFunc: func(_ context.Context) ([]Habit, error) { return nil, nil }}

		got, err := NewService(repo).ListHabits(t.Context())
		require.NoError(t, err)
		assert.Equal(t, []Habit{}, got)
	})

	t.Run("repository error is returned", func(t *testing.T) {
		repo := &MockRepository{ListHabitsFunc: func(_ context.Context) ([]Habit, error) { return nil, errors.New("down") }}

		_, err := NewService(repo).ListHabits(t.Context())
		require.Error(t, err)
	})
}

func TestServiceUpdateHabit(t *testing.T) {
	t.Run("nil lists become empty", func(t *testing.T) {
		repo := &MockRepository{UpdateHabitFunc: func(_ context.Context, id string, _ HabitText) (Habit, error) {
			return Habit{ID: id}, nil
		}}

		got, err := NewService(repo).UpdateHabit(t.Context(), "overbuilds", HabitText{Name: "n", Definition: "d"})
		require.NoError(t, err)
		assert.Equal(t, "overbuilds", got.ID)
		assert.Equal(t, HabitText{Name: "n", Definition: "d", Signs: []string{}, NotThis: []string{}}, repo.UpdateHabitCalls()[0].Text)
	})

	t.Run("text at every limit is accepted", func(t *testing.T) {
		repo := &MockRepository{UpdateHabitFunc: func(_ context.Context, id string, _ HabitText) (Habit, error) {
			return Habit{ID: id}, nil
		}}
		entries := slices.Repeat([]string{strings.Repeat("é", 1000)}, 20)
		text := HabitText{Name: strings.Repeat("é", 100), Definition: strings.Repeat("é", 4000), Instead: strings.Repeat("é", 2000), Signs: entries, NotThis: entries}

		_, err := NewService(repo).UpdateHabit(t.Context(), "overbuilds", text)
		require.NoError(t, err)
	})

	t.Run("empty instruction is accepted", func(t *testing.T) {
		repo := &MockRepository{UpdateHabitFunc: func(_ context.Context, id string, _ HabitText) (Habit, error) {
			return Habit{ID: id}, nil
		}}

		_, err := NewService(repo).UpdateHabit(t.Context(), "overbuilds", HabitText{Name: "n", Definition: "d", Instead: ""})
		require.NoError(t, err)
		assert.Len(t, repo.UpdateHabitCalls(), 1)
	})

	t.Run("instruction above 2000 characters is rejected", func(t *testing.T) {
		repo := &MockRepository{}
		text := HabitText{Name: "n", Definition: "d", Instead: strings.Repeat("é", 2001)}

		_, err := NewService(repo).UpdateHabit(t.Context(), "overbuilds", text)
		require.ErrorIs(t, err, domain.ErrValidation)
		assert.Empty(t, repo.UpdateHabitCalls())
	})

	t.Run("NUL in the instruction is rejected", func(t *testing.T) {
		repo := &MockRepository{}
		text := HabitText{Name: "n", Definition: "d", Instead: "a\x00b"}

		_, err := NewService(repo).UpdateHabit(t.Context(), "overbuilds", text)
		require.ErrorIs(t, err, domain.ErrValidation)
		assert.Empty(t, repo.UpdateHabitCalls())
	})

	t.Run("blank name is rejected", func(t *testing.T) {
		repo := &MockRepository{}
		text := HabitText{Name: "n", Definition: "d"}
		text.Name = "  "

		_, err := NewService(repo).UpdateHabit(t.Context(), "overbuilds", text)
		require.ErrorIs(t, err, domain.ErrValidation)
		assert.Empty(t, repo.UpdateHabitCalls())
	})

	t.Run("blank definition is rejected", func(t *testing.T) {
		repo := &MockRepository{}
		text := HabitText{Name: "n", Definition: "d"}
		text.Definition = "\n"

		_, err := NewService(repo).UpdateHabit(t.Context(), "overbuilds", text)
		require.ErrorIs(t, err, domain.ErrValidation)
		assert.Empty(t, repo.UpdateHabitCalls())
	})

	t.Run("long name is rejected", func(t *testing.T) {
		repo := &MockRepository{}
		text := HabitText{Name: "n", Definition: "d"}
		text.Name = strings.Repeat("é", 101)

		_, err := NewService(repo).UpdateHabit(t.Context(), "overbuilds", text)
		require.ErrorIs(t, err, domain.ErrValidation)
		assert.Empty(t, repo.UpdateHabitCalls())
	})

	t.Run("long definition is rejected", func(t *testing.T) {
		repo := &MockRepository{}
		text := HabitText{Name: "n", Definition: "d"}
		text.Definition = strings.Repeat("a", 4001)

		_, err := NewService(repo).UpdateHabit(t.Context(), "overbuilds", text)
		require.ErrorIs(t, err, domain.ErrValidation)
		assert.Empty(t, repo.UpdateHabitCalls())
	})

	t.Run("too many signs is rejected", func(t *testing.T) {
		repo := &MockRepository{}
		text := HabitText{Name: "n", Definition: "d"}
		text.Signs = slices.Repeat([]string{"a"}, 21)

		_, err := NewService(repo).UpdateHabit(t.Context(), "overbuilds", text)
		require.ErrorIs(t, err, domain.ErrValidation)
		assert.Empty(t, repo.UpdateHabitCalls())
	})

	t.Run("too many exclusions is rejected", func(t *testing.T) {
		repo := &MockRepository{}
		text := HabitText{Name: "n", Definition: "d"}
		text.NotThis = slices.Repeat([]string{"a"}, 21)

		_, err := NewService(repo).UpdateHabit(t.Context(), "overbuilds", text)
		require.ErrorIs(t, err, domain.ErrValidation)
		assert.Empty(t, repo.UpdateHabitCalls())
	})

	t.Run("empty sign is rejected", func(t *testing.T) {
		repo := &MockRepository{}
		text := HabitText{Name: "n", Definition: "d"}
		text.Signs = []string{""}

		_, err := NewService(repo).UpdateHabit(t.Context(), "overbuilds", text)
		require.ErrorIs(t, err, domain.ErrValidation)
		assert.Empty(t, repo.UpdateHabitCalls())
	})

	t.Run("long exclusion is rejected", func(t *testing.T) {
		repo := &MockRepository{}
		text := HabitText{Name: "n", Definition: "d"}
		text.NotThis = []string{strings.Repeat("a", 1001)}

		_, err := NewService(repo).UpdateHabit(t.Context(), "overbuilds", text)
		require.ErrorIs(t, err, domain.ErrValidation)
		assert.Empty(t, repo.UpdateHabitCalls())
	})

	t.Run("NUL in a sign is rejected", func(t *testing.T) {
		repo := &MockRepository{}
		text := HabitText{Name: "n", Definition: "d"}
		text.Signs = []string{"a\x00b"}

		_, err := NewService(repo).UpdateHabit(t.Context(), "overbuilds", text)
		require.ErrorIs(t, err, domain.ErrValidation)
		assert.Empty(t, repo.UpdateHabitCalls())
	})

	t.Run("unknown habit stays not found", func(t *testing.T) {
		repo := &MockRepository{UpdateHabitFunc: func(_ context.Context, _ string, _ HabitText) (Habit, error) {
			return Habit{}, domain.ErrNotFound
		}}

		_, err := NewService(repo).UpdateHabit(t.Context(), "nope", HabitText{Name: "n", Definition: "d"})
		require.ErrorIs(t, err, domain.ErrNotFound)
	})
}

func TestServiceAddCases(t *testing.T) {
	t.Run("stores valid cases", func(t *testing.T) {
		repo := repoWithHabits()
		free := validCase()
		free.HabitID = nil
		no := validCase()
		no.HabitID = nil
		no.Verdict = VerdictNotCorrection

		created, err := NewService(repo).AddCases(t.Context(), []NewCase{validCase(), free, no})
		require.NoError(t, err)
		assert.Equal(t, 3, created)
	})

	t.Run("empty batch does not reach the repository", func(t *testing.T) {
		repo := &MockRepository{}

		created, err := NewService(repo).AddCases(t.Context(), nil)
		require.NoError(t, err)
		assert.Zero(t, created)
		assert.Empty(t, repo.AddCasesCalls())
	})

	t.Run("unknown verdict is rejected", func(t *testing.T) {
		repo := repoWithHabits()
		c := validCase()
		c.Verdict = "maybe"

		_, err := NewService(repo).AddCases(t.Context(), []NewCase{c})
		require.ErrorIs(t, err, domain.ErrValidation)
		assert.Empty(t, repo.AddCasesCalls())
	})

	t.Run("unknown habit is rejected", func(t *testing.T) {
		c := validCase()
		unknown := "nope"
		c.HabitID = &unknown

		_, err := NewService(repoWithHabits()).AddCases(t.Context(), []NewCase{c})
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("unknown second habit is rejected", func(t *testing.T) {
		c := validCase()
		unknown := "nope"
		c.SecondHabitID = &unknown

		_, err := NewService(repoWithHabits()).AddCases(t.Context(), []NewCase{c})
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("not a correction with a habit is rejected", func(t *testing.T) {
		c := validCase()
		c.Verdict = VerdictNotCorrection

		_, err := NewService(repoWithHabits()).AddCases(t.Context(), []NewCase{c})
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("a case without user text is left out", func(t *testing.T) {
		repo := repoWithHabits()
		empty := validCase()
		empty.User = ""
		nul := validCase()
		nul.User = "\x00\x00"

		created, err := NewService(repo).AddCases(t.Context(), []NewCase{empty, validCase(), nul})
		require.NoError(t, err)
		assert.Equal(t, 1, created)
		assert.Equal(t, []NewCase{validCase()}, repo.AddCasesCalls()[0].Cases)
	})

	t.Run("missing time is rejected", func(t *testing.T) {
		c := validCase()
		c.At = time.Time{}

		_, err := NewService(repoWithHabits()).AddCases(t.Context(), []NewCase{c})
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("long texts are stored complete", func(t *testing.T) {
		repo := repoWithHabits()
		c := validCase()
		c.User = strings.Repeat("é", 100000)

		_, err := NewService(repo).AddCases(t.Context(), []NewCase{c})
		require.NoError(t, err)
		assert.Equal(t, c.User, repo.AddCasesCalls()[0].Cases[0].User)
	})

	t.Run("NUL characters are removed from the five texts", func(t *testing.T) {
		repo := repoWithHabits()
		c := validCase()
		c.Asked, c.Did, c.Said, c.User, c.Afterward = "a\x00", "b\x00", "c\x00", "d\x00", "e\x00"
		cases := []NewCase{c}

		_, err := NewService(repo).AddCases(t.Context(), cases)
		require.NoError(t, err)
		got := repo.AddCasesCalls()[0].Cases[0]
		assert.Equal(t, []string{"a", "b", "c", "d", "e"}, []string{got.Asked, got.Did, got.Said, got.User, got.Afterward})
		assert.Equal(t, "d\x00", cases[0].User)
	})

	t.Run("NUL in machine is rejected", func(t *testing.T) {
		c := validCase()
		c.Machine = "a\x00"

		_, err := NewService(repoWithHabits()).AddCases(t.Context(), []NewCase{c})
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("NUL in project is rejected", func(t *testing.T) {
		c := validCase()
		c.Project = "a\x00"

		_, err := NewService(repoWithHabits()).AddCases(t.Context(), []NewCase{c})
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("NUL in session is rejected", func(t *testing.T) {
		c := validCase()
		c.Session = "a\x00"

		_, err := NewService(repoWithHabits()).AddCases(t.Context(), []NewCase{c})
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("machine above 500 characters is rejected", func(t *testing.T) {
		c := validCase()
		c.Machine = strings.Repeat("a", 501)

		_, err := NewService(repoWithHabits()).AddCases(t.Context(), []NewCase{c})
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("project above 500 characters is rejected", func(t *testing.T) {
		c := validCase()
		c.Project = strings.Repeat("a", 501)

		_, err := NewService(repoWithHabits()).AddCases(t.Context(), []NewCase{c})
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("session above 500 characters is rejected", func(t *testing.T) {
		c := validCase()
		c.Session = strings.Repeat("a", 501)

		_, err := NewService(repoWithHabits()).AddCases(t.Context(), []NewCase{c})
		require.ErrorIs(t, err, domain.ErrValidation)
	})
}

func TestServiceListCases(t *testing.T) {
	t.Run("default limit and empty list", func(t *testing.T) {
		repo := &MockRepository{ListCasesFunc: func(_ context.Context, _ CaseFilter) ([]Case, error) { return nil, nil }}

		got, err := NewService(repo).ListCases(t.Context(), CaseFilter{})
		require.NoError(t, err)
		assert.Equal(t, []Case{}, got)
		assert.Equal(t, 100, repo.ListCasesCalls()[0].Filter.Limit)
	})
}

func TestServiceDecideCase(t *testing.T) {
	habit := "wrong-form"
	unknown := "nope"

	t.Run("counted with a habit", func(t *testing.T) {
		got, err := NewService(repoWithHabits()).DecideCase(t.Context(), "c1", Decision{HabitID: &habit, Verdict: VerdictCounted})
		require.NoError(t, err)
		assert.Equal(t, &habit, got.HabitID)
	})

	t.Run("counted without a habit", func(t *testing.T) {
		got, err := NewService(repoWithHabits()).DecideCase(t.Context(), "c1", Decision{Verdict: VerdictCounted})
		require.NoError(t, err)
		assert.Nil(t, got.HabitID)
	})

	t.Run("not a correction drops the habit", func(t *testing.T) {
		repo := repoWithHabits()

		_, err := NewService(repo).DecideCase(t.Context(), "c1", Decision{HabitID: &habit, Verdict: VerdictNotCorrection})
		require.NoError(t, err)
		assert.Nil(t, repo.DecideCaseCalls()[0].Decision.HabitID)
	})

	t.Run("unknown habit is rejected", func(t *testing.T) {
		repo := repoWithHabits()

		_, err := NewService(repo).DecideCase(t.Context(), "c1", Decision{HabitID: &unknown, Verdict: VerdictCounted})
		require.ErrorIs(t, err, domain.ErrValidation)
		assert.Empty(t, repo.DecideCaseCalls())
	})

	t.Run("unknown verdict is rejected", func(t *testing.T) {
		_, err := NewService(repoWithHabits()).DecideCase(t.Context(), "c1", Decision{Verdict: "maybe"})
		require.ErrorIs(t, err, domain.ErrValidation)
	})
}

func TestServiceDeleteCase(t *testing.T) {
	t.Run("passes the id on", func(t *testing.T) {
		repo := &MockRepository{DeleteCaseFunc: func(_ context.Context, _ string) error { return nil }}

		require.NoError(t, NewService(repo).DeleteCase(t.Context(), "c1"))
		assert.Equal(t, "c1", repo.DeleteCaseCalls()[0].ID)
	})

	t.Run("repository error is returned", func(t *testing.T) {
		repo := &MockRepository{DeleteCaseFunc: func(_ context.Context, _ string) error { return domain.ErrNotFound }}

		require.ErrorIs(t, NewService(repo).DeleteCase(t.Context(), "c1"), domain.ErrNotFound)
	})
}

func TestServiceStoreSessionDays(t *testing.T) {
	day := SessionDay{Machine: "m", Project: "p", Session: "s", Day: "2026-01-02", Messages: 1, Commands: 2, CommandsWithErrors: 2}

	t.Run("valid day is stored", func(t *testing.T) {
		stored, err := NewService(repoWithHabits()).StoreSessionDays(t.Context(), []SessionDay{day})
		require.NoError(t, err)
		assert.Equal(t, 1, stored)
	})

	t.Run("empty batch does not reach the repository", func(t *testing.T) {
		repo := &MockRepository{}

		stored, err := NewService(repo).StoreSessionDays(t.Context(), nil)
		require.NoError(t, err)
		assert.Zero(t, stored)
	})

	t.Run("machine above 500 characters is rejected", func(t *testing.T) {
		d := day
		d.Machine = strings.Repeat("a", 501)

		_, err := NewService(repoWithHabits()).StoreSessionDays(t.Context(), []SessionDay{d})
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("project above 500 characters is rejected", func(t *testing.T) {
		d := day
		d.Project = strings.Repeat("a", 501)

		_, err := NewService(repoWithHabits()).StoreSessionDays(t.Context(), []SessionDay{d})
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("session above 500 characters is rejected", func(t *testing.T) {
		d := day
		d.Session = strings.Repeat("a", 501)

		_, err := NewService(repoWithHabits()).StoreSessionDays(t.Context(), []SessionDay{d})
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("NUL in the session is rejected", func(t *testing.T) {
		d := day
		d.Session = "a\x00"

		_, err := NewService(repoWithHabits()).StoreSessionDays(t.Context(), []SessionDay{d})
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("negative number is rejected", func(t *testing.T) {
		d := day
		d.Messages = -1

		_, err := NewService(repoWithHabits()).StoreSessionDays(t.Context(), []SessionDay{d})
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("more failed commands than commands is rejected", func(t *testing.T) {
		d := day
		d.CommandsWithErrors = 3

		_, err := NewService(repoWithHabits()).StoreSessionDays(t.Context(), []SessionDay{d})
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("malformed day is rejected", func(t *testing.T) {
		d := day
		d.Day = "2026-1-2"

		_, err := NewService(repoWithHabits()).StoreSessionDays(t.Context(), []SessionDay{d})
		require.ErrorIs(t, err, domain.ErrValidation)
	})
}

func TestServiceDeleteSessionData(t *testing.T) {
	deleting := func() *MockRepository {
		return &MockRepository{DeleteSessionDataFunc: func(_ context.Context, _ []SessionScope) (int, error) { return 2, nil }}
	}

	t.Run("one session is passed on", func(t *testing.T) {
		repo := deleting()
		scopes := []SessionScope{{Machine: "m", Project: "p", Session: "s"}}

		got, err := NewService(repo).DeleteSessionData(t.Context(), scopes)
		require.NoError(t, err)
		assert.Equal(t, 2, got)
		assert.Equal(t, scopes, repo.DeleteSessionDataCalls()[0].Scopes)
	})

	t.Run("a whole project is passed on", func(t *testing.T) {
		repo := deleting()

		_, err := NewService(repo).DeleteSessionData(t.Context(), []SessionScope{{Project: "p"}})
		require.NoError(t, err)
		assert.Equal(t, []SessionScope{{Project: "p"}}, repo.DeleteSessionDataCalls()[0].Scopes)
	})

	t.Run("blank project is rejected", func(t *testing.T) {
		repo := deleting()

		_, err := NewService(repo).DeleteSessionData(t.Context(), []SessionScope{{Machine: "m", Project: " ", Session: "s"}})
		require.ErrorIs(t, err, domain.ErrValidation)
		assert.Empty(t, repo.DeleteSessionDataCalls())
	})

	t.Run("machine without session is rejected", func(t *testing.T) {
		repo := deleting()

		_, err := NewService(repo).DeleteSessionData(t.Context(), []SessionScope{{Machine: "m", Project: "p"}})
		require.ErrorIs(t, err, domain.ErrValidation)
		assert.Empty(t, repo.DeleteSessionDataCalls())
	})

	t.Run("session without machine is rejected", func(t *testing.T) {
		repo := deleting()

		_, err := NewService(repo).DeleteSessionData(t.Context(), []SessionScope{{Project: "p", Session: "s"}})
		require.ErrorIs(t, err, domain.ErrValidation)
		assert.Empty(t, repo.DeleteSessionDataCalls())
	})

	t.Run("NUL in the project is rejected", func(t *testing.T) {
		repo := deleting()

		_, err := NewService(repo).DeleteSessionData(t.Context(), []SessionScope{{Project: "p\x00"}})
		require.ErrorIs(t, err, domain.ErrValidation)
		assert.Empty(t, repo.DeleteSessionDataCalls())
	})

	t.Run("an invalid second scope deletes nothing", func(t *testing.T) {
		repo := deleting()

		_, err := NewService(repo).DeleteSessionData(t.Context(), []SessionScope{{Project: "p"}, {Project: " "}})
		require.ErrorIs(t, err, domain.ErrValidation)
		assert.Empty(t, repo.DeleteSessionDataCalls())
	})

	t.Run("empty list does not reach the repository", func(t *testing.T) {
		repo := &MockRepository{}

		got, err := NewService(repo).DeleteSessionData(t.Context(), nil)
		require.NoError(t, err)
		assert.Zero(t, got)
		assert.Empty(t, repo.DeleteSessionDataCalls())
	})

	t.Run("repository error is returned", func(t *testing.T) {
		repo := &MockRepository{DeleteSessionDataFunc: func(_ context.Context, _ []SessionScope) (int, error) {
			return 0, errors.New("down")
		}}

		_, err := NewService(repo).DeleteSessionData(t.Context(), []SessionScope{{Project: "p"}})
		require.Error(t, err)
	})
}

func TestServiceListWeeks(t *testing.T) {
	t.Run("defaults to twelve and returns empty", func(t *testing.T) {
		repo := &MockRepository{ListWeeksFunc: func(_ context.Context, _ int) ([]Week, error) { return nil, nil }}

		got, err := NewService(repo).ListWeeks(t.Context(), 0)
		require.NoError(t, err)
		assert.Equal(t, []Week{}, got)
		assert.Equal(t, 12, repo.ListWeeksCalls()[0].Weeks)
	})
}

func serviceAt(now time.Time, week Week) *Service {
	s := NewService(&MockRepository{ListWeeksFunc: func(_ context.Context, _ int) ([]Week, error) {
		return []Week{week}, nil
	}})
	s.now = func() time.Time { return now }
	return s
}

func rate(v float64) *float64 {
	return &v
}

func TestServiceListWeeksRates(t *testing.T) {
	monday := time.Date(2026, 1, 12, 0, 0, 0, 0, time.UTC)
	week := func(messages, commands int) Week {
		return Week{
			Start:              "2026-01-05",
			Messages:           messages,
			Commands:           commands,
			CommandsWithErrors: 1,
			WithoutHabit:       2,
			Habits:             []HabitCount{{HabitID: "overbuilds", Cases: 1}},
		}
	}

	t.Run("running week on Sunday is not complete", func(t *testing.T) {
		got, err := serviceAt(monday.Add(-time.Second), week(0, 0)).ListWeeks(t.Context(), 1)
		require.NoError(t, err)
		assert.False(t, got[0].Complete)
	})

	t.Run("week is complete from the next Monday in UTC", func(t *testing.T) {
		got, err := serviceAt(monday.In(time.FixedZone("west", -3600)), week(0, 0)).ListWeeks(t.Context(), 1)
		require.NoError(t, err)
		assert.True(t, got[0].Complete)
	})

	t.Run("49 messages give no message rates", func(t *testing.T) {
		got, err := serviceAt(monday, week(49, 50)).ListWeeks(t.Context(), 1)
		require.NoError(t, err)
		assert.Nil(t, got[0].WithoutHabitPerHundred)
		assert.Nil(t, got[0].Habits[0].PerHundredMessage)
		assert.Equal(t, rate(2), got[0].CommandsWithErrorsPerHundred)
	})

	t.Run("50 messages give message rates", func(t *testing.T) {
		got, err := serviceAt(monday, week(50, 49)).ListWeeks(t.Context(), 1)
		require.NoError(t, err)
		assert.Equal(t, rate(4), got[0].WithoutHabitPerHundred)
		assert.Equal(t, rate(2), got[0].Habits[0].PerHundredMessage)
		assert.Nil(t, got[0].CommandsWithErrorsPerHundred)
	})

	t.Run("rates are rounded to one decimal", func(t *testing.T) {
		got, err := serviceAt(monday, week(300, 70)).ListWeeks(t.Context(), 1)
		require.NoError(t, err)
		assert.Equal(t, rate(0.7), got[0].WithoutHabitPerHundred)
		assert.Equal(t, rate(0.3), got[0].Habits[0].PerHundredMessage)
		assert.Equal(t, rate(1.4), got[0].CommandsWithErrorsPerHundred)
	})
}

func validSuggestion() NewSuggestion {
	return NewSuggestion{
		Kind:      SuggestionNew,
		HabitText: HabitText{Name: "n", Definition: "d"},
		CaseIDs:   []string{"c1"},
		RunsFound: 1,
	}
}

func reviewRepo() *MockRepository {
	repo := repoWithHabits()
	repo.AddReviewFunc = func(_ context.Context, _ Review) ([]Suggestion, error) { return nil, nil }
	return repo
}

func addOne(t *testing.T, repo *MockRepository, suggestion NewSuggestion) error {
	t.Helper()
	_, err := NewService(repo).AddReview(t.Context(), Review{Until: time.Now(), Suggestions: []NewSuggestion{suggestion}})
	return err
}

func TestServiceAddReview(t *testing.T) {
	t.Run("without suggestions is stored", func(t *testing.T) {
		repo := reviewRepo()

		got, err := NewService(repo).AddReview(t.Context(), Review{Until: time.Now()})
		require.NoError(t, err)
		assert.Equal(t, []Suggestion{}, got)
		assert.Equal(t, []NewSuggestion{}, repo.AddReviewCalls()[0].Review.Suggestions)
	})

	t.Run("nil lists become empty", func(t *testing.T) {
		repo := reviewRepo()
		habit := "overbuilds"
		suggestion := validSuggestion()
		suggestion.Kind, suggestion.HabitID, suggestion.CaseIDs = SuggestionDefinition, &habit, nil

		require.NoError(t, addOne(t, repo, suggestion))
		stored := repo.AddReviewCalls()[0].Review.Suggestions[0]
		assert.Equal(t, []string{}, stored.CaseIDs)
		assert.Equal(t, []string{}, stored.Signs)
		assert.Equal(t, []string{}, stored.NotThis)
	})

	t.Run("missing time is rejected", func(t *testing.T) {
		_, err := NewService(reviewRepo()).AddReview(t.Context(), Review{})
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("unknown kind is rejected", func(t *testing.T) {
		suggestion := validSuggestion()
		suggestion.Kind = "other"

		require.ErrorIs(t, addOne(t, reviewRepo(), suggestion), domain.ErrValidation)
	})

	t.Run("new with a habit is rejected", func(t *testing.T) {
		habit := "overbuilds"
		suggestion := validSuggestion()
		suggestion.HabitID = &habit

		require.ErrorIs(t, addOne(t, reviewRepo(), suggestion), domain.ErrValidation)
	})

	t.Run("definition without a habit is rejected", func(t *testing.T) {
		suggestion := validSuggestion()
		suggestion.Kind = SuggestionDefinition

		require.ErrorIs(t, addOne(t, reviewRepo(), suggestion), domain.ErrValidation)
	})

	t.Run("definition of an unknown habit is rejected", func(t *testing.T) {
		habit := "nope"
		suggestion := validSuggestion()
		suggestion.Kind, suggestion.HabitID = SuggestionDefinition, &habit

		require.ErrorIs(t, addOne(t, reviewRepo(), suggestion), domain.ErrValidation)
	})

	t.Run("new without cases is rejected", func(t *testing.T) {
		suggestion := validSuggestion()
		suggestion.CaseIDs = nil

		require.ErrorIs(t, addOne(t, reviewRepo(), suggestion), domain.ErrValidation)
	})

	t.Run("500 cases are accepted", func(t *testing.T) {
		suggestion := validSuggestion()
		suggestion.CaseIDs = slices.Repeat([]string{"c"}, 500)

		require.NoError(t, addOne(t, reviewRepo(), suggestion))
	})

	t.Run("501 cases are rejected", func(t *testing.T) {
		suggestion := validSuggestion()
		suggestion.CaseIDs = slices.Repeat([]string{"c"}, 501)

		require.ErrorIs(t, addOne(t, reviewRepo(), suggestion), domain.ErrValidation)
	})

	t.Run("no runs are rejected", func(t *testing.T) {
		suggestion := validSuggestion()
		suggestion.RunsFound = 0

		require.ErrorIs(t, addOne(t, reviewRepo(), suggestion), domain.ErrValidation)
	})

	t.Run("long reason is rejected", func(t *testing.T) {
		suggestion := validSuggestion()
		suggestion.Reason = strings.Repeat("a", 2001)

		require.ErrorIs(t, addOne(t, reviewRepo(), suggestion), domain.ErrValidation)
	})

	t.Run("empty text is rejected", func(t *testing.T) {
		suggestion := validSuggestion()
		suggestion.Name = " "

		require.ErrorIs(t, addOne(t, reviewRepo(), suggestion), domain.ErrValidation)
	})
}

func TestServiceDecideSuggestion(t *testing.T) {
	decideRepo := func() *MockRepository {
		return &MockRepository{DecideSuggestionFunc: func(_ context.Context, id string, _ SuggestionDecision) (Suggestion, error) {
			return Suggestion{ID: id}, nil
		}}
	}

	t.Run("edited text reaches the repository with empty lists", func(t *testing.T) {
		repo := decideRepo()

		_, err := NewService(repo).DecideSuggestion(t.Context(), "s", SuggestionDecision{Approve: true, Text: &HabitText{Name: "n", Definition: "d"}})
		require.NoError(t, err)
		assert.Equal(t, &HabitText{Name: "n", Definition: "d", Signs: []string{}, NotThis: []string{}}, repo.DecideSuggestionCalls()[0].Decision.Text)
	})

	t.Run("text without approval is rejected", func(t *testing.T) {
		_, err := NewService(decideRepo()).DecideSuggestion(t.Context(), "s", SuggestionDecision{Text: &HabitText{Name: "n", Definition: "d"}})
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("invalid text is rejected", func(t *testing.T) {
		_, err := NewService(decideRepo()).DecideSuggestion(t.Context(), "s", SuggestionDecision{Approve: true, Text: &HabitText{}})
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("long reason is rejected", func(t *testing.T) {
		_, err := NewService(decideRepo()).DecideSuggestion(t.Context(), "s", SuggestionDecision{Reason: strings.Repeat("a", 2001)})
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("conflict is returned", func(t *testing.T) {
		repo := &MockRepository{DecideSuggestionFunc: func(_ context.Context, _ string, _ SuggestionDecision) (Suggestion, error) {
			return Suggestion{}, domain.ErrConflict
		}}

		_, err := NewService(repo).DecideSuggestion(t.Context(), "s", SuggestionDecision{})
		require.ErrorIs(t, err, domain.ErrConflict)
	})
}

func TestServiceSuggestionReads(t *testing.T) {
	t.Run("no suggestions is empty", func(t *testing.T) {
		repo := &MockRepository{ListSuggestionsFunc: func(_ context.Context, _ SuggestionStatus) ([]Suggestion, error) { return nil, nil }}

		got, err := NewService(repo).ListSuggestions(t.Context(), "")
		require.NoError(t, err)
		assert.Equal(t, []Suggestion{}, got)
	})

	t.Run("no cases is empty", func(t *testing.T) {
		repo := &MockRepository{SuggestionCasesFunc: func(_ context.Context, _ string) ([]Case, error) { return nil, nil }}

		got, err := NewService(repo).SuggestionCases(t.Context(), "s")
		require.NoError(t, err)
		assert.Equal(t, []Case{}, got)
	})

	t.Run("unknown suggestion is not found", func(t *testing.T) {
		repo := &MockRepository{GetSuggestionFunc: func(_ context.Context, _ string) (Suggestion, error) {
			return Suggestion{}, domain.ErrNotFound
		}}

		_, err := NewService(repo).GetSuggestion(t.Context(), "s")
		require.ErrorIs(t, err, domain.ErrNotFound)
	})

	t.Run("review state is returned", func(t *testing.T) {
		now := time.Now()
		repo := &MockRepository{ReviewStateFunc: func(_ context.Context) (ReviewState, error) { return ReviewState{Now: now}, nil }}

		got, err := NewService(repo).ReviewState(t.Context())
		require.NoError(t, err)
		assert.Equal(t, ReviewState{Now: now}, got)
	})
}

func TestServiceCaseTotals(t *testing.T) {
	t.Run("no habits is an empty list", func(t *testing.T) {
		repo := &MockRepository{CaseTotalsFunc: func(context.Context) (CaseTotals, error) {
			return CaseTotals{WithoutHabit: 4}, nil
		}}

		got, err := NewService(repo).CaseTotals(t.Context())

		require.NoError(t, err)
		assert.Equal(t, CaseTotals{Habits: []HabitTotal{}, WithoutHabit: 4}, got)
	})

	t.Run("a repository error is returned", func(t *testing.T) {
		repo := &MockRepository{CaseTotalsFunc: func(context.Context) (CaseTotals, error) {
			return CaseTotals{}, domain.Error(domain.ErrInternal, "down")
		}}

		_, err := NewService(repo).CaseTotals(t.Context())

		require.ErrorIs(t, err, domain.ErrInternal)
	})
}

func TestSlug(t *testing.T) {
	t.Run("joins the words of a name with hyphens", func(t *testing.T) {
		assert.Equal(t, "skips-the-tests-again-2", Slug("  Skips the Tests, again! (2) "))
	})

	t.Run("is empty for a name of separators", func(t *testing.T) {
		assert.Empty(t, Slug(" !- ?"))
	})
}

func TestTitleKey(t *testing.T) {
	t.Run("ignores case and extra white space", func(t *testing.T) {
		assert.Equal(t, "skips the tests", TitleKey("  Skips \t THE\n\ntests "))
	})

	t.Run("ignores punctuation at the end", func(t *testing.T) {
		assert.Equal(t, TitleKey("Skips the tests"), TitleKey("Skips the tests ?!."))
	})

	t.Run("keeps signs that tell titles apart", func(t *testing.T) {
		assert.NotEqual(t, TitleKey("C"), TitleKey("C++"))
	})

	t.Run("keeps titles in a non-Latin script apart", func(t *testing.T) {
		assert.NotEqual(t, TitleKey("Пропускает тесты"), TitleKey("テストを省く"))
	})
}
