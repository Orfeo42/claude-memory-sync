package postgres

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/habits"
)

func presentTables(t *testing.T) int {
	t.Helper()
	var present int
	err := testDB.GetContext(context.Background(), &present,
		"SELECT count(*) FROM pg_tables WHERE tablename IN ('habits', 'habit_cases', 'session_days')")
	require.NoError(t, err)
	return present
}

func TestMigrate(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test needs postgres")
	}

	t.Run("up is idempotent", func(t *testing.T) {
		require.NoError(t, Migrate(t.Context(), testDB))
		require.NoError(t, Migrate(t.Context(), testDB))
		assert.Equal(t, 3, presentTables(t))
	})

	t.Run("uses its own version table", func(t *testing.T) {
		var present bool
		err := testDB.GetContext(t.Context(), &present, "SELECT to_regclass('goose_habits_version') IS NOT NULL")
		require.NoError(t, err)
		assert.True(t, present)
	})

	t.Run("down then up restores schema and seed", func(t *testing.T) {
		provider, err := newProvider(testDB)
		require.NoError(t, err)

		_, err = provider.DownTo(t.Context(), 0)
		require.NoError(t, err)
		assert.Zero(t, presentTables(t))

		require.NoError(t, Migrate(t.Context(), testDB))
		assert.Equal(t, 3, presentTables(t))
		list, err := New(testDB).ListHabits(t.Context())
		require.NoError(t, err)
		assert.Len(t, list, 11)
	})

	t.Run("migration statements are idempotent when replayed", func(t *testing.T) {
		ctx := t.Context()
		migration, err := migrationsFS.ReadFile("migrations/00001_init.sql")
		require.NoError(t, err)

		up, down, found := strings.Cut(string(migration), "-- +goose Down")
		require.True(t, found)

		next, err := migrationsFS.ReadFile("migrations/00002_suggestions.sql")
		require.NoError(t, err)
		nextUp, nextDown, found := strings.Cut(string(next), "-- +goose Down")
		require.True(t, found)

		last, err := migrationsFS.ReadFile("migrations/00003_trend_start.sql")
		require.NoError(t, err)
		lastUp, lastDown, found := strings.Cut(string(last), "-- +goose Down")
		require.True(t, found)

		_, err = testDB.ExecContext(ctx, up)
		require.NoError(t, err)
		_, err = testDB.ExecContext(ctx, lastDown)
		require.NoError(t, err)
		_, err = testDB.ExecContext(ctx, lastDown)
		require.NoError(t, err)
		_, err = testDB.ExecContext(ctx, nextDown)
		require.NoError(t, err)
		_, err = testDB.ExecContext(ctx, nextDown)
		require.NoError(t, err)
		_, err = testDB.ExecContext(ctx, down)
		require.NoError(t, err)
		_, err = testDB.ExecContext(ctx, down)
		require.NoError(t, err)
		_, err = testDB.ExecContext(ctx, up)
		require.NoError(t, err)
		_, err = testDB.ExecContext(ctx, nextUp)
		require.NoError(t, err)
		_, err = testDB.ExecContext(ctx, nextUp)
		require.NoError(t, err)
		_, err = testDB.ExecContext(ctx, lastUp)
		require.NoError(t, err)
		_, err = testDB.ExecContext(ctx, lastUp)
		require.NoError(t, err)
		assert.Equal(t, 3, presentTables(t))
	})
}

func TestMigrateSuggestions(t *testing.T) {
	t.Run("gives a shipped habit the epoch as creation time", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		provider, err := newProvider(testDB)
		require.NoError(t, err)
		_, err = provider.DownTo(ctx, 0)
		require.NoError(t, err)

		require.NoError(t, Migrate(ctx, testDB))

		list, err := repo.ListHabits(ctx)
		require.NoError(t, err)
		require.NotEmpty(t, list)
		assert.True(t, list[0].CreatedAt.Equal(time.Unix(0, 0)), list[0].CreatedAt)
	})

	t.Run("backfills the sorted habit of undecided cases only", func(t *testing.T) {
		ctx := t.Context()
		repo := setup(ctx, t)
		at := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
		_, err := repo.AddCases(ctx, []habits.NewCase{newCase("open", at, "overbuilds"), newCase("decided", at, "overbuilds")})
		require.NoError(t, err)
		habit := "wrong-form"
		for _, c := range listAll(ctx, t, repo) {
			if c.Session == "decided" {
				_, err = repo.DecideCase(ctx, c.ID, habits.Decision{HabitID: &habit, Verdict: habits.VerdictCounted})
				require.NoError(t, err)
			}
		}
		provider, err := newProvider(testDB)
		require.NoError(t, err)
		_, err = provider.DownTo(ctx, 1)
		require.NoError(t, err)

		require.NoError(t, Migrate(ctx, testDB))

		sorted := map[string]*string{}
		known := map[string]bool{}
		for _, c := range listAll(ctx, t, repo) {
			sorted[c.Session] = c.SortedHabitID
			known[c.Session] = c.SortedVerdict != nil
		}
		require.NotNil(t, sorted["open"])
		assert.Equal(t, "overbuilds", *sorted["open"])
		assert.Nil(t, sorted["decided"])
		assert.Equal(t, map[string]bool{"open": true, "decided": false}, known)
	})
}

func TestMigrateTrendStart(t *testing.T) {
	t.Run("takes the creation time and the review time for existing rows", func(t *testing.T) {
		ctx := t.Context()
		setup(ctx, t)
		provider, err := newProvider(testDB)
		require.NoError(t, err)
		_, err = provider.DownTo(ctx, 2)
		require.NoError(t, err)
		_, err = testDB.ExecContext(ctx, `
WITH review AS (
    INSERT INTO habit_reviews (until) VALUES ('2026-01-02T00:00:00Z') RETURNING id
)
INSERT INTO habit_suggestions (review_id, kind, name, definition, instead, signs, not_this, reason, case_ids, runs_found)
SELECT id, 'new', 'n', 'd', 'i', '{}', '{}', 'r', '{}', 1 FROM review`)
		require.NoError(t, err)

		require.NoError(t, Migrate(ctx, testDB))

		var differing int
		require.NoError(t, testDB.GetContext(ctx, &differing, "SELECT count(*) FROM habits WHERE trend_since <> created_at"))
		assert.Zero(t, differing)
		list, err := New(testDB).ListSuggestions(ctx, "")
		require.NoError(t, err)
		require.Len(t, list, 1)
		assert.True(t, time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC).Equal(list[0].BasedOn), list[0].BasedOn)
	})
}
