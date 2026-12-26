package extractstore

import (
	"bytes"
	"compress/gzip"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
)

func seeded(ctx context.Context, t *testing.T) Store {
	t.Helper()
	store := newStore(t)
	put(ctx, t, store, alphaKey(), MainLog, user(10, "first title"))
	put(ctx, t, store, alphaKey(), "agent-b", user(12, "sub b"), user(13, "sub b2"))
	put(ctx, t, store, alphaKey(), "agent-a", user(9, "sub a"))
	put(ctx, t, store, key("beta-pc", "HOME-beta-project", sessionTwo), MainLog, user(15, "second title"))
	return store
}

func TestList(t *testing.T) {
	t.Run("is empty and not nil without a directory", func(t *testing.T) {
		got := list(t.Context(), t, newStore(t), Query{})

		assert.Equal(t, Listing{Sessions: []Session{}, Projects: []ProjectTotal{}, Machines: []string{}}, got)
	})

	t.Run("lists an appended log", func(t *testing.T) {
		got := list(t.Context(), t, appended(t.Context(), t), Query{})

		require.Len(t, got.Sessions, 1)
		assert.Equal(t, 3, got.Sessions[0].Entries)
		assert.Equal(t, at(12), got.Sessions[0].LastAt)
		assert.Equal(t, "first title", got.Sessions[0].Title)
	})

	t.Run("joins logs and sorts newest first", func(t *testing.T) {
		got := list(t.Context(), t, seeded(t.Context(), t), Query{})

		require.Len(t, got.Sessions, 2)
		assert.Equal(t, "second title", got.Sessions[0].Title)
		alpha := got.Sessions[1]
		assert.Equal(t, "first title", alpha.Title)
		assert.Equal(t, at(9), alpha.FirstAt)
		assert.Equal(t, at(13), alpha.LastAt)
		assert.Equal(t, 4, alpha.Entries)
		assert.Equal(t, 2, alpha.Subagents)
		assert.Equal(t, []string{"alpha-pc", "beta-pc"}, got.Machines)
		require.Len(t, got.Projects, 2)
		assert.Equal(t, ProjectTotal{Project: "HOME-alpha-project", Sessions: 1, Bytes: alpha.Bytes}, got.Projects[0])
	})

	t.Run("filters by machine and keeps all totals", func(t *testing.T) {
		got := list(t.Context(), t, seeded(t.Context(), t), Query{Machine: "alpha-pc"})

		assert.Equal(t, 1, got.Total)
		assert.Equal(t, "alpha-pc", got.Sessions[0].Machine)
		assert.Len(t, got.Projects, 2)
		assert.Len(t, got.Machines, 2)
	})

	t.Run("filters by project", func(t *testing.T) {
		got := list(t.Context(), t, seeded(t.Context(), t), Query{Project: "HOME-beta-project"})

		require.Len(t, got.Sessions, 1)
		assert.Equal(t, "beta-pc", got.Sessions[0].Machine)
	})

	t.Run("pages the matches", func(t *testing.T) {
		got := list(t.Context(), t, seeded(t.Context(), t), Query{Offset: 1, Limit: 5})

		assert.Equal(t, 2, got.Total)
		require.Len(t, got.Sessions, 1)
		assert.Equal(t, "alpha-pc", got.Sessions[0].Machine)
	})

	t.Run("returns no sessions past the end", func(t *testing.T) {
		got := list(t.Context(), t, seeded(t.Context(), t), Query{Offset: 9})

		assert.NotNil(t, got.Sessions)
		assert.Empty(t, got.Sessions)
	})

	t.Run("skips an unreadable log", func(t *testing.T) {
		store := seeded(t.Context(), t)
		require.NoError(t, os.WriteFile(filepath.Join(store.sessionDir(alphaKey()), "agent-b.jsonl.gz"), []byte("broken"), 0o600))

		got := list(t.Context(), t, store, Query{Machine: "alpha-pc"})

		require.Len(t, got.Sessions, 1)
		assert.Equal(t, 1, got.Sessions[0].Subagents)
		assert.Equal(t, 2, got.Sessions[0].Entries)
	})

	t.Run("reads a header written without a tool", func(t *testing.T) {
		store := newStore(t)
		put(t.Context(), t, store, alphaKey(), MainLog, user(10, "a"))
		old := &bytes.Buffer{}
		header := gzip.NewWriter(old)
		_, err := header.Write([]byte(`{"log":"main","title":"old title","entries":1}`))
		require.NoError(t, err)
		require.NoError(t, header.Close())
		require.NoError(t, os.WriteFile(filepath.Join(store.sessionDir(alphaKey()), "main.jsonl.gz"), old.Bytes(), 0o600))

		got := list(t.Context(), t, store, Query{})

		require.Len(t, got.Sessions, 1)
		assert.Equal(t, "old title", got.Sessions[0].Title)
		assert.Empty(t, got.Sessions[0].Tool)
	})

	t.Run("ignores leftover temp files", func(t *testing.T) {
		store := seeded(t.Context(), t)
		require.NoError(t, os.WriteFile(filepath.Join(store.Dir, ".put-1.tmp"), []byte("x"), 0o600))

		assert.Equal(t, 2, list(t.Context(), t, store, Query{}).Total)
	})
}

func TestGet(t *testing.T) {
	ctx := context.Background()

	t.Run("reads an appended log", func(t *testing.T) {
		got, err := appended(ctx, t).Get(ctx, alphaKey().ID())

		require.NoError(t, err)
		require.Len(t, got.Logs, 1)
		assert.Equal(t, "first title", got.Title)
		assert.Equal(t, 3, got.Entries)
		assert.Equal(t, at(10), got.FirstAt)
		assert.Equal(t, at(12), got.LastAt)
		assert.Equal(t, int64(30), got.Logs[0].Source)
	})

	t.Run("reads a header written without a position", func(t *testing.T) {
		store := newStore(t)
		legacy(t, store, `{"log":"main","title":"old title","entries":1}`)

		got, err := store.Get(ctx, alphaKey().ID())

		require.NoError(t, err)
		require.Len(t, got.Logs, 1)
		assert.Zero(t, got.Logs[0].Source)
	})

	t.Run("orders main first then by time", func(t *testing.T) {
		got, err := seeded(ctx, t).Get(ctx, alphaKey().ID())

		require.NoError(t, err)
		require.Len(t, got.Logs, 3)
		assert.Equal(t, MainLog, got.Logs[0].Log)
		assert.Equal(t, "agent-a", got.Logs[1].Log)
		assert.Equal(t, "agent-b", got.Logs[2].Log)
		assert.Equal(t, got.Bytes, got.Logs[0].Bytes+got.Logs[1].Bytes+got.Logs[2].Bytes)
	})

	t.Run("reports an unknown id", func(t *testing.T) {
		_, err := seeded(ctx, t).Get(ctx, "../../etc")

		require.ErrorIs(t, err, domain.ErrNotFound)
	})
}

func TestEntries(t *testing.T) {
	ctx := context.Background()
	id := alphaKey().ID()

	t.Run("pages across appended parts", func(t *testing.T) {
		got, err := appended(ctx, t).Entries(ctx, id, MainLog, 1, 2)

		require.NoError(t, err)
		assert.Equal(t, 3, got.Total)
		require.Len(t, got.Entries, 2)
		assert.Equal(t, "second", got.Entries[0].Text)
		assert.Equal(t, "third", got.Entries[1].Text)
	})

	t.Run("returns one page", func(t *testing.T) {
		got, err := seeded(ctx, t).Entries(ctx, id, "agent-b", 1, 1)

		require.NoError(t, err)
		assert.Equal(t, 2, got.Total)
		require.Len(t, got.Entries, 1)
		assert.Equal(t, "sub b2", got.Entries[0].Text)
	})

	t.Run("is empty and not nil past the end", func(t *testing.T) {
		got, err := seeded(ctx, t).Entries(ctx, id, MainLog, 5, 1)

		require.NoError(t, err)
		assert.NotNil(t, got.Entries)
		assert.Empty(t, got.Entries)
	})

	t.Run("reports an unknown log", func(t *testing.T) {
		_, err := seeded(ctx, t).Entries(ctx, id, "agent-none", 0, 1)

		require.ErrorIs(t, err, domain.ErrNotFound)
	})

	t.Run("reports an unknown id", func(t *testing.T) {
		_, err := seeded(ctx, t).Entries(ctx, "nope", MainLog, 0, 1)

		require.ErrorIs(t, err, domain.ErrNotFound)
	})

	t.Run("rejects an invalid log name", func(t *testing.T) {
		_, err := seeded(ctx, t).Entries(ctx, id, "../main", 0, 1)

		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("rejects a negative offset", func(t *testing.T) {
		_, err := seeded(ctx, t).Entries(ctx, id, MainLog, -1, 1)

		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("rejects a negative limit", func(t *testing.T) {
		_, err := seeded(ctx, t).Entries(ctx, id, MainLog, 0, -1)

		require.ErrorIs(t, err, domain.ErrValidation)
	})
}

func TestLogs(t *testing.T) {
	ctx := context.Background()
	beta := key("beta-pc", "HOME-beta-project", sessionTwo)

	t.Run("lists an appended log once with its file size", func(t *testing.T) {
		store := appended(t.Context(), t)
		info, err := os.Stat(filepath.Join(store.sessionDir(alphaKey()), "main.jsonl.gz"))
		require.NoError(t, err)

		got, err := store.Logs(t.Context())

		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, info.Size(), got[0].Size)
	})

	t.Run("lists every log of every machine sorted", func(t *testing.T) {
		store := seeded(ctx, t)
		put(ctx, t, store, alphaKey(), "agent-a-x", user(11, "sub x"))

		got, err := store.Logs(ctx)

		require.NoError(t, err)
		require.Len(t, got, 5)
		assert.Equal(t, alphaKey(), got[0].Key)
		assert.Equal(t, "agent-a", got[0].Log)
		assert.Equal(t, alphaKey(), got[1].Key)
		assert.Equal(t, "agent-a-x", got[1].Log)
		assert.Equal(t, alphaKey(), got[2].Key)
		assert.Equal(t, "agent-b", got[2].Log)
		assert.Equal(t, alphaKey(), got[3].Key)
		assert.Equal(t, MainLog, got[3].Log)
		assert.Equal(t, beta, got[4].Key)
		assert.Equal(t, MainLog, got[4].Log)
	})

	t.Run("reports size and mod time", func(t *testing.T) {
		store := newStore(t)
		put(ctx, t, store, alphaKey(), MainLog, user(10, "a"))
		path := filepath.Join(store.sessionDir(alphaKey()), "main.jsonl.gz")
		require.NoError(t, os.Chtimes(path, at(11), at(11)))
		info, err := os.Stat(path)
		require.NoError(t, err)

		got, err := store.Logs(ctx)

		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, info.Size(), got[0].Size)
		assert.True(t, got[0].ModTime.Equal(at(11)))
	})

	t.Run("ignores markers, temp, lock and invalid files", func(t *testing.T) {
		store := newStore(t)
		put(ctx, t, store, alphaKey(), MainLog, user(10, "a"))
		dir := store.sessionDir(alphaKey())
		require.NoError(t, os.WriteFile(dir+".deleted", nil, 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(store.Dir, ".put-1.tmp"), []byte("x"), 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(dir, ".put-2.tmp"), []byte("x"), 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "main.lock"), nil, 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "other.jsonl.gz"), []byte("x"), 0o600))

		got, err := store.Logs(ctx)

		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, MainLog, got[0].Log)
	})

	t.Run("skips a log that vanished after listing", func(t *testing.T) {
		store := newStore(t)
		put(ctx, t, store, alphaKey(), MainLog, user(10, "a"))
		require.NoError(t, os.Symlink("gone", filepath.Join(store.sessionDir(alphaKey()), "agent-a.jsonl.gz")))

		got, err := store.Logs(ctx)

		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, MainLog, got[0].Log)
	})

	t.Run("is empty without a directory", func(t *testing.T) {
		got, err := newStore(t).Logs(ctx)

		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("fails on a cancelled context", func(t *testing.T) {
		store := seeded(ctx, t)
		cancelled, cancel := context.WithCancel(ctx)
		cancel()

		_, err := store.Logs(cancelled)

		require.ErrorIs(t, err, context.Canceled)
	})
}

func TestReadLog(t *testing.T) {
	ctx := context.Background()

	t.Run("returns the entries of every appended part", func(t *testing.T) {
		got, err := appended(t.Context(), t).ReadLog(t.Context(), LogRef{Key: alphaKey(), Log: MainLog})

		require.NoError(t, err)
		require.Len(t, got, 3)
		assert.Equal(t, "third", got[2].Text)
	})

	t.Run("reads a log stored without a position", func(t *testing.T) {
		store := newStore(t)
		legacy(t, store, `{"log":"main","entries":1}`)

		got, err := store.ReadLog(t.Context(), LogRef{Key: alphaKey(), Log: MainLog})

		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, "old entry", got[0].Text)
	})

	t.Run("returns all entries", func(t *testing.T) {
		got, err := seeded(ctx, t).ReadLog(ctx, LogRef{Key: alphaKey(), Log: "agent-b"})

		require.NoError(t, err)
		require.Len(t, got, 2)
		assert.Equal(t, "sub b", got[0].Text)
		assert.Equal(t, "sub b2", got[1].Text)
	})

	t.Run("reports an unknown log", func(t *testing.T) {
		_, err := seeded(ctx, t).ReadLog(ctx, LogRef{Key: alphaKey(), Log: "agent-none"})

		require.ErrorIs(t, err, domain.ErrNotFound)
	})

	t.Run("rejects an invalid log name", func(t *testing.T) {
		_, err := seeded(ctx, t).ReadLog(ctx, LogRef{Key: alphaKey(), Log: "../main"})

		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("rejects an invalid key", func(t *testing.T) {
		_, err := seeded(ctx, t).ReadLog(ctx, LogRef{Key: key("alpha-pc", "..", sessionOne), Log: MainLog})

		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("reports a broken file", func(t *testing.T) {
		store := seeded(ctx, t)
		require.NoError(t, os.WriteFile(filepath.Join(store.sessionDir(alphaKey()), "main.jsonl.gz"), []byte("broken"), 0o600))

		_, err := store.ReadLog(ctx, LogRef{Key: alphaKey(), Log: MainLog})

		require.ErrorIs(t, err, domain.ErrInternal)
	})

	t.Run("reports a deleted session as not found", func(t *testing.T) {
		store := seeded(ctx, t)
		require.NoError(t, store.Delete(ctx, alphaKey().ID()))

		_, err := store.ReadLog(ctx, LogRef{Key: alphaKey(), Log: MainLog})

		require.ErrorIs(t, err, domain.ErrNotFound)
	})
}
