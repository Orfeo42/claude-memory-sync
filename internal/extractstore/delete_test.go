package extractstore

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/sessionextract"
)

func TestDelete(t *testing.T) {
	ctx := context.Background()

	t.Run("removes the session and leaves a marker", func(t *testing.T) {
		store := seeded(ctx, t)

		require.NoError(t, store.Delete(ctx, alphaKey().ID()))

		assert.NoDirExists(t, store.sessionDir(alphaKey()))
		assert.FileExists(t, store.sessionDir(alphaKey())+".deleted")
		assert.Equal(t, 1, list(ctx, t, store, Query{}).Total)
	})

	t.Run("reports an unknown id", func(t *testing.T) {
		require.ErrorIs(t, seeded(ctx, t).Delete(ctx, "nope"), domain.ErrNotFound)
	})
}

func TestDeleteProject(t *testing.T) {
	ctx := context.Background()

	t.Run("deletes the project on every machine", func(t *testing.T) {
		store := seeded(ctx, t)
		other := key("beta-pc", "HOME-alpha-project", sessionOne)
		put(ctx, t, store, other, MainLog, user(10, "a"))

		got, err := store.DeleteProject(ctx, "HOME-alpha-project")

		require.NoError(t, err)
		assert.Equal(t, 2, got)
		assert.FileExists(t, store.sessionDir(alphaKey())+".deleted")
		assert.FileExists(t, store.sessionDir(other)+".deleted")
		assert.Equal(t, 1, list(ctx, t, store, Query{}).Total)
	})

	t.Run("returns zero for an unknown project", func(t *testing.T) {
		got, err := seeded(ctx, t).DeleteProject(ctx, "none")

		require.NoError(t, err)
		assert.Zero(t, got)
	})

	t.Run("rejects an invalid name", func(t *testing.T) {
		_, err := seeded(ctx, t).DeleteProject(ctx, "..")

		require.ErrorIs(t, err, domain.ErrValidation)
	})
}

func TestDeleted(t *testing.T) {
	ctx := context.Background()

	t.Run("is true after Delete", func(t *testing.T) {
		store := seeded(ctx, t)
		require.NoError(t, store.Delete(ctx, alphaKey().ID()))

		got, err := store.Deleted(alphaKey())

		require.NoError(t, err)
		assert.True(t, got)
	})

	t.Run("is false for an existing session", func(t *testing.T) {
		got, err := seeded(ctx, t).Deleted(alphaKey())

		require.NoError(t, err)
		assert.False(t, got)
	})

	t.Run("is false after Expire", func(t *testing.T) {
		store := seeded(ctx, t)
		_, err := store.Expire(ctx, at(14))
		require.NoError(t, err)

		got, err := store.Deleted(alphaKey())

		require.NoError(t, err)
		assert.False(t, got)
	})
}

func TestDeletedKeys(t *testing.T) {
	ctx := context.Background()

	t.Run("is empty without a store directory", func(t *testing.T) {
		got, err := newStore(t).DeletedKeys(ctx)

		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("holds the deleted session and not the existing one", func(t *testing.T) {
		store := seeded(ctx, t)
		require.NoError(t, store.Delete(ctx, alphaKey().ID()))

		got, err := store.DeletedKeys(ctx)

		require.NoError(t, err)
		assert.Equal(t, []Key{alphaKey()}, got)
	})

	t.Run("does not hold an expired session", func(t *testing.T) {
		store := seeded(ctx, t)
		_, err := store.Expire(ctx, at(14))
		require.NoError(t, err)

		got, err := store.DeletedKeys(ctx)

		require.NoError(t, err)
		assert.Empty(t, got)
	})
}

func TestExpire(t *testing.T) {
	ctx := context.Background()

	t.Run("judges an appended log by its latest entry", func(t *testing.T) {
		store := appended(ctx, t)

		kept, err := store.Expire(ctx, at(12))
		require.NoError(t, err)
		removed, err := store.Expire(ctx, at(13))
		require.NoError(t, err)

		assert.Zero(t, kept)
		assert.Equal(t, 1, removed)
	})

	t.Run("removes old sessions without a marker", func(t *testing.T) {
		store := seeded(ctx, t)

		got, err := store.Expire(ctx, at(14))

		require.NoError(t, err)
		assert.Equal(t, 1, got)
		assert.NoDirExists(t, store.sessionDir(alphaKey()))
		assert.NoFileExists(t, store.sessionDir(alphaKey())+".deleted")
		assert.Equal(t, 1, list(ctx, t, store, Query{}).Total)
	})

	t.Run("keeps a session with one new log", func(t *testing.T) {
		got, err := seeded(ctx, t).Expire(ctx, at(11))

		require.NoError(t, err)
		assert.Zero(t, got)
	})

	t.Run("uses the file time without an entry time", func(t *testing.T) {
		store := newStore(t)
		put(ctx, t, store, alphaKey(), MainLog, sessionextract.Entry{Kind: sessionextract.KindUser, Text: "a"})

		kept, err := store.Expire(ctx, time.Now().Add(-time.Hour))
		require.NoError(t, err)
		removed, err := store.Expire(ctx, time.Now().Add(time.Hour))
		require.NoError(t, err)

		assert.Zero(t, kept)
		assert.Equal(t, 1, removed)
	})

	t.Run("uses the file time when the machine clock was ahead", func(t *testing.T) {
		store := newStore(t)
		ahead := sessionextract.Entry{Kind: sessionextract.KindUser, Time: time.Now().AddDate(30, 0, 0), Text: "a"}
		put(ctx, t, store, alphaKey(), MainLog, ahead)

		kept, err := store.Expire(ctx, time.Now().Add(-time.Hour))
		require.NoError(t, err)
		removed, err := store.Expire(ctx, time.Now().Add(time.Hour))
		require.NoError(t, err)

		assert.Zero(t, kept)
		assert.Equal(t, 1, removed)
	})

	t.Run("uses the file time of an unreadable log and keeps markers", func(t *testing.T) {
		store := seeded(ctx, t)
		require.NoError(t, store.Delete(ctx, key("beta-pc", "HOME-beta-project", sessionTwo).ID()))
		require.NoError(t, os.WriteFile(filepath.Join(store.sessionDir(alphaKey()), "main.jsonl.gz"), []byte("broken"), 0o600))

		kept, err := store.Expire(ctx, at(14))
		require.NoError(t, err)
		removed, err := store.Expire(ctx, time.Now().AddDate(1, 0, 0))
		require.NoError(t, err)

		assert.Zero(t, kept)
		assert.Equal(t, 1, removed)
		assert.FileExists(t, store.sessionDir(key("beta-pc", "HOME-beta-project", sessionTwo))+".deleted")
	})

	t.Run("removes temp files of a crashed upload after a day", func(t *testing.T) {
		store := seeded(ctx, t)
		stale := filepath.Join(store.Dir, ".put-1.tmp")
		fresh := filepath.Join(store.Dir, ".put-2.tmp")
		require.NoError(t, os.WriteFile(stale, []byte("a"), 0o600))
		require.NoError(t, os.WriteFile(fresh, []byte("b"), 0o600))
		twoDaysAgo := time.Now().AddDate(0, 0, -2)
		require.NoError(t, os.Chtimes(stale, twoDaysAgo, twoDaysAgo))

		_, err := store.Expire(ctx, at(1))

		require.NoError(t, err)
		assert.Equal(t, []string{fresh}, temps(t, store))
	})
}
