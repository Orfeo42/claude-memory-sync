package extractstore

import (
	"bytes"
	"compress/gzip"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/sessionextract"
)

const (
	sessionOne = "11111111-1111-1111-1111-111111111111"
	sessionTwo = "22222222-2222-2222-2222-222222222222"
)

type fakeCleaner struct {
	refuse   string
	deleteIn *Store
	deleteID string
}

func (f fakeCleaner) CleanEntry(entry sessionextract.Entry) (sessionextract.Entry, bool) {
	if f.deleteIn != nil {
		if err := f.deleteIn.Delete(context.Background(), f.deleteID); err != nil {
			return sessionextract.Entry{}, false
		}
	}
	if f.refuse != "" && strings.Contains(entry.Text, f.refuse) {
		return sessionextract.Entry{}, false
	}
	entry.Text = strings.ReplaceAll(entry.Text, "orchid", "[x]")
	return entry, true
}

func key(machine, project, session string) Key {
	return Key{Machine: machine, Project: project, Session: session}
}

func alphaKey() Key {
	return key("alpha-pc", "HOME-alpha-project", sessionOne)
}

func at(hour int) time.Time {
	return time.Date(2026, 12, 1, hour, 0, 0, 0, time.UTC)
}

func user(hour int, text string) sessionextract.Entry {
	return sessionextract.Entry{Time: at(hour), Kind: sessionextract.KindUser, Text: text}
}

func gz(t *testing.T, plain string) *bytes.Buffer {
	t.Helper()
	var buffer bytes.Buffer
	writer := gzip.NewWriter(&buffer)
	_, err := writer.Write([]byte(plain))
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	return &buffer
}

func content(t *testing.T, entries ...sessionextract.Entry) *bytes.Buffer {
	t.Helper()
	var plain bytes.Buffer
	require.NoError(t, sessionextract.WriteEntries(&plain, entries))
	return gz(t, plain.String())
}

func put(ctx context.Context, t *testing.T, store Store, k Key, log string, entries ...sessionextract.Entry) {
	t.Helper()
	result, err := store.Put(ctx, k, Upload{Log: log, Content: content(t, entries...)}, fakeCleaner{})
	require.NoError(t, err)
	require.True(t, result.Stored)
}

func putRange(ctx context.Context, t *testing.T, store Store, from, to int64, entries ...sessionextract.Entry) PutResult {
	t.Helper()
	result, err := store.Put(ctx, alphaKey(), Upload{Log: MainLog, From: from, To: to, Content: content(t, entries...)}, fakeCleaner{})
	require.NoError(t, err)
	return result
}

func appended(ctx context.Context, t *testing.T) Store {
	t.Helper()
	store := newStore(t)
	putRange(ctx, t, store, 0, 10, user(10, "first title"))
	putRange(ctx, t, store, 10, 20, user(11, "second"))
	putRange(ctx, t, store, 20, 30, user(12, "third"))
	return store
}

func legacy(t *testing.T, store Store, header string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(store.sessionDir(alphaKey()), 0o700))
	data := append(gz(t, header).Bytes(), content(t, user(10, "old entry")).Bytes()...)
	require.NoError(t, os.WriteFile(filepath.Join(store.sessionDir(alphaKey()), "main.jsonl.gz"), data, 0o600))
}

func newStore(t *testing.T) Store {
	t.Helper()
	return Store{Dir: filepath.Join(t.TempDir(), "extracts")}
}

func temps(t *testing.T, store Store) []string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(store.Dir, ".put-*"))
	require.NoError(t, err)
	return found
}

func list(ctx context.Context, t *testing.T, store Store, query Query) Listing {
	t.Helper()
	listing, err := store.List(ctx, query)
	require.NoError(t, err)
	return listing
}

func TestKeyID(t *testing.T) {
	t.Run("is 32 hex characters and stable", func(t *testing.T) {
		assert.Regexp(t, "^[0-9a-f]{32}$", alphaKey().ID())
		first := alphaKey().ID()
		assert.Equal(t, first, key("alpha-pc", "HOME-alpha-project", sessionOne).ID())
	})

	t.Run("separates the parts", func(t *testing.T) {
		assert.NotEqual(t, key("ab", "c", sessionOne).ID(), key("a", "bc", sessionOne).ID())
	})
}

func TestKeyValidate(t *testing.T) {
	t.Run("accepts a normal key", func(t *testing.T) {
		require.NoError(t, alphaKey().Validate())
	})

	t.Run("accepts a project ending in lock", func(t *testing.T) {
		require.NoError(t, key("alpha-pc", "x.lock", sessionOne).Validate())
	})

	t.Run("rejects a dot machine", func(t *testing.T) {
		require.ErrorIs(t, key("..", "p", sessionOne).Validate(), domain.ErrValidation)
	})

	t.Run("rejects a too long machine", func(t *testing.T) {
		require.ErrorIs(t, key(strings.Repeat("a", 251), "p", sessionOne).Validate(), domain.ErrValidation)
	})

	t.Run("rejects a dot project", func(t *testing.T) {
		require.ErrorIs(t, key("alpha-pc", ".", sessionOne).Validate(), domain.ErrValidation)
	})

	t.Run("rejects a parent project", func(t *testing.T) {
		require.ErrorIs(t, key("alpha-pc", "..", sessionOne).Validate(), domain.ErrValidation)
	})

	t.Run("rejects a slash project", func(t *testing.T) {
		require.ErrorIs(t, key("alpha-pc", "a/b", sessionOne).Validate(), domain.ErrValidation)
	})

	t.Run("rejects a project over the file name limit", func(t *testing.T) {
		require.ErrorIs(t, key("alpha-pc", strings.Repeat("é", 150), sessionOne).Validate(), domain.ErrValidation)
	})

	t.Run("accepts a session that is not a uuid", func(t *testing.T) {
		require.NoError(t, key("alpha-pc", "p", "Ses_01HZX4-abc").Validate())
	})

	t.Run("rejects a session with a dot", func(t *testing.T) {
		require.ErrorIs(t, key("alpha-pc", "p", "x.deleted").Validate(), domain.ErrValidation)
	})

	t.Run("rejects a session starting with a dash", func(t *testing.T) {
		require.ErrorIs(t, key("alpha-pc", "p", "-x").Validate(), domain.ErrValidation)
	})

	t.Run("rejects a session path", func(t *testing.T) {
		require.ErrorIs(t, key("alpha-pc", "p", "../x").Validate(), domain.ErrValidation)
	})
}

func TestValidLog(t *testing.T) {
	t.Run("accepts main", func(t *testing.T) {
		assert.True(t, ValidLog("main"))
	})

	t.Run("accepts an agent log", func(t *testing.T) {
		assert.True(t, ValidLog("agent-"+strings.Repeat("a", 64)))
	})

	t.Run("rejects an empty agent name", func(t *testing.T) {
		assert.False(t, ValidLog("agent-"))
	})

	t.Run("rejects a long agent name", func(t *testing.T) {
		assert.False(t, ValidLog("agent-"+strings.Repeat("a", 65)))
	})

	t.Run("rejects a path", func(t *testing.T) {
		assert.False(t, ValidLog("agent-../x"))
	})
}

func TestUploadValidate(t *testing.T) {
	t.Run("accepts an allowed log and count", func(t *testing.T) {
		assert.NoError(t, Upload{Log: MainLog, Dropped: 2}.Validate())
	})

	t.Run("rejects an escaping log name", func(t *testing.T) {
		assert.ErrorIs(t, Upload{Log: "../main"}.Validate(), domain.ErrValidation)
	})

	t.Run("rejects a negative dropped count", func(t *testing.T) {
		assert.ErrorIs(t, Upload{Log: MainLog, Dropped: -1}.Validate(), domain.ErrValidation)
	})

	t.Run("accepts a range", func(t *testing.T) {
		assert.NoError(t, Upload{Log: MainLog, From: 10, To: 20}.Validate())
	})

	t.Run("accepts an empty range", func(t *testing.T) {
		assert.NoError(t, Upload{Log: MainLog, From: 10, To: 10}.Validate())
	})

	t.Run("rejects a negative start", func(t *testing.T) {
		assert.ErrorIs(t, Upload{Log: MainLog, From: -1}.Validate(), domain.ErrValidation)
	})

	t.Run("rejects a negative end", func(t *testing.T) {
		assert.ErrorIs(t, Upload{Log: MainLog, To: -1}.Validate(), domain.ErrValidation)
	})

	t.Run("rejects an end before the start", func(t *testing.T) {
		assert.ErrorIs(t, Upload{Log: MainLog, From: 20, To: 10}.Validate(), domain.ErrValidation)
	})
}
