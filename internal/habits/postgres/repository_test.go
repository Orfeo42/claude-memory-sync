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
		assert.Equal(t, "Right content, but badly presented", list[6].Name)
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

	t.Run("the title of another habit is a conflict and changes nothing", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		before, err := repo.ListHabits(ctx)
		require.NoError(t, err)

		_, err = repo.UpdateHabit(ctx, "overbuilds", suggestedText("  right   CONTENT, but badly  presented "))

		require.ErrorIs(t, err, domain.ErrConflict)
		assert.Equal(t, "another habit already has this title", domain.UserMessage(err))
		after, err := repo.ListHabits(ctx)
		require.NoError(t, err)
		assert.Equal(t, before, after)
	})

	t.Run("a habit keeps its own title in another case", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)

		got, err := repo.UpdateHabit(ctx, "wrong-form", suggestedText("RIGHT content, but badly presented"))

		require.NoError(t, err)
		assert.Equal(t, "RIGHT content, but badly presented", got.Name)
	})

	t.Run("two habits take two different non-Latin titles", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		_, err := repo.UpdateHabit(ctx, "overbuilds", suggestedText("Пропускает тесты"))
		require.NoError(t, err)

		got, err := repo.UpdateHabit(ctx, "wrong-form", suggestedText("テストを省く"))

		require.NoError(t, err)
		assert.Equal(t, "テストを省く", got.Name)
	})

	t.Run("titles that differ only in signs both exist", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		_, err := repo.UpdateHabit(ctx, "overbuilds", suggestedText("C"))
		require.NoError(t, err)

		got, err := repo.UpdateHabit(ctx, "wrong-form", suggestedText("C++"))

		require.NoError(t, err)
		assert.Equal(t, "C++", got.Name)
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

	t.Run("a habit added by an approval is missing in the week it was added and before", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		stored := addSuggestion(ctx, t, repo, newHabitSuggestion("Added", []string{missingID}))
		_, err := repo.DecideSuggestion(ctx, stored.ID, habits.SuggestionDecision{Approve: true})
		require.NoError(t, err)

		weeks, err := repo.ListWeeks(ctx, 3)
		require.NoError(t, err)
		require.Len(t, weeks, 3)
		added := habits.HabitCount{HabitID: "added"}
		require.Len(t, weeks[0].Habits, 11)
		assert.NotContains(t, weeks[0].Habits, added)
		require.Len(t, weeks[1].Habits, 11)
		assert.NotContains(t, weeks[1].Habits, added)
		require.Len(t, weeks[2].Habits, 11)
		assert.NotContains(t, weeks[2].Habits, added)
	})

	t.Run("a habit is in every week that started at or after its creation", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		lastMonday := currentMonday().AddDate(0, 0, -7)
		_, err := testDB.NamedExecContext(ctx, "UPDATE habits SET created_at = :created_at WHERE id = 'overbuilds'",
			habitRow{CreatedAt: lastMonday})
		require.NoError(t, err)

		weeks, err := repo.ListWeeks(ctx, 3)
		require.NoError(t, err)
		require.Len(t, weeks, 3)
		overbuilds := habits.HabitCount{HabitID: "overbuilds"}
		assert.NotContains(t, weeks[0].Habits, overbuilds)
		assert.Contains(t, weeks[1].Habits, overbuilds)
		assert.Contains(t, weeks[2].Habits, overbuilds)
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

func suggestedText(name string) habits.HabitText {
	return habits.HabitText{Name: name, Definition: "d", Instead: "i", Signs: []string{`a, "b"`}, NotThis: []string{}}
}

func addSuggestion(ctx context.Context, t *testing.T, repo *Repository, suggestion habits.NewSuggestion) habits.Suggestion {
	t.Helper()
	list, err := repo.AddReview(ctx, habits.Review{Until: time.Now(), Suggestions: []habits.NewSuggestion{suggestion}})
	require.NoError(t, err)
	require.Len(t, list, 1)
	return list[0]
}

func newHabitSuggestion(name string, caseIDs []string) habits.NewSuggestion {
	return habits.NewSuggestion{Kind: habits.SuggestionNew, HabitText: suggestedText(name), Reason: "r", CaseIDs: caseIDs, RunsFound: 2}
}

func definitionSuggestion(habit string) habits.NewSuggestion {
	return habits.NewSuggestion{Kind: habits.SuggestionDefinition, HabitID: &habit, HabitText: suggestedText("better"), Reason: "r", CaseIDs: []string{}, RunsFound: 1}
}

func casesBySession(ctx context.Context, t *testing.T, repo *Repository) map[string]habits.Case {
	t.Helper()
	bySession := map[string]habits.Case{}
	for _, c := range listAll(ctx, t, repo) {
		bySession[c.Session] = c
	}
	return bySession
}

func TestRepositorySortedHabit(t *testing.T) {
	at := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)

	t.Run("is the incoming habit and survives a decision", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		_, err := repo.AddCases(ctx, []habits.NewCase{newCase("s", at, "overbuilds")})
		require.NoError(t, err)
		habit := "wrong-form"

		got, err := repo.DecideCase(ctx, listAll(ctx, t, repo)[0].ID, habits.Decision{HabitID: &habit, Verdict: habits.VerdictCounted})
		require.NoError(t, err)
		require.NotNil(t, got.SortedHabitID)
		assert.Equal(t, "overbuilds", *got.SortedHabitID)
		require.NotNil(t, got.SortedVerdict)
		assert.Equal(t, habits.VerdictCounted, *got.SortedVerdict)
	})

	t.Run("keeps that the model saw no correction", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		added := newCase("s", at, "overbuilds")
		added.HabitID, added.Verdict = nil, habits.VerdictNotCorrection
		_, err := repo.AddCases(ctx, []habits.NewCase{added})
		require.NoError(t, err)

		got, err := repo.DecideCase(ctx, listAll(ctx, t, repo)[0].ID, habits.Decision{Verdict: habits.VerdictNotCorrection})
		require.NoError(t, err)
		require.NotNil(t, got.SortedVerdict)
		assert.Equal(t, habits.VerdictNotCorrection, *got.SortedVerdict)
	})
}

func TestRepositoryReviews(t *testing.T) {
	t.Run("no review has no last time", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)

		got, err := repo.ReviewState(ctx)
		require.NoError(t, err)
		assert.Nil(t, got.LastUntil)
		assert.WithinDuration(t, time.Now(), got.Now, time.Minute)
	})

	t.Run("without suggestions still stores the review", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		until := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)

		list, err := repo.AddReview(ctx, habits.Review{Until: until, Suggestions: []habits.NewSuggestion{}})
		require.NoError(t, err)
		assert.Empty(t, list)
		got, err := repo.ReviewState(ctx)
		require.NoError(t, err)
		require.NotNil(t, got.LastUntil)
		assert.True(t, until.Equal(*got.LastUntil))
	})

	t.Run("with suggestions stores every field", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)

		stored := addSuggestion(ctx, t, repo, newHabitSuggestion("New one", []string{missingID}))

		got, err := repo.GetSuggestion(ctx, stored.ID)
		require.NoError(t, err)
		assert.Equal(t, stored, got)
		assert.Equal(t, newHabitSuggestion("New one", []string{missingID}), got.NewSuggestion)
		assert.Equal(t, habits.SuggestionPending, got.Status)
		assert.Nil(t, got.DecidedAt)
	})

	t.Run("a suggestion is based on the review time", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		until := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)

		list, err := repo.AddReview(ctx, habits.Review{Until: until, Suggestions: []habits.NewSuggestion{definitionSuggestion("overbuilds")}})
		require.NoError(t, err)
		require.Len(t, list, 1)
		assert.True(t, until.Equal(list[0].BasedOn), list[0].BasedOn)
		got, err := repo.GetSuggestion(ctx, list[0].ID)
		require.NoError(t, err)
		assert.True(t, until.Equal(got.BasedOn), got.BasedOn)
	})

	t.Run("malformed case id is a validation error", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)

		_, err := repo.AddReview(ctx, habits.Review{Until: time.Now(), Suggestions: []habits.NewSuggestion{newHabitSuggestion("n", []string{"nope"})}})
		require.ErrorIs(t, err, domain.ErrValidation)
		state, err := repo.ReviewState(ctx)
		require.NoError(t, err)
		assert.Nil(t, state.LastUntil)
	})

	t.Run("lists newest first and by status", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		older := addSuggestion(ctx, t, repo, definitionSuggestion("overbuilds"))
		newer := addSuggestion(ctx, t, repo, definitionSuggestion("wrong-form"))
		_, err := repo.DecideSuggestion(ctx, older.ID, habits.SuggestionDecision{Reason: "no"})
		require.NoError(t, err)

		all, err := repo.ListSuggestions(ctx, "")
		require.NoError(t, err)
		require.Len(t, all, 2)
		assert.Equal(t, newer.ID, all[0].ID)
		pending, err := repo.ListSuggestions(ctx, habits.SuggestionPending)
		require.NoError(t, err)
		require.Len(t, pending, 1)
		assert.Equal(t, newer.ID, pending[0].ID)
	})

	t.Run("unknown suggestion is not found", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)

		_, err := repo.GetSuggestion(ctx, missingID)
		require.ErrorIs(t, err, domain.ErrNotFound)
		_, err = repo.SuggestionCases(ctx, missingID)
		require.ErrorIs(t, err, domain.ErrNotFound)
		_, err = repo.DecideSuggestion(ctx, missingID, habits.SuggestionDecision{Approve: true})
		require.ErrorIs(t, err, domain.ErrNotFound)
		_, err = repo.DecideSuggestion(ctx, "nope", habits.SuggestionDecision{})
		require.ErrorIs(t, err, domain.ErrNotFound)
	})

	t.Run("lists the cases that are not deleted, newest first", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		at := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
		_, err := repo.AddCases(ctx, []habits.NewCase{
			newCase("old", at, ""), newCase("new", at.Add(time.Hour), ""), newCase("gone", at, ""), newCase("other", at, ""),
		})
		require.NoError(t, err)
		cases := casesBySession(ctx, t, repo)
		require.NoError(t, repo.DeleteCase(ctx, cases["gone"].ID))
		stored := addSuggestion(ctx, t, repo, newHabitSuggestion("n", []string{cases["old"].ID, cases["new"].ID, cases["gone"].ID}))

		got, err := repo.SuggestionCases(ctx, stored.ID)
		require.NoError(t, err)
		require.Len(t, got, 2)
		assert.Equal(t, "new", got[0].Session)
		assert.Equal(t, "old", got[1].Session)
	})
}

func TestRepositoryDecideSuggestion(t *testing.T) {
	at := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)

	t.Run("reject changes only the suggestion", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		before, err := repo.ListHabits(ctx)
		require.NoError(t, err)
		stored := addSuggestion(ctx, t, repo, newHabitSuggestion("New one", []string{missingID}))

		got, err := repo.DecideSuggestion(ctx, stored.ID, habits.SuggestionDecision{Reason: "no"})
		require.NoError(t, err)
		assert.Equal(t, habits.SuggestionRejected, got.Status)
		assert.Equal(t, "no", got.DecidedReason)
		assert.NotNil(t, got.DecidedAt)
		after, err := repo.ListHabits(ctx)
		require.NoError(t, err)
		assert.Equal(t, before, after)
	})

	t.Run("approving a new habit puts it first and moves the open cases", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		notCorrection := newCase("not", at, "")
		notCorrection.Verdict = habits.VerdictNotCorrection
		_, err := repo.AddCases(ctx, []habits.NewCase{
			newCase("open", at, "overbuilds"), newCase("decided", at, "overbuilds"), newCase("gone", at, "overbuilds"),
			notCorrection, newCase("unlisted", at, "overbuilds"),
		})
		require.NoError(t, err)
		cases := casesBySession(ctx, t, repo)
		habit := "wrong-form"
		_, err = repo.DecideCase(ctx, cases["decided"].ID, habits.Decision{HabitID: &habit, Verdict: habits.VerdictCounted})
		require.NoError(t, err)
		require.NoError(t, repo.DeleteCase(ctx, cases["gone"].ID))
		stored := addSuggestion(ctx, t, repo, newHabitSuggestion("  Skips the Tests, again! (2) ",
			[]string{cases["open"].ID, cases["decided"].ID, cases["gone"].ID, cases["not"].ID}))

		got, err := repo.DecideSuggestion(ctx, stored.ID, habits.SuggestionDecision{Approve: true})
		require.NoError(t, err)
		assert.Equal(t, habits.SuggestionApproved, got.Status)
		assert.Nil(t, got.HabitID)

		list, err := repo.ListHabits(ctx)
		require.NoError(t, err)
		require.Len(t, list, 12)
		assert.Equal(t, "skips-the-tests-again-2", list[0].ID)
		assert.Equal(t, 1, list[0].Position)
		assert.Equal(t, 2, list[1].Position)
		assert.Equal(t, 12, list[11].Position)

		after := casesBySession(ctx, t, repo)
		require.NotNil(t, after["open"].HabitID)
		assert.Equal(t, "skips-the-tests-again-2", *after["open"].HabitID)
		require.NotNil(t, after["open"].SecondHabitID)
		assert.Equal(t, "overbuilds", *after["open"].SecondHabitID)
		assert.Equal(t, "overbuilds", *after["open"].SortedHabitID)
		assert.Nil(t, after["open"].DecidedAt)
		assert.Equal(t, "wrong-form", *after["decided"].HabitID)
		assert.Nil(t, after["not"].HabitID)
		assert.Equal(t, "overbuilds", *after["unlisted"].HabitID)
		var gone *string
		require.NoError(t, testDB.GetContext(ctx, &gone, "SELECT habit_id FROM habit_cases WHERE deleted_at IS NOT NULL"))
		assert.Nil(t, gone)
	})

	t.Run("an added habit keeps its creation time on update", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		stored := addSuggestion(ctx, t, repo, newHabitSuggestion("Added", []string{missingID}))
		_, err := repo.DecideSuggestion(ctx, stored.ID, habits.SuggestionDecision{Approve: true})
		require.NoError(t, err)
		list, err := repo.ListHabits(ctx)
		require.NoError(t, err)
		require.Equal(t, "added", list[0].ID)
		assert.WithinDuration(t, time.Now(), list[0].CreatedAt, time.Minute)

		updated, err := repo.UpdateHabit(ctx, "added", suggestedText("renamed"))
		require.NoError(t, err)
		assert.Equal(t, list[0].CreatedAt, updated.CreatedAt)
	})

	t.Run("approving keeps the edited text", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		stored := addSuggestion(ctx, t, repo, newHabitSuggestion("Suggested", []string{missingID}))
		edited := suggestedText("Edited")

		got, err := repo.DecideSuggestion(ctx, stored.ID, habits.SuggestionDecision{Approve: true, Text: &edited})
		require.NoError(t, err)
		assert.Equal(t, edited, got.HabitText)
		list, err := repo.ListHabits(ctx)
		require.NoError(t, err)
		assert.Equal(t, "edited", list[0].ID)
		assert.Equal(t, "Edited", list[0].Name)
		assert.Equal(t, edited.Signs, list[0].Signs)
	})

	t.Run("approving a definition updates only the habit text", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		_, err := repo.AddCases(ctx, []habits.NewCase{newCase("s", at, "wrong-form")})
		require.NoError(t, err)
		before := listAll(ctx, t, repo)
		suggestion := definitionSuggestion("overbuilds")
		suggestion.CaseIDs = []string{before[0].ID}
		stored := addSuggestion(ctx, t, repo, suggestion)

		got, err := repo.DecideSuggestion(ctx, stored.ID, habits.SuggestionDecision{Approve: true})
		require.NoError(t, err)
		assert.Equal(t, habits.SuggestionApproved, got.Status)
		list, err := repo.ListHabits(ctx)
		require.NoError(t, err)
		require.Len(t, list, 11)
		assert.Equal(t, "overbuilds", list[7].ID)
		assert.Equal(t, "better", list[7].Name)
		assert.Equal(t, 8, list[7].Position)
		assert.Equal(t, before, listAll(ctx, t, repo))
	})

	t.Run("a second decision is a conflict", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		stored := addSuggestion(ctx, t, repo, definitionSuggestion("overbuilds"))
		_, err := repo.DecideSuggestion(ctx, stored.ID, habits.SuggestionDecision{})
		require.NoError(t, err)

		_, err = repo.DecideSuggestion(ctx, stored.ID, habits.SuggestionDecision{Approve: true})
		require.ErrorIs(t, err, domain.ErrConflict)
		list, err := repo.ListHabits(ctx)
		require.NoError(t, err)
		assert.NotEqual(t, "better", list[7].Name)
	})

	t.Run("the title of a shipped habit is a conflict and changes nothing", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		before, err := repo.ListHabits(ctx)
		require.NoError(t, err)
		stored := addSuggestion(ctx, t, repo, newHabitSuggestion("does MORE  than was asked", []string{missingID}))

		_, err = repo.DecideSuggestion(ctx, stored.ID, habits.SuggestionDecision{Approve: true})
		require.ErrorIs(t, err, domain.ErrConflict)
		assert.Equal(t, "another habit already has this title", domain.UserMessage(err))
		after, err := repo.ListHabits(ctx)
		require.NoError(t, err)
		assert.Equal(t, before, after)
		got, err := repo.GetSuggestion(ctx, stored.ID)
		require.NoError(t, err)
		assert.Equal(t, habits.SuggestionPending, got.Status)
	})

	t.Run("a new title with a taken id gets a suffix and the cases", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		_, err := repo.AddCases(ctx, []habits.NewCase{newCase("open", at, "overbuilds")})
		require.NoError(t, err)
		open := listAll(ctx, t, repo)[0]
		stored := addSuggestion(ctx, t, repo, newHabitSuggestion("Overbuilds", []string{open.ID}))

		_, err = repo.DecideSuggestion(ctx, stored.ID, habits.SuggestionDecision{Approve: true})

		require.NoError(t, err)
		list, err := repo.ListHabits(ctx)
		require.NoError(t, err)
		require.Len(t, list, 12)
		assert.Equal(t, "overbuilds-2", list[0].ID)
		assert.Equal(t, "Overbuilds", list[0].Name)
		moved := listAll(ctx, t, repo)[0]
		require.NotNil(t, moved.HabitID)
		assert.Equal(t, "overbuilds-2", *moved.HabitID)
	})

	t.Run("a taken suffix gives the next free one", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		first := addSuggestion(ctx, t, repo, newHabitSuggestion("Overbuilds", []string{missingID}))
		_, err := repo.DecideSuggestion(ctx, first.ID, habits.SuggestionDecision{Approve: true})
		require.NoError(t, err)
		_, err = repo.UpdateHabit(ctx, "overbuilds-2", suggestedText("renamed"))
		require.NoError(t, err)
		second := addSuggestion(ctx, t, repo, newHabitSuggestion("Overbuilds", []string{missingID}))

		_, err = repo.DecideSuggestion(ctx, second.ID, habits.SuggestionDecision{Approve: true})

		require.NoError(t, err)
		list, err := repo.ListHabits(ctx)
		require.NoError(t, err)
		assert.Equal(t, "overbuilds-3", list[0].ID)
	})

	t.Run("a definition with the title of another habit is a conflict and stays pending", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		before, err := repo.ListHabits(ctx)
		require.NoError(t, err)
		suggestion := definitionSuggestion("overbuilds")
		suggestion.Name = "Right content, but badly presented"
		stored := addSuggestion(ctx, t, repo, suggestion)

		_, err = repo.DecideSuggestion(ctx, stored.ID, habits.SuggestionDecision{Approve: true})

		require.ErrorIs(t, err, domain.ErrConflict)
		after, err := repo.ListHabits(ctx)
		require.NoError(t, err)
		assert.Equal(t, before, after)
		got, err := repo.GetSuggestion(ctx, stored.ID)
		require.NoError(t, err)
		assert.Equal(t, habits.SuggestionPending, got.Status)
	})

	t.Run("a second new habit with the same title is a conflict and stays pending", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		first := addSuggestion(ctx, t, repo, newHabitSuggestion("Same name", []string{missingID}))
		_, err := repo.DecideSuggestion(ctx, first.ID, habits.SuggestionDecision{Approve: true})
		require.NoError(t, err)
		second := addSuggestion(ctx, t, repo, newHabitSuggestion(" same   NAME ", []string{missingID}))

		_, err = repo.DecideSuggestion(ctx, second.ID, habits.SuggestionDecision{Approve: true})

		require.ErrorIs(t, err, domain.ErrConflict)
		assert.Equal(t, "another habit already has this title", domain.UserMessage(err))
		got, err := repo.GetSuggestion(ctx, second.ID)
		require.NoError(t, err)
		assert.Equal(t, habits.SuggestionPending, got.Status)
	})

	t.Run("a title that gives the id for no habit gets a suffix", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		suggestion := addSuggestion(ctx, t, repo, newHabitSuggestion("None", []string{missingID}))

		_, err := repo.DecideSuggestion(ctx, suggestion.ID, habits.SuggestionDecision{Approve: true})

		require.NoError(t, err)
		list, err := repo.ListHabits(ctx)
		require.NoError(t, err)
		assert.Equal(t, "none-2", list[0].ID)
	})

	t.Run("a title that gives the id of the list of non-corrections gets a suffix", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		suggestion := addSuggestion(ctx, t, repo, newHabitSuggestion("Not corrections", []string{missingID}))

		_, err := repo.DecideSuggestion(ctx, suggestion.ID, habits.SuggestionDecision{Approve: true})

		require.NoError(t, err)
		list, err := repo.ListHabits(ctx)
		require.NoError(t, err)
		assert.Equal(t, "not-corrections-2", list[0].ID)
	})

	t.Run("names without Latin letters or digits get a numbered fallback id", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		first := addSuggestion(ctx, t, repo, newHabitSuggestion("Пропускает тесты", []string{missingID}))
		_, err := repo.DecideSuggestion(ctx, first.ID, habits.SuggestionDecision{Approve: true})
		require.NoError(t, err)
		second := addSuggestion(ctx, t, repo, newHabitSuggestion("テストを省く", []string{missingID}))

		_, err = repo.DecideSuggestion(ctx, second.ID, habits.SuggestionDecision{Approve: true})

		require.NoError(t, err)
		list, err := repo.ListHabits(ctx)
		require.NoError(t, err)
		assert.Equal(t, "habit-2", list[0].ID)
		assert.Equal(t, "habit", list[1].ID)
	})
}

func TestRepositoryListChangedCases(t *testing.T) {
	at := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	seed := func(ctx context.Context, t *testing.T) (*Repository, time.Time) {
		t.Helper()
		repo := setup(ctx, t)
		notCorrection := newCase("not", at, "")
		notCorrection.Verdict = habits.VerdictNotCorrection
		_, err := repo.AddCases(ctx, []habits.NewCase{newCase("counted", at, ""), notCorrection, newCase("decided", at.Add(time.Hour), "")})
		require.NoError(t, err)
		added := listAll(ctx, t, repo)[0].CreatedAt
		_, err = repo.DecideCase(ctx, casesBySession(ctx, t, repo)["decided"].ID, habits.Decision{Verdict: habits.VerdictCounted})
		require.NoError(t, err)
		return repo, added
	}
	sessions := func(ctx context.Context, t *testing.T, repo *Repository, filter habits.CaseFilter) []string {
		t.Helper()
		filter.Limit = 100
		list, err := repo.ListCases(ctx, filter)
		require.NoError(t, err)
		names := make([]string, 0, len(list))
		for _, c := range list {
			names = append(names, c.Session)
		}
		return names
	}

	t.Run("until takes both verdicts, the bound included", func(t *testing.T) {
		ctx := t.Context()
		repo, added := seed(ctx, t)

		assert.ElementsMatch(t, []string{"counted", "not", "decided"}, sessions(ctx, t, repo, habits.CaseFilter{ChangedUntil: &added}))
	})

	t.Run("after takes only what was decided later, the bound excluded", func(t *testing.T) {
		ctx := t.Context()
		repo, added := seed(ctx, t)

		assert.Equal(t, []string{"decided"}, sessions(ctx, t, repo, habits.CaseFilter{ChangedAfter: &added}))
	})

	t.Run("window before every change is empty", func(t *testing.T) {
		ctx := t.Context()
		repo, added := seed(ctx, t)
		from, until := added.Add(-2*time.Hour), added.Add(-time.Hour)

		assert.Empty(t, sessions(ctx, t, repo, habits.CaseFilter{ChangedAfter: &from, ChangedUntil: &until}))
	})

	t.Run("verdict narrows the window", func(t *testing.T) {
		ctx := t.Context()
		repo, added := seed(ctx, t)

		assert.Equal(t, []string{"not"}, sessions(ctx, t, repo, habits.CaseFilter{ChangedUntil: &added, Verdict: habits.VerdictNotCorrection}))
	})
}

func TestRepositoryCaseTotals(t *testing.T) {
	at := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	casesOf := func(totals habits.CaseTotals, id string) int {
		for _, total := range totals.Habits {
			if total.HabitID == id {
				return total.Cases
			}
		}
		return -1
	}

	t.Run("counts counted cases per habit and without a habit", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		notCorrection := newCase("n", at, "")
		notCorrection.Verdict = habits.VerdictNotCorrection
		_, err := repo.AddCases(ctx, []habits.NewCase{
			newCase("a", at, "overbuilds"),
			newCase("b", at.AddDate(-1, 0, 0), "overbuilds"),
			newCase("c", at, "wrong-form"),
			newCase("d", at, ""),
			newCase("deleted", at, "overbuilds"),
			newCase("deleted-no-habit", at, ""),
			notCorrection,
		})
		require.NoError(t, err)
		for _, stored := range listAll(ctx, t, repo) {
			if stored.Session == "deleted" || stored.Session == "deleted-no-habit" {
				require.NoError(t, repo.DeleteCase(ctx, stored.ID))
			}
		}

		got, err := repo.CaseTotals(ctx)

		require.NoError(t, err)
		assert.Equal(t, 2, casesOf(got, "overbuilds"))
		assert.Equal(t, 1, casesOf(got, "wrong-form"))
		assert.Equal(t, 1, got.WithoutHabit)
	})

	t.Run("lists a habit without cases with zero", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)

		got, err := repo.CaseTotals(ctx)

		require.NoError(t, err)
		assert.Len(t, got.Habits, 11)
		assert.Equal(t, 0, casesOf(got, "overbuilds"))
		assert.Zero(t, got.WithoutHabit)
	})
}
