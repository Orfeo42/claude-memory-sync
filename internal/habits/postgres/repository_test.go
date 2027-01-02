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
			"drops-stated-instructions", "ignores-what-exists", "ships-unchecked-layout", "leaves-work-manual",
			"changes-one-place", "retries-after-rejection", "wrong-form", "overbuilds",
			"patches-instead-of-structure", "misreads-the-request", "claims-without-checking",
		}, ids)
		assert.Equal(t, 1, list[0].Position)
		assert.Equal(t, "Delivers in the wrong form", list[6].Name)
		assert.Len(t, list[0].Signs, 4)
		assert.Len(t, list[0].NotThis, 3)
		assert.NotContains(t, list[0].Signs[0], ".;")
		assert.NotEmpty(t, list[0].Instead)
		assert.NotEmpty(t, list[1].Instead)
		assert.NotEmpty(t, list[2].Instead)
		assert.NotEmpty(t, list[3].Instead)
		assert.NotEmpty(t, list[4].Instead)
		assert.NotEmpty(t, list[5].Instead)
		assert.NotEmpty(t, list[6].Instead)
		assert.NotEmpty(t, list[7].Instead)
		assert.NotEmpty(t, list[8].Instead)
		assert.NotEmpty(t, list[9].Instead)
		assert.NotEmpty(t, list[10].Instead)
		assert.Contains(t, list[6].Instead, "the user's name")
	})

	t.Run("updates the text", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		text := habits.HabitText{Name: "n", Definition: "d", Instead: "i", Signs: []string{`a, "b"`}, NotThis: []string{}}

		got, err := repo.UpdateHabit(ctx, "overbuilds", text)
		require.NoError(t, err)
		assert.Equal(t, "n", got.Name)
		assert.Equal(t, "d", got.Definition)
		assert.Equal(t, "i", got.Instead)
		list, err := repo.ListHabits(ctx)
		require.NoError(t, err)
		assert.Equal(t, "i", list[7].Instead)
		assert.Equal(t, text.Signs, got.Signs)
		assert.Equal(t, []string{}, got.NotThis)
		assert.Equal(t, 8, got.Position)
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
		before := habits.CaseCursor{At: base.Add(2 * time.Hour), ID: missingID}
		assert.Equal(t, []string{"s2"}, sessions(t, ctx, repo, habits.CaseFilter{Before: &before, Limit: 1}))
	})

	t.Run("two cases with the same time on a page border are both listed", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		_, err := repo.AddCases(ctx, []habits.NewCase{newCase("s1", base, ""), newCase("s2", base, "")})
		require.NoError(t, err)

		first, err := repo.ListCases(ctx, habits.CaseFilter{Limit: 1})
		require.NoError(t, err)
		require.Len(t, first, 1)
		second, err := repo.ListCases(ctx, habits.CaseFilter{Before: &habits.CaseCursor{At: first[0].At, ID: first[0].ID}, Limit: 1})
		require.NoError(t, err)
		require.Len(t, second, 1)
		assert.ElementsMatch(t, []string{"s1", "s2"}, []string{first[0].Session, second[0].Session})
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

func TestRepositoryDeleteCase(t *testing.T) {
	at := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	seed := func(ctx context.Context, t *testing.T, n habits.NewCase) (*Repository, string) {
		t.Helper()
		repo := setup(ctx, t)
		_, err := repo.AddCases(ctx, []habits.NewCase{n})
		require.NoError(t, err)
		id := listAll(ctx, t, repo)[0].ID
		require.NoError(t, repo.DeleteCase(ctx, id))
		return repo, id
	}

	t.Run("deletes only that case", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		_, err := repo.AddCases(ctx, []habits.NewCase{newCase("s1", at, ""), newCase("s2", at.Add(time.Hour), "")})
		require.NoError(t, err)
		list := listAll(ctx, t, repo)

		require.NoError(t, repo.DeleteCase(ctx, list[0].ID))
		assert.Equal(t, list[1:], listAll(ctx, t, repo))
	})

	t.Run("unknown case is not found", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)

		require.ErrorIs(t, repo.DeleteCase(ctx, missingID), domain.ErrNotFound)
	})

	t.Run("malformed id is not found", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)

		require.ErrorIs(t, repo.DeleteCase(ctx, "nope"), domain.ErrNotFound)
	})

	t.Run("keeps an emptied row with a deletion date", func(t *testing.T) {
		n := newCase("s1", at, "overbuilds")
		second := "wrong-form"
		n.SecondHabitID = &second
		ctx := t.Context()
		_, id := seed(ctx, t, n)

		var row struct {
			Asked         string     `db:"asked"`
			Did           string     `db:"did"`
			Said          string     `db:"said"`
			User          string     `db:"user_message"`
			Afterward     string     `db:"afterward"`
			HabitID       *string    `db:"habit_id"`
			SecondHabitID *string    `db:"second_habit_id"`
			DecidedAt     *time.Time `db:"decided_at"`
			DeletedAt     *time.Time `db:"deleted_at"`
		}
		query, args, err := testDB.BindNamed(`SELECT asked, did, said, user_message, afterward, habit_id, second_habit_id, decided_at, deleted_at
FROM habit_cases WHERE id = CAST(:id AS uuid)`, deleteCaseArgs{ID: id})
		require.NoError(t, err)
		require.NoError(t, testDB.GetContext(ctx, &row, query, args...))
		assert.Empty(t, row.Asked)
		assert.Empty(t, row.Did)
		assert.Empty(t, row.Said)
		assert.Empty(t, row.User)
		assert.Empty(t, row.Afterward)
		assert.Nil(t, row.HabitID)
		assert.Nil(t, row.SecondHabitID)
		assert.Nil(t, row.DecidedAt)
		assert.NotNil(t, row.DeletedAt)
	})

	t.Run("is not added again", func(t *testing.T) {
		n := newCase("s1", at, "overbuilds")
		ctx := t.Context()
		repo, _ := seed(ctx, t, n)

		created, err := repo.AddCases(ctx, []habits.NewCase{n})
		require.NoError(t, err)
		assert.Zero(t, created)
		assert.Empty(t, listAll(ctx, t, repo))
	})

	t.Run("cannot be decided", func(t *testing.T) {
		ctx := t.Context()
		repo, id := seed(ctx, t, newCase("s1", at, "overbuilds"))

		_, err := repo.DecideCase(ctx, id, habits.Decision{Verdict: habits.VerdictCounted})
		require.ErrorIs(t, err, domain.ErrNotFound)
	})

	t.Run("cannot be deleted twice", func(t *testing.T) {
		ctx := t.Context()
		repo, id := seed(ctx, t, newCase("s1", at, "overbuilds"))

		require.ErrorIs(t, repo.DeleteCase(ctx, id), domain.ErrNotFound)
	})

	t.Run("is not counted in the weeks", func(t *testing.T) {
		ctx := t.Context()
		repo, _ := seed(ctx, t, newCase("s1", currentMonday(), "overbuilds"))

		weeks, err := repo.ListWeeks(ctx, 1)
		require.NoError(t, err)
		assert.Zero(t, weeks[0].Corrections)
		assert.Zero(t, weeks[0].WithoutHabit)
		assert.Equal(t, habits.HabitCount{HabitID: "overbuilds"}, weeks[0].Habits[7])
	})

	t.Run("is removed with its session and not counted", func(t *testing.T) {
		ctx := t.Context()
		repo, _ := seed(ctx, t, newCase("s1", at, "overbuilds"))

		deleted, err := repo.DeleteSessionData(ctx, []habits.SessionScope{{Project: "p"}})
		require.NoError(t, err)
		assert.Zero(t, deleted)
		var rows int
		require.NoError(t, testDB.GetContext(ctx, &rows, "SELECT count(*) FROM habit_cases"))
		assert.Zero(t, rows)
	})
}

func TestRepositoryDeleteSessionData(t *testing.T) {
	at := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	source := func(machine, project, session string) habits.SessionScope {
		return habits.SessionScope{Machine: machine, Project: project, Session: session}
	}
	seed := func(t *testing.T) (context.Context, *Repository) {
		t.Helper()
		ctx := t.Context()
		repo := setup(ctx, t)
		moment := func(machine, project, session string, at time.Time) habits.NewCase {
			c := newCase(session, at, "")
			c.Machine = machine
			c.Project = project
			return c
		}
		_, err := repo.AddCases(ctx, []habits.NewCase{
			moment("m1", "p", "s1", at),
			moment("m1", "p", "s1", at.Add(time.Minute)),
			moment("m1", "p", "s2", at),
			moment("m2", "p", "s1", at),
			moment("m1", "other", "s1", at),
		})
		require.NoError(t, err)
		day := func(machine, project, session string) habits.SessionDay {
			return habits.SessionDay{Machine: machine, Project: project, Session: session, Day: "2026-01-01", Messages: 1}
		}
		_, err = repo.StoreSessionDays(ctx, []habits.SessionDay{
			day("m1", "p", "s1"), day("m1", "p", "s2"), day("m2", "p", "s1"), day("m1", "other", "s1"),
		})
		require.NoError(t, err)
		return ctx, repo
	}
	caseSources := func(ctx context.Context, t *testing.T, repo *Repository) []habits.SessionScope {
		t.Helper()
		list := listAll(ctx, t, repo)
		out := make([]habits.SessionScope, 0, len(list))
		for _, c := range list {
			out = append(out, source(c.Machine, c.Project, c.Session))
		}
		return out
	}
	daySources := func(ctx context.Context, t *testing.T) []habits.SessionScope {
		t.Helper()
		var rows []struct {
			Machine string `db:"machine"`
			Project string `db:"project"`
			Session string `db:"session"`
		}
		require.NoError(t, testDB.SelectContext(ctx, &rows, "SELECT machine, project, session FROM session_days"))
		out := make([]habits.SessionScope, 0, len(rows))
		for _, row := range rows {
			out = append(out, source(row.Machine, row.Project, row.Session))
		}
		return out
	}

	t.Run("one session", func(t *testing.T) {
		ctx, repo := seed(t)

		deleted, err := repo.DeleteSessionData(ctx, []habits.SessionScope{source("m1", "p", "s1")})
		require.NoError(t, err)
		assert.Equal(t, 2, deleted)
		left := []habits.SessionScope{source("m1", "p", "s2"), source("m2", "p", "s1"), source("m1", "other", "s1")}
		assert.ElementsMatch(t, left, caseSources(ctx, t, repo))
		assert.ElementsMatch(t, left, daySources(ctx, t))
	})

	t.Run("a whole project on all machines", func(t *testing.T) {
		ctx, repo := seed(t)

		deleted, err := repo.DeleteSessionData(ctx, []habits.SessionScope{source("", "p", "")})
		require.NoError(t, err)
		assert.Equal(t, 4, deleted)
		left := []habits.SessionScope{source("m1", "other", "s1")}
		assert.Equal(t, left, caseSources(ctx, t, repo))
		assert.Equal(t, left, daySources(ctx, t))
	})

	t.Run("two sessions in one call", func(t *testing.T) {
		ctx, repo := seed(t)

		deleted, err := repo.DeleteSessionData(ctx, []habits.SessionScope{source("m1", "p", "s1"), source("m1", "p", "s2")})
		require.NoError(t, err)
		assert.Equal(t, 3, deleted)
		left := []habits.SessionScope{source("m2", "p", "s1"), source("m1", "other", "s1")}
		assert.ElementsMatch(t, left, caseSources(ctx, t, repo))
		assert.ElementsMatch(t, left, daySources(ctx, t))
	})

	t.Run("a whole project next to a session of another project", func(t *testing.T) {
		ctx, repo := seed(t)

		deleted, err := repo.DeleteSessionData(ctx, []habits.SessionScope{source("", "p", ""), source("m1", "other", "s1")})
		require.NoError(t, err)
		assert.Equal(t, 5, deleted)
		assert.Empty(t, caseSources(ctx, t, repo))
		assert.Empty(t, daySources(ctx, t))
	})

	t.Run("overlapping scopes count a case once", func(t *testing.T) {
		ctx, repo := seed(t)

		deleted, err := repo.DeleteSessionData(ctx, []habits.SessionScope{source("", "p", ""), source("m1", "p", "s1")})
		require.NoError(t, err)
		assert.Equal(t, 4, deleted)
	})

	t.Run("unknown source deletes nothing", func(t *testing.T) {
		ctx, repo := seed(t)

		deleted, err := repo.DeleteSessionData(ctx, []habits.SessionScope{source("", "nope", "")})
		require.NoError(t, err)
		assert.Zero(t, deleted)
		assert.Len(t, caseSources(ctx, t, repo), 5)
		assert.Len(t, daySources(ctx, t), 4)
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
		require.Len(t, weeks[0].Habits, 11)
		assert.Equal(t, habits.HabitCount{HabitID: "drops-stated-instructions"}, weeks[0].Habits[0])
	})

	t.Run("splits days and cases between Sunday and Monday", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		monday := currentMonday()
		sunday := monday.AddDate(0, 0, -1)
		day := func(session string, d time.Time, n int) habits.SessionDay {
			return habits.SessionDay{Machine: "m", Project: "p", Session: session, Day: d.Format(time.DateOnly), Messages: n, Commands: 2 * n, CommandsWithErrors: n}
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
		assert.Equal(t, []int{3, 6, 3, 1, 0}, []int{weeks[0].Messages, weeks[0].Commands, weeks[0].CommandsWithErrors, weeks[0].Corrections, weeks[0].WithoutHabit})
		assert.Equal(t, []int{5, 10, 5, 2, 1}, []int{weeks[1].Messages, weeks[1].Commands, weeks[1].CommandsWithErrors, weeks[1].Corrections, weeks[1].WithoutHabit})
		assert.Equal(t, habits.HabitCount{HabitID: "overbuilds", Cases: 1}, weeks[0].Habits[7])
		assert.Equal(t, habits.HabitCount{HabitID: "overbuilds", Cases: 1}, weeks[1].Habits[7])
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
