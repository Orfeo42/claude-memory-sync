package extractstore

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/sessionextract"
	"claude-memory-sync/internal/syncwire"
)

func TestPut(t *testing.T) {
	ctx := context.Background()

	t.Run("round trips cleaned entries with their summary", func(t *testing.T) {
		store := newStore(t)
		reply := sessionextract.Entry{Time: at(9), Kind: sessionextract.KindAssistant, Text: "earlier"}
		title := "  " + strings.Repeat("é", 200) + "  "

		result, err := store.Put(ctx, alphaKey(), Upload{Log: MainLog, Content: content(t, reply, user(10, "\n \n"+title+"\nrest orchid"), user(11, "secretive"))}, fakeCleaner{refuse: "secretive"})

		require.NoError(t, err)
		assert.Equal(t, PutResult{Stored: true, Entries: 2, Dropped: 1}, result)
		detail, err := store.Get(ctx, alphaKey().ID())
		require.NoError(t, err)
		require.Len(t, detail.Logs, 1)
		assert.Equal(t, strings.Repeat("é", 160), detail.Title)
		assert.Equal(t, at(9), detail.FirstAt)
		assert.Equal(t, at(10), detail.LastAt)
		assert.Equal(t, 1, detail.Logs[0].Dropped)
		assert.Positive(t, detail.Bytes)
		page, err := store.Entries(ctx, detail.ID, MainLog, 1, 0)
		require.NoError(t, err)
		require.Len(t, page.Entries, 1)
		assert.Contains(t, page.Entries[0].Text, "rest [x]")
		assert.Empty(t, temps(t, store))
	})

	t.Run("adds the count the agent left out to the summary", func(t *testing.T) {
		store := newStore(t)
		upload := Upload{Log: MainLog, Dropped: 2, Content: content(t, user(10, "a"), user(11, "secretive"))}

		result, err := store.Put(ctx, alphaKey(), upload, fakeCleaner{refuse: "secretive"})

		require.NoError(t, err)
		assert.Equal(t, PutResult{Stored: true, Entries: 1, Dropped: 1}, result)
		detail, err := store.Get(ctx, alphaKey().ID())
		require.NoError(t, err)
		require.Len(t, detail.Logs, 1)
		assert.Equal(t, 3, detail.Logs[0].Dropped)
	})

	t.Run("stores and lists the tool", func(t *testing.T) {
		store := newStore(t)

		_, err := store.Put(ctx, alphaKey(), Upload{Log: MainLog, Tool: "claude", Content: content(t, user(10, "a"))}, fakeCleaner{})

		require.NoError(t, err)
		listing := list(ctx, t, store, Query{})
		require.Len(t, listing.Sessions, 1)
		assert.Equal(t, "claude", listing.Sessions[0].Tool)
		detail, err := store.Get(ctx, alphaKey().ID())
		require.NoError(t, err)
		require.Len(t, detail.Logs, 1)
		assert.Equal(t, "claude", detail.Logs[0].Tool)
	})

	t.Run("takes the session tool from the main log", func(t *testing.T) {
		store := newStore(t)
		_, err := store.Put(ctx, alphaKey(), Upload{Log: "agent-a", Tool: "beta-tool", Content: content(t, user(9, "a"))}, fakeCleaner{})
		require.NoError(t, err)
		_, err = store.Put(ctx, alphaKey(), Upload{Log: MainLog, Tool: "alpha-tool", Content: content(t, user(10, "a"))}, fakeCleaner{})
		require.NoError(t, err)

		detail, err := store.Get(ctx, alphaKey().ID())

		require.NoError(t, err)
		assert.Equal(t, "alpha-tool", detail.Tool)
	})

	t.Run("takes the session tool from the first log without a main log", func(t *testing.T) {
		store := newStore(t)
		_, err := store.Put(ctx, alphaKey(), Upload{Log: "agent-a", Tool: "beta-tool", Content: content(t, user(9, "a"))}, fakeCleaner{})
		require.NoError(t, err)

		detail, err := store.Get(ctx, alphaKey().ID())

		require.NoError(t, err)
		assert.Equal(t, "beta-tool", detail.Tool)
	})

	t.Run("accepts an empty tool", func(t *testing.T) {
		store := newStore(t)

		put(ctx, t, store, alphaKey(), MainLog, user(10, "a"))

		detail, err := store.Get(ctx, alphaKey().ID())
		require.NoError(t, err)
		assert.Empty(t, detail.Tool)
	})

	t.Run("rejects an invalid tool", func(t *testing.T) {
		store := newStore(t)

		_, err := store.Put(ctx, alphaKey(), Upload{Log: MainLog, Tool: "Not A Tool", Content: content(t, user(10, "a"))}, fakeCleaner{})

		require.ErrorIs(t, err, domain.ErrValidation)
		assert.NoDirExists(t, store.Dir)
	})

	t.Run("accepts a session id that is not a uuid", func(t *testing.T) {
		store := newStore(t)
		long := key("alpha-pc", "HOME-alpha-project", "S"+strings.Repeat("_", 127))

		put(ctx, t, store, long, MainLog, user(10, "a"))

		require.NoError(t, store.Delete(ctx, long.ID()))
		assert.FileExists(t, store.sessionDir(long)+".deleted")
	})

	t.Run("rejects a session id with a dot", func(t *testing.T) {
		store := newStore(t)

		_, err := store.Put(ctx, key("alpha-pc", "HOME-alpha-project", "run.deleted"), Upload{Log: MainLog, Content: content(t, user(10, "a"))}, fakeCleaner{})

		require.ErrorIs(t, err, domain.ErrValidation)
		assert.NoDirExists(t, store.Dir)
	})

	t.Run("rejects a session id with a slash", func(t *testing.T) {
		store := newStore(t)

		_, err := store.Put(ctx, key("alpha-pc", "HOME-alpha-project", "run/one"), Upload{Log: MainLog, Content: content(t, user(10, "a"))}, fakeCleaner{})

		require.ErrorIs(t, err, domain.ErrValidation)
		assert.NoDirExists(t, store.Dir)
	})

	t.Run("rejects a session id over the length limit", func(t *testing.T) {
		store := newStore(t)

		_, err := store.Put(ctx, key("alpha-pc", "HOME-alpha-project", strings.Repeat("a", 129)), Upload{Log: MainLog, Content: content(t, user(10, "a"))}, fakeCleaner{})

		require.ErrorIs(t, err, domain.ErrValidation)
		assert.NoDirExists(t, store.Dir)
	})

	t.Run("rejects a negative dropped count", func(t *testing.T) {
		store := newStore(t)

		_, err := store.Put(ctx, alphaKey(), Upload{Log: MainLog, Dropped: -1, Content: content(t, user(10, "a"))}, fakeCleaner{})

		require.ErrorIs(t, err, domain.ErrValidation)
		assert.NoDirExists(t, store.Dir)
	})

	t.Run("uses private permissions", func(t *testing.T) {
		store := newStore(t)

		put(ctx, t, store, alphaKey(), MainLog, user(10, "a"))

		dir, err := os.Stat(store.Dir)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o700), dir.Mode().Perm())
		file, err := os.Stat(filepath.Join(store.sessionDir(alphaKey()), "main.jsonl.gz"))
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), file.Mode().Perm())
	})

	t.Run("replaces an earlier copy", func(t *testing.T) {
		store := newStore(t)
		put(ctx, t, store, alphaKey(), MainLog, user(10, "old"))

		put(ctx, t, store, alphaKey(), MainLog, user(10, "new"), user(11, "more"))

		page, err := store.Entries(ctx, alphaKey().ID(), MainLog, 0, 0)
		require.NoError(t, err)
		assert.Equal(t, 2, page.Total)
		assert.Equal(t, "new", page.Entries[0].Text)
	})

	t.Run("removes an earlier copy when nothing is kept", func(t *testing.T) {
		store := newStore(t)
		put(ctx, t, store, alphaKey(), MainLog, user(10, "old"))

		result, err := store.Put(ctx, alphaKey(), Upload{Log: MainLog, Content: content(t, user(10, "secretive"))}, fakeCleaner{refuse: "secretive"})

		require.NoError(t, err)
		assert.Equal(t, PutResult{Dropped: 1}, result)
		assert.Empty(t, list(ctx, t, store, Query{}).Sessions)
		assert.NoDirExists(t, store.sessionDir(alphaKey()))
	})

	t.Run("stores nothing for a deleted session", func(t *testing.T) {
		store := newStore(t)
		put(ctx, t, store, alphaKey(), MainLog, user(10, "a"))
		require.NoError(t, store.Delete(ctx, alphaKey().ID()))

		result, err := store.Put(ctx, alphaKey(), Upload{Log: MainLog, Content: content(t, user(10, "a"))}, fakeCleaner{})

		require.NoError(t, err)
		assert.Equal(t, PutResult{}, result)
		assert.NoDirExists(t, store.sessionDir(alphaKey()))
		assert.FileExists(t, store.sessionDir(alphaKey())+".deleted")
	})

	t.Run("does not bring back a session deleted while cleaning", func(t *testing.T) {
		store := newStore(t)
		put(ctx, t, store, alphaKey(), MainLog, user(10, "a"))

		result, err := store.Put(ctx, alphaKey(), Upload{Log: "agent-b", Content: content(t, user(10, "a"))}, fakeCleaner{deleteIn: &store, deleteID: alphaKey().ID()})

		require.NoError(t, err)
		assert.Equal(t, PutResult{}, result)
		assert.NoDirExists(t, store.sessionDir(alphaKey()))
		assert.Empty(t, temps(t, store))
	})

	t.Run("rejects content that is not gzip", func(t *testing.T) {
		store := newStore(t)

		_, err := store.Put(ctx, alphaKey(), Upload{Log: MainLog, Content: strings.NewReader("plain")}, fakeCleaner{})

		require.ErrorIs(t, err, domain.ErrValidation)
		assert.Empty(t, temps(t, store))
	})

	t.Run("rejects truncated gzip", func(t *testing.T) {
		store := newStore(t)
		whole := content(t, user(10, "a")).Bytes()

		_, err := store.Put(ctx, alphaKey(), Upload{Log: MainLog, Content: bytes.NewReader(whole[:len(whole)-4])}, fakeCleaner{})

		require.ErrorIs(t, err, domain.ErrValidation)
		assert.Empty(t, temps(t, store))
		assert.NoDirExists(t, store.sessionDir(alphaKey()))
	})

	t.Run("rejects broken JSON", func(t *testing.T) {
		store := newStore(t)

		_, err := store.Put(ctx, alphaKey(), Upload{Log: MainLog, Content: gz(t, `{"kind":"user","text":"a"}`+"\n{bad")}, fakeCleaner{})

		require.ErrorIs(t, err, domain.ErrValidation)
		assert.Empty(t, temps(t, store))
	})

	t.Run("rejects an unknown kind", func(t *testing.T) {
		store := newStore(t)

		_, err := store.Put(ctx, alphaKey(), Upload{Log: MainLog, Content: gz(t, `{"kind":"other","text":"a"}`)}, fakeCleaner{})

		require.ErrorIs(t, err, domain.ErrValidation)
		assert.Empty(t, temps(t, store))
	})

	t.Run("rejects content that is too large", func(t *testing.T) {
		store := newStore(t)
		line := `{"kind":"user","text":"` + strings.Repeat("a", 1<<20) + `"}` + "\n"

		_, err := store.Put(ctx, alphaKey(), Upload{Log: MainLog, Content: gz(t, strings.Repeat(line, syncwire.MaxExtractContentSize/len(line)+1))}, fakeCleaner{})

		require.ErrorIs(t, err, domain.ErrValidation)
		assert.Contains(t, err.Error(), "too large")
		assert.Empty(t, temps(t, store))
	})

	t.Run("rejects an escaping project", func(t *testing.T) {
		store := newStore(t)

		_, err := store.Put(ctx, key("alpha-pc", "..", sessionOne), Upload{Log: MainLog, Content: content(t, user(10, "a"))}, fakeCleaner{})

		require.ErrorIs(t, err, domain.ErrValidation)
		assert.NoDirExists(t, store.Dir)
	})

	t.Run("rejects an escaping log name", func(t *testing.T) {
		store := newStore(t)

		_, err := store.Put(ctx, alphaKey(), Upload{Log: "../main", Content: content(t, user(10, "a"))}, fakeCleaner{})

		require.ErrorIs(t, err, domain.ErrValidation)
		assert.NoDirExists(t, store.Dir)
	})

	t.Run("stops on a canceled context", func(t *testing.T) {
		store := newStore(t)
		canceled, cancel := context.WithCancel(ctx)
		cancel()

		_, err := store.Put(canceled, alphaKey(), Upload{Log: MainLog, Content: content(t, user(10, "a"))}, fakeCleaner{})

		require.ErrorIs(t, err, context.Canceled)
		assert.Empty(t, temps(t, store))
	})
}
