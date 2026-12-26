package extractstore

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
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

	t.Run("records the covered position of a whole log", func(t *testing.T) {
		store := newStore(t)

		putRange(ctx, t, store, 0, 40, user(10, "a"))

		detail, err := store.Get(ctx, alphaKey().ID())
		require.NoError(t, err)
		require.Len(t, detail.Logs, 1)
		assert.Equal(t, int64(40), detail.Logs[0].Source)
	})

	t.Run("appends the new part and merges the summary", func(t *testing.T) {
		store := newStore(t)
		_, err := store.Put(ctx, alphaKey(), Upload{Log: MainLog, To: 10, Dropped: 1, Content: content(t, user(11, "first title"), user(12, "secretive"))}, fakeCleaner{refuse: "secretive"})
		require.NoError(t, err)

		result, err := store.Put(ctx, alphaKey(), Upload{Log: MainLog, From: 10, To: 25, Dropped: 3, Content: content(t, user(9, "later title"), user(14, "orchid"), user(15, "secretive"))}, fakeCleaner{refuse: "secretive"})

		require.NoError(t, err)
		assert.Equal(t, PutResult{Stored: true, Entries: 2, Dropped: 1}, result)
		detail, err := store.Get(ctx, alphaKey().ID())
		require.NoError(t, err)
		require.Len(t, detail.Logs, 1)
		assert.Equal(t, "first title", detail.Logs[0].Title)
		assert.Equal(t, at(9), detail.Logs[0].FirstAt)
		assert.Equal(t, at(14), detail.Logs[0].LastAt)
		assert.Equal(t, 3, detail.Logs[0].Entries)
		assert.Equal(t, 6, detail.Logs[0].Dropped)
		assert.Equal(t, int64(25), detail.Logs[0].Source)
		page, err := store.Entries(ctx, detail.ID, MainLog, 0, 0)
		require.NoError(t, err)
		require.Len(t, page.Entries, 3)
		assert.Equal(t, "first title", page.Entries[0].Text)
		assert.Equal(t, "[x]", page.Entries[2].Text)
		assert.Empty(t, temps(t, store))
	})

	t.Run("takes the title of the new part when the stored one is empty", func(t *testing.T) {
		store := newStore(t)
		putRange(ctx, t, store, 0, 10, sessionextract.Entry{Time: at(9), Kind: sessionextract.KindAssistant, Text: "reply"})

		putRange(ctx, t, store, 10, 20, user(10, "late title"))

		detail, err := store.Get(ctx, alphaKey().ID())
		require.NoError(t, err)
		assert.Equal(t, "late title", detail.Title)
	})

	t.Run("moves the position when nothing of the new part is kept", func(t *testing.T) {
		store := newStore(t)
		putRange(ctx, t, store, 0, 10, user(10, "a"))

		result, err := store.Put(ctx, alphaKey(), Upload{Log: MainLog, From: 10, To: 20, Dropped: 2, Content: content(t, user(11, "secretive"))}, fakeCleaner{refuse: "secretive"})

		require.NoError(t, err)
		assert.Equal(t, PutResult{Stored: true, Dropped: 1}, result)
		detail, err := store.Get(ctx, alphaKey().ID())
		require.NoError(t, err)
		require.Len(t, detail.Logs, 1)
		assert.Equal(t, int64(20), detail.Logs[0].Source)
		assert.Equal(t, 3, detail.Logs[0].Dropped)
		assert.Equal(t, at(10), detail.LastAt)
		page, err := store.Entries(ctx, detail.ID, MainLog, 0, 0)
		require.NoError(t, err)
		assert.Equal(t, 1, page.Total)
		require.Len(t, page.Entries, 1)
		assert.Empty(t, temps(t, store))
	})

	t.Run("reports moved without a stored log", func(t *testing.T) {
		store := newStore(t)

		result := putRange(ctx, t, store, 10, 20, user(10, "a"))

		assert.Equal(t, PutResult{Moved: true}, result)
		assert.NoDirExists(t, store.sessionDir(alphaKey()))
		assert.Empty(t, temps(t, store))
	})

	t.Run("reports moved for another position and changes nothing", func(t *testing.T) {
		store := newStore(t)
		putRange(ctx, t, store, 0, 10, user(10, "a"))
		path := filepath.Join(store.sessionDir(alphaKey()), "main.jsonl.gz")
		before, err := os.ReadFile(path)
		require.NoError(t, err)

		result := putRange(ctx, t, store, 11, 20, user(11, "b"))

		assert.Equal(t, PutResult{Moved: true}, result)
		after, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Equal(t, before, after)
		assert.Empty(t, temps(t, store))
	})

	t.Run("reports moved for another tool", func(t *testing.T) {
		store := newStore(t)
		putRange(ctx, t, store, 0, 10, user(10, "a"))

		result, err := store.Put(ctx, alphaKey(), Upload{Log: MainLog, Tool: "beta-tool", From: 10, To: 20, Content: content(t, user(11, "b"))}, fakeCleaner{})

		require.NoError(t, err)
		assert.Equal(t, PutResult{Moved: true}, result)
		assert.Empty(t, temps(t, store))
	})

	t.Run("reports moved for an unreadable header", func(t *testing.T) {
		store := newStore(t)
		putRange(ctx, t, store, 0, 10, user(10, "a"))
		path := filepath.Join(store.sessionDir(alphaKey()), "main.jsonl.gz")
		require.NoError(t, os.WriteFile(path, []byte("broken"), 0o600))

		result := putRange(ctx, t, store, 10, 20, user(11, "b"))

		assert.Equal(t, PutResult{Moved: true}, result)
		kept, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Equal(t, "broken", string(kept))
		assert.Empty(t, temps(t, store))
	})

	t.Run("reports moved for a log stored without a position", func(t *testing.T) {
		store := newStore(t)
		legacy(t, store, `{"log":"main","title":"old title","entries":1}`)

		result := putRange(ctx, t, store, 10, 20, user(11, "b"))

		assert.Equal(t, PutResult{Moved: true}, result)
	})

	t.Run("ignores an appended part of a deleted session", func(t *testing.T) {
		store := newStore(t)
		putRange(ctx, t, store, 0, 10, user(10, "a"))
		require.NoError(t, store.Delete(ctx, alphaKey().ID()))

		result := putRange(ctx, t, store, 10, 20, user(11, "b"))

		assert.Equal(t, PutResult{}, result)
		assert.NoDirExists(t, store.sessionDir(alphaKey()))
		assert.Empty(t, temps(t, store))
	})

	t.Run("does not append to a session deleted while cleaning", func(t *testing.T) {
		store := newStore(t)
		putRange(ctx, t, store, 0, 10, user(10, "a"))

		result, err := store.Put(ctx, alphaKey(), Upload{Log: MainLog, From: 10, To: 20, Content: content(t, user(11, "b"))}, fakeCleaner{deleteIn: &store, deleteID: alphaKey().ID()})

		require.NoError(t, err)
		assert.Equal(t, PutResult{}, result)
		assert.NoDirExists(t, store.sessionDir(alphaKey()))
		assert.Empty(t, temps(t, store))
	})

	t.Run("puts several logs of one session at once", func(t *testing.T) {
		store := newStore(t)
		logs := []string{MainLog, "agent-a", "agent-b", "agent-c", "agent-d", "agent-e"}
		first := make([]error, len(logs))
		second := make([]error, len(logs))
		results := make([]PutResult, len(logs))
		bodies := make([]*bytes.Buffer, len(logs))
		parts := make([]*bytes.Buffer, len(logs))
		for i := range logs {
			bodies[i] = content(t, user(10, "a"))
			parts[i] = content(t, user(11, "b"))
		}
		var group sync.WaitGroup

		for i, log := range logs {
			group.Go(func() {
				_, first[i] = store.Put(ctx, alphaKey(), Upload{Log: log, To: 10, Content: bodies[i]}, fakeCleaner{})
				results[i], second[i] = store.Put(ctx, alphaKey(), Upload{Log: log, From: 10, To: 20, Content: parts[i]}, fakeCleaner{})
			})
		}
		group.Wait()

		require.NoError(t, errors.Join(first...))
		require.NoError(t, errors.Join(second...))
		assert.NotContains(t, results, PutResult{Moved: true})
		detail, err := store.Get(ctx, alphaKey().ID())
		require.NoError(t, err)
		assert.Len(t, detail.Logs, len(logs))
		assert.Equal(t, 2*len(logs), detail.Entries)
		assert.Empty(t, temps(t, store))
	})

	t.Run("appends a part sent twice at once only once", func(t *testing.T) {
		store := newStore(t)
		putRange(ctx, t, store, 0, 10, user(10, "a"))
		results := make([]PutResult, 2)
		failures := make([]error, len(results))
		parts := []*bytes.Buffer{content(t, user(11, "b")), content(t, user(11, "b"))}
		var group sync.WaitGroup

		for i := range results {
			group.Go(func() {
				results[i], failures[i] = store.Put(ctx, alphaKey(), Upload{Log: MainLog, From: 10, To: 20, Content: parts[i]}, fakeCleaner{})
			})
		}
		group.Wait()

		require.NoError(t, errors.Join(failures...))
		assert.ElementsMatch(t, []PutResult{{Stored: true, Entries: 1}, {Moved: true}}, results)
		page, err := store.Entries(ctx, alphaKey().ID(), MainLog, 0, 0)
		require.NoError(t, err)
		assert.Equal(t, 2, page.Total)
		assert.Len(t, page.Entries, 2)
	})
}

func TestSpool(t *testing.T) {
	t.Run("creates the store dir and a file the clean-up finds", func(t *testing.T) {
		store := Store{Dir: filepath.Join(t.TempDir(), "extracts")}

		spool, err := store.Spool()
		require.NoError(t, err)
		require.NoError(t, spool.Close())

		temps, err := filepath.Glob(filepath.Join(store.Dir, tempPattern))
		require.NoError(t, err)
		assert.Equal(t, []string{spool.Name()}, temps)
	})
}
