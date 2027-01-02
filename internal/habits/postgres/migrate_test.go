package postgres

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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

		_, err = testDB.ExecContext(ctx, up)
		require.NoError(t, err)
		_, err = testDB.ExecContext(ctx, down)
		require.NoError(t, err)
		_, err = testDB.ExecContext(ctx, down)
		require.NoError(t, err)
		_, err = testDB.ExecContext(ctx, up)
		require.NoError(t, err)
		assert.Equal(t, 3, presentTables(t))
	})
}
