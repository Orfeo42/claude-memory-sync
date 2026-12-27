package postgres

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func tablePresent(t *testing.T) bool {
	t.Helper()
	var present bool
	err := testDB.GetContext(context.Background(), &present, "SELECT to_regclass('changes') IS NOT NULL")
	require.NoError(t, err)
	return present
}

func TestMigrate(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test needs postgres")
	}

	t.Run("up is idempotent", func(t *testing.T) {
		require.NoError(t, Migrate(context.Background(), testDB))
		require.NoError(t, Migrate(context.Background(), testDB))
		assert.True(t, tablePresent(t))
	})

	t.Run("uses its own version table", func(t *testing.T) {
		var present bool
		err := testDB.GetContext(context.Background(), &present, "SELECT to_regclass('goose_changes_version') IS NOT NULL")
		require.NoError(t, err)
		assert.True(t, present)
	})

	t.Run("down then up restores schema", func(t *testing.T) {
		provider, err := newProvider(testDB)
		require.NoError(t, err)

		_, err = provider.DownTo(context.Background(), 0)
		require.NoError(t, err)
		assert.False(t, tablePresent(t))

		require.NoError(t, Migrate(context.Background(), testDB))
		assert.True(t, tablePresent(t))
	})

	t.Run("migration statements are idempotent when replayed", func(t *testing.T) {
		ctx := context.Background()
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
		assert.True(t, tablePresent(t))
	})

	t.Run("kind migration statements are idempotent when replayed", func(t *testing.T) {
		ctx := t.Context()
		migration, err := migrationsFS.ReadFile("migrations/00002_kind_rewritten.sql")
		require.NoError(t, err)

		up, down, found := strings.Cut(string(migration), "-- +goose Down")
		require.True(t, found)

		_, err = testDB.ExecContext(ctx, up)
		require.NoError(t, err)
		_, err = testDB.ExecContext(ctx, up)
		require.NoError(t, err)
		_, err = testDB.ExecContext(ctx, down)
		require.NoError(t, err)
		_, err = testDB.ExecContext(ctx, down)
		require.NoError(t, err)
		_, err = testDB.ExecContext(ctx, up)
		require.NoError(t, err)
	})

	t.Run("topics kind migration statements are idempotent when replayed", func(t *testing.T) {
		ctx := t.Context()
		migration, err := migrationsFS.ReadFile("migrations/00003_kind_topics.sql")
		require.NoError(t, err)

		up, down, found := strings.Cut(string(migration), "-- +goose Down")
		require.True(t, found)

		_, err = testDB.ExecContext(ctx, up)
		require.NoError(t, err)
		_, err = testDB.ExecContext(ctx, up)
		require.NoError(t, err)
		_, err = testDB.ExecContext(ctx, down)
		require.NoError(t, err)
		_, err = testDB.ExecContext(ctx, down)
		require.NoError(t, err)
		_, err = testDB.ExecContext(ctx, up)
		require.NoError(t, err)
	})

	t.Run("facts kind migration statements are idempotent when replayed", func(t *testing.T) {
		ctx := t.Context()
		migration, err := migrationsFS.ReadFile("migrations/00004_kind_facts.sql")
		require.NoError(t, err)

		up, down, found := strings.Cut(string(migration), "-- +goose Down")
		require.True(t, found)

		_, err = testDB.ExecContext(ctx, up)
		require.NoError(t, err)
		_, err = testDB.ExecContext(ctx, up)
		require.NoError(t, err)
		_, err = testDB.ExecContext(ctx, down)
		require.NoError(t, err)
		_, err = testDB.ExecContext(ctx, down)
		require.NoError(t, err)
		_, err = testDB.ExecContext(ctx, up)
		require.NoError(t, err)
	})

	t.Run("learned kind migration statements are idempotent when replayed", func(t *testing.T) {
		ctx := t.Context()
		migration, err := migrationsFS.ReadFile("migrations/00005_kind_learned.sql")
		require.NoError(t, err)

		up, down, found := strings.Cut(string(migration), "-- +goose Down")
		require.True(t, found)

		_, err = testDB.ExecContext(ctx, up)
		require.NoError(t, err)
		_, err = testDB.ExecContext(ctx, up)
		require.NoError(t, err)
		_, err = testDB.ExecContext(ctx, down)
		require.NoError(t, err)
		_, err = testDB.ExecContext(ctx, down)
		require.NoError(t, err)
		_, err = testDB.ExecContext(ctx, up)
		require.NoError(t, err)
	})
}
