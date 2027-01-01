package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/habits"
)

const missingID = "00000000-0000-0000-0000-000000000000"

func newCase(session string, at time.Time, habit string) habits.NewCase {
	c := habits.NewCase{
		Moment: habits.Moment{
			Machine:   "m1",
			Project:   "p",
			Session:   session,
			At:        at,
			Asked:     "asked \"x\"",
			Did:       "did",
			Said:      "said",
			User:      "user",
			Afterward: "after",
		},
		Verdict: habits.VerdictCounted,
	}
	if habit != "" {
		c.HabitID = &habit
	}
	return c
}

func listAll(ctx context.Context, t *testing.T, repo *Repository) []habits.Case {
	t.Helper()
	list, err := repo.ListCases(ctx, habits.CaseFilter{Limit: 100})
	require.NoError(t, err)
	return list
}

func currentMonday() time.Time {
	now := time.Now().UTC()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	return today.AddDate(0, 0, -((int(today.Weekday()) + 6) % 7))
}

func TestRepositoryHabits(t *testing.T) {
	t.Run("lists the seeded habits by position", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)

		list, err := repo.ListHabits(ctx)
		require.NoError(t, err)
		ids := make([]string, 0, len(list))
		for _, h := range list {
			ids = append(ids, h.ID)
		}
		assert.Equal(t, []string{
			"drops-stated-instructions", "ignores-what-exists", "wrong-form", "overbuilds",
			"patches-instead-of-structure", "misreads-the-request", "claims-without-checking",
		}, ids)
		assert.Equal(t, 1, list[0].Position)
		assert.Equal(t, "Delivers in the wrong form", list[2].Name)
		assert.Len(t, list[0].Signs, 4)
		assert.Len(t, list[0].NotThis, 3)
		assert.NotContains(t, list[0].Signs[0], ".;")
	})

	t.Run("updates the text", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		text := habits.HabitText{Name: "n", Definition: "d", Signs: []string{`a, "b"`}, NotThis: []string{}}

		got, err := repo.UpdateHabit(ctx, "overbuilds", text)
		require.NoError(t, err)
		assert.Equal(t, "n", got.Name)
		assert.Equal(t, "d", got.Definition)
		assert.Equal(t, text.Signs, got.Signs)
		assert.Equal(t, []string{}, got.NotThis)
		assert.Equal(t, 4, got.Position)
	})

	t.Run("unknown habit is not found", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)

		_, err := repo.UpdateHabit(ctx, "nope", habits.HabitText{Signs: []string{}, NotThis: []string{}})
		require.ErrorIs(t, err, domain.ErrNotFound)
	})
}

func TestRepositoryAddCases(t *testing.T) {
	at := time.Date(2026, 1, 1, 10, 0, 0, 123456000, time.UTC)

	t.Run("stores every field", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		n := newCase("s1", at, "overbuilds")
		second := "wrong-form"
		n.SecondHabitID = &second

		created, err := repo.AddCases(ctx, []habits.NewCase{n})
		require.NoError(t, err)
		assert.Equal(t, 1, created)

		got := listAll(ctx, t, repo)[0]
		assert.NotEmpty(t, got.ID)
		assert.False(t, got.CreatedAt.IsZero())
		assert.Nil(t, got.DecidedAt)
		assert.True(t, got.At.Equal(at))
		got.At = at
		assert.Equal(t, n, got.NewCase)
	})

	t.Run("a NUL character does not fail the batch", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		n := newCase("s1", at, "")
		n.User = "be\x00fore"

		created, err := habits.NewService(repo).AddCases(ctx, []habits.NewCase{n, newCase("s2", at, "")})
		require.NoError(t, err)
		assert.Equal(t, 2, created)
		list, err := repo.ListCases(ctx, habits.CaseFilter{Limit: 100})
		require.NoError(t, err)
		users := []string{list[0].User, list[1].User}
		assert.ElementsMatch(t, []string{"before", "user"}, users)
	})

	t.Run("is idempotent also within one batch", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		n := newCase("s1", at, "overbuilds")

		created, err := repo.AddCases(ctx, []habits.NewCase{n, n})
		require.NoError(t, err)
		assert.Equal(t, 1, created)

		created, err = repo.AddCases(ctx, []habits.NewCase{n, newCase("s2", at, "")})
		require.NoError(t, err)
		assert.Equal(t, 1, created)
		assert.Len(t, listAll(ctx, t, repo), 2)
	})

	t.Run("leaves a decided case as it is", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		n := newCase("s1", at, "overbuilds")
		_, err := repo.AddCases(ctx, []habits.NewCase{n})
		require.NoError(t, err)
		decided, err := repo.DecideCase(ctx, listAll(ctx, t, repo)[0].ID, habits.Decision{Verdict: habits.VerdictNotCorrection})
		require.NoError(t, err)

		n.User = "changed"
		created, err := repo.AddCases(ctx, []habits.NewCase{n})
		require.NoError(t, err)
		assert.Zero(t, created)
		assert.Equal(t, decided, listAll(ctx, t, repo)[0])
	})
}

func TestRepositoryListCases(t *testing.T) {
	base := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	seed := func(t *testing.T) (context.Context, *Repository) {
		t.Helper()
		ctx := t.Context()
		repo := setup(ctx, t)
		no := newCase("s3", base.Add(2*time.Hour), "")
		no.Verdict = habits.VerdictNotCorrection
		_, err := repo.AddCases(ctx, []habits.NewCase{
			newCase("s1", base, "overbuilds"),
			newCase("s2", base.Add(time.Hour), ""),
			no,
		})
		require.NoError(t, err)
		return ctx, repo
	}
	sessions := func(t *testing.T, ctx context.Context, repo *Repository, f habits.CaseFilter) []string {
		t.Helper()
		list, err := repo.ListCases(ctx, f)
		require.NoError(t, err)
		out := make([]string, 0, len(list))
		for _, c := range list {
			out = append(out, c.Session)
		}
		return out
	}

	t.Run("newest first", func(t *testing.T) {
		ctx, repo := seed(t)
		assert.Equal(t, []string{"s3", "s2", "s1"}, sessions(t, ctx, repo, habits.CaseFilter{Limit: 100}))
	})

	t.Run("by habit", func(t *testing.T) {
		ctx, repo := seed(t)
		habit := "overbuilds"
		assert.Equal(t, []string{"s1"}, sessions(t, ctx, repo, habits.CaseFilter{HabitID: &habit, Limit: 100}))
	})

	t.Run("without habit", func(t *testing.T) {
		ctx, repo := seed(t)
		assert.Equal(t, []string{"s3", "s2"}, sessions(t, ctx, repo, habits.CaseFilter{NoHabit: true, Limit: 100}))
	})

	t.Run("by verdict", func(t *testing.T) {
		ctx, repo := seed(t)
		assert.Equal(t, []string{"s2", "s1"}, sessions(t, ctx, repo, habits.CaseFilter{Verdict: habits.VerdictCounted, Limit: 100}))
	})

	t.Run("before and limit", func(t *testing.T) {
		ctx, repo := seed(t)
		before := base.Add(2 * time.Hour)
		assert.Equal(t, []string{"s2"}, sessions(t, ctx, repo, habits.CaseFilter{Before: &before, Limit: 1}))
	})
}

func TestRepositoryDecideCase(t *testing.T) {
	t.Run("decides and decides again", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		n := newCase("s1", time.Now(), "overbuilds")
		second := "wrong-form"
		n.SecondHabitID = &second
		_, err := repo.AddCases(ctx, []habits.NewCase{n})
		require.NoError(t, err)
		id := listAll(ctx, t, repo)[0].ID

		habit := "misreads-the-request"
		got, err := repo.DecideCase(ctx, id, habits.Decision{HabitID: &habit, Verdict: habits.VerdictCounted})
		require.NoError(t, err)
		assert.Equal(t, &habit, got.HabitID)
		assert.Nil(t, got.SecondHabitID)
		assert.NotNil(t, got.DecidedAt)

		got, err = repo.DecideCase(ctx, id, habits.Decision{Verdict: habits.VerdictNotCorrection})
		require.NoError(t, err)
		assert.Nil(t, got.HabitID)
		assert.Equal(t, habits.VerdictNotCorrection, got.Verdict)
	})

	t.Run("unknown case is not found", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)

		_, err := repo.DecideCase(ctx, missingID, habits.Decision{Verdict: habits.VerdictCounted})
		require.ErrorIs(t, err, domain.ErrNotFound)
	})

	t.Run("malformed id is not found", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)

		_, err := repo.DecideCase(ctx, "nope", habits.Decision{Verdict: habits.VerdictCounted})
		require.ErrorIs(t, err, domain.ErrNotFound)
	})
}

func TestRepositoryWeeks(t *testing.T) {
	t.Run("returns empty weeks with every habit", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)

		weeks, err := repo.ListWeeks(ctx, 3)
		require.NoError(t, err)
		require.Len(t, weeks, 3)
		monday := currentMonday()
		assert.Equal(t, monday.AddDate(0, 0, -14).Format(time.DateOnly), weeks[0].Start)
		assert.Equal(t, monday.Format(time.DateOnly), weeks[2].Start)
		assert.Zero(t, weeks[0].Messages)
		assert.Zero(t, weeks[0].Corrections)
		require.Len(t, weeks[0].Habits, 7)
		assert.Equal(t, habits.HabitCount{HabitID: "drops-stated-instructions"}, weeks[0].Habits[0])
	})

	t.Run("splits days and cases between Sunday and Monday", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		monday := currentMonday()
		sunday := monday.AddDate(0, 0, -1)
		day := func(session string, d time.Time, n int) habits.SessionDay {
			return habits.SessionDay{Machine: "m", Project: "p", Session: session, Day: d.Format(time.DateOnly), Messages: n, Commands: 2 * n, FailedCommands: n}
		}
		_, err := repo.StoreSessionDays(ctx, []habits.SessionDay{day("a", sunday, 1), day("b", sunday, 2), day("a", monday, 5)})
		require.NoError(t, err)
		no := newCase("no", monday, "")
		no.Verdict = habits.VerdictNotCorrection
		_, err = repo.AddCases(ctx, []habits.NewCase{
			newCase("last", monday.Add(-time.Second).In(time.FixedZone("east", 3600)), "overbuilds"),
			newCase("first", monday, "overbuilds"),
			newCase("free", monday, ""),
			no,
		})
		require.NoError(t, err)

		weeks, err := repo.ListWeeks(ctx, 2)
		require.NoError(t, err)
		require.Len(t, weeks, 2)
		assert.Equal(t, []int{3, 6, 3, 1, 0}, []int{weeks[0].Messages, weeks[0].Commands, weeks[0].FailedCommands, weeks[0].Corrections, weeks[0].WithoutHabit})
		assert.Equal(t, []int{5, 10, 5, 2, 1}, []int{weeks[1].Messages, weeks[1].Commands, weeks[1].FailedCommands, weeks[1].Corrections, weeks[1].WithoutHabit})
		assert.Equal(t, habits.HabitCount{HabitID: "overbuilds", Cases: 1}, weeks[0].Habits[3])
		assert.Equal(t, habits.HabitCount{HabitID: "overbuilds", Cases: 1}, weeks[1].Habits[3])
	})

	t.Run("upsert overwrites and the last duplicate wins", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		d := habits.SessionDay{Machine: "m", Project: "p", Session: "s", Day: currentMonday().Format(time.DateOnly), Messages: 1}
		stored, err := repo.StoreSessionDays(ctx, []habits.SessionDay{d})
		require.NoError(t, err)
		assert.Equal(t, 1, stored)

		first, last := d, d
		first.Messages = 7
		last.Messages = 9
		stored, err = repo.StoreSessionDays(ctx, []habits.SessionDay{first, last})
		require.NoError(t, err)
		assert.Equal(t, 1, stored)

		weeks, err := repo.ListWeeks(ctx, 1)
		require.NoError(t, err)
		assert.Equal(t, 9, weeks[0].Messages)
	})
}
