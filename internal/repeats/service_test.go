package repeats

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/extractstore"
	"claude-memory-sync/internal/sessionextract"
)

const failure = "alpha: failed"

type world struct {
	mu      sync.Mutex
	refs    []extractstore.LogRef
	entries map[string][]sessionextract.Entry
	errs    map[string]error
	source  *MockSource
}

func newWorld() *world {
	w := &world{entries: map[string][]sessionextract.Entry{}, errs: map[string]error{}}
	w.source = &MockSource{
		LogsFunc: func(context.Context) ([]extractstore.LogRef, error) { return w.refs, nil },
		ReadLogFunc: func(_ context.Context, ref extractstore.LogRef) ([]sessionextract.Entry, error) {
			w.mu.Lock()
			defer w.mu.Unlock()
			name := ref.Key.Session + "/" + ref.Log
			return w.entries[name], w.errs[name]
		},
	}
	return w
}

func (w *world) add(project, session, log string, entries ...sessionextract.Entry) {
	w.refs = append(w.refs, extractstore.LogRef{
		Key: extractstore.Key{Machine: "alpha-pc", Project: project, Session: session},
		Log: log, Size: 1, ModTime: testTime,
	})
	w.entries[session+"/"+log] = entries
}

func (w *world) service(t *testing.T) *Service {
	t.Helper()
	return New(w.source, filepath.Join(t.TempDir(), "state", "dismissed.json"))
}

func failing(at time.Time) []sessionextract.Entry {
	entry := output(failure)
	entry.Time = at
	return []sessionextract.Entry{numbered(1, call("make")), numbered(1, entry)}
}

func list(t *testing.T, service *Service, query Query) Listing {
	t.Helper()
	listing, err := service.List(t.Context(), query)
	require.NoError(t, err)
	return listing
}

func twoSessions() *world {
	w := newWorld()
	w.add("HOME-alpha", "s1", "main", failing(testTime)...)
	w.add("HOME-beta", "s2", "main", failing(testTime)...)
	return w
}

func TestWarm(t *testing.T) {
	t.Run("reads only new and changed logs", func(t *testing.T) {
		w := twoSessions()
		service := w.service(t)
		require.NoError(t, service.Warm(t.Context()))
		require.NoError(t, service.Warm(t.Context()))
		require.Len(t, w.source.ReadLogCalls(), 2)

		w.refs[0].Size = 2
		w.add("HOME-alpha", "s3", "main")
		require.NoError(t, service.Warm(t.Context()))

		assert.Len(t, w.source.ReadLogCalls(), 4)
	})

	t.Run("reads again when the time changes", func(t *testing.T) {
		w := twoSessions()
		service := w.service(t)
		require.NoError(t, service.Warm(t.Context()))

		w.refs[1].ModTime = testTime.Add(time.Second)
		require.NoError(t, service.Warm(t.Context()))

		assert.Len(t, w.source.ReadLogCalls(), 3)
	})

	t.Run("keeps the result while nothing changes", func(t *testing.T) {
		w := twoSessions()
		w.errs["s2/main"] = errors.New("broken")
		service := w.service(t)
		require.NoError(t, service.Warm(t.Context()))
		first := service.index

		require.NoError(t, service.Warm(t.Context()))

		assert.Same(t, first, service.index)
	})

	t.Run("rebuilds the result when a known log can no longer be read", func(t *testing.T) {
		w := twoSessions()
		service := w.service(t)
		require.NoError(t, service.Warm(t.Context()))

		w.refs[1].Size = 2
		w.errs["s2/main"] = errors.New("broken")
		require.NoError(t, service.Warm(t.Context()))

		assert.Equal(t, 1, service.index.sessions)
	})

	t.Run("fails when the logs cannot be listed", func(t *testing.T) {
		service := New(&MockSource{LogsFunc: func(context.Context) ([]extractstore.LogRef, error) { return nil, domain.ErrInternal }}, "")

		require.ErrorIs(t, service.Warm(t.Context()), domain.ErrInternal)
	})

	t.Run("respects a cancelled context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		require.ErrorIs(t, newWorld().service(t).Warm(ctx), context.Canceled)
	})
}

func TestList(t *testing.T) {
	t.Run("describes a candidate", func(t *testing.T) {
		listing := list(t, twoSessions().service(t), Query{})

		require.Len(t, listing.Candidates, 1)
		got := listing.Candidates[0]
		assert.Regexp(t, `^[0-9a-f]{32}$`, got.ID)
		assert.Equal(t, KindError, got.Kind)
		assert.Equal(t, failure, got.Pattern)
		assert.Equal(t, failure, got.Example)
		assert.Equal(t, 2, got.Count)
		assert.Equal(t, 2, got.Sessions)
		assert.Equal(t, []string{"HOME-alpha", "HOME-beta"}, got.Projects)
		assert.Equal(t, []string{"alpha-pc"}, got.Machines)
		assert.Equal(t, testTime, got.FirstAt)
		assert.Equal(t, testTime, got.LastAt)
		assert.Equal(t, 2, listing.SessionsRead)
		assert.Equal(t, minimumSessions, listing.MinSessions)
		assert.Equal(t, 1, listing.Total)
	})

	t.Run("returns empty slices", func(t *testing.T) {
		listing := list(t, newWorld().service(t), Query{})

		assert.NotNil(t, listing.Candidates)
		assert.NotNil(t, listing.Projects)
	})

	t.Run("finds a sequence across two projects as one candidate", func(t *testing.T) {
		w := newWorld()
		w.add("HOME-alpha", "s1", "main", call("one; two; three"))
		w.add("HOME-beta", "s2", "main", call("three; one; two"))

		listing := list(t, w.service(t), Query{})

		require.Len(t, listing.Candidates, 1)
		assert.Equal(t, "one + three + two", listing.Candidates[0].Pattern)
		assert.Equal(t, "one → two → three", listing.Candidates[0].Example)
		assert.Len(t, listing.Candidates[0].Projects, 2)
	})

	t.Run("forgets removed logs", func(t *testing.T) {
		w := twoSessions()
		service := w.service(t)
		require.Len(t, list(t, service, Query{}).Candidates, 1)

		w.refs = w.refs[:1]

		listing := list(t, service, Query{})
		assert.Empty(t, listing.Candidates)
		assert.Equal(t, 1, listing.SessionsRead)
	})

	t.Run("does not count subagents as sessions", func(t *testing.T) {
		w := newWorld()
		w.add("HOME-alpha", "s1", "main", failing(testTime)...)
		w.add("HOME-alpha", "s1", "agent-one", failing(testTime)...)

		assert.Empty(t, list(t, w.service(t), Query{MinSessions: 1}).Candidates)
	})

	t.Run("applies the minimum of sessions", func(t *testing.T) {
		listing := list(t, twoSessions().service(t), Query{MinSessions: 3})

		assert.Empty(t, listing.Candidates)
		assert.Equal(t, 3, listing.MinSessions)
	})

	t.Run("filters by kind", func(t *testing.T) {
		assert.Empty(t, list(t, twoSessions().service(t), Query{Kind: KindSequence}).Candidates)
	})

	t.Run("filters by project and keeps every project listed", func(t *testing.T) {
		service := twoSessions().service(t)

		listing := list(t, service, Query{Project: "HOME-gamma"})

		assert.Empty(t, listing.Candidates)
		assert.Equal(t, []string{"HOME-alpha", "HOME-beta", "HOME-gamma"}, listing.Projects)
		assert.Len(t, list(t, service, Query{Project: "HOME-beta"}).Candidates, 1)
	})

	t.Run("lists projects whatever the kind and dismissed filters", func(t *testing.T) {
		service := twoSessions().service(t)

		byKind := list(t, service, Query{Kind: KindSequence})
		dismissed := list(t, service, Query{Dismissed: true})
		tooFew := list(t, service, Query{MinSessions: 3})

		assert.Equal(t, []string{"HOME-alpha", "HOME-beta"}, byKind.Projects)
		assert.Equal(t, []string{"HOME-alpha", "HOME-beta"}, dismissed.Projects)
		assert.Empty(t, tooFew.Projects)
	})

	t.Run("sorts by sessions, projects, count and pages", func(t *testing.T) {
		w := newWorld()
		for i := range 3 {
			w.add("HOME-alpha", "s"+strconv.Itoa(i), "main", output("wide: failed"))
		}
		w.add("HOME-alpha", "a1", "main", output("two: failed"))
		w.add("HOME-beta", "a2", "main", output("two: failed"))
		w.add("HOME-alpha", "b1", "main", output("busy: failed"), output("busy: failed"))
		w.add("HOME-alpha", "b2", "main", output("busy: failed"))
		w.add("HOME-alpha", "c1", "main", output("calm: failed"))
		w.add("HOME-alpha", "c2", "main", output("calm: failed"))
		service := w.service(t)

		all := list(t, service, Query{})
		paged := list(t, service, Query{Offset: 1, Limit: 2})
		past := list(t, service, Query{Offset: 9})

		require.Len(t, all.Candidates, 4)
		assert.Equal(t, "wide: failed", all.Candidates[0].Pattern)
		assert.Equal(t, "two: failed", all.Candidates[1].Pattern)
		assert.Equal(t, "busy: failed", all.Candidates[2].Pattern)
		assert.Equal(t, all.Candidates[1:3], paged.Candidates)
		assert.Equal(t, 4, paged.Total)
		assert.Empty(t, past.Candidates)
		assert.NotNil(t, past.Candidates)
	})

	t.Run("skips an unreadable log and tries it again", func(t *testing.T) {
		w := twoSessions()
		w.errs["s2/main"] = errors.New("broken")
		service := w.service(t)
		require.Empty(t, list(t, service, Query{}).Candidates)

		delete(w.errs, "s2/main")

		assert.Len(t, list(t, service, Query{}).Candidates, 1)
	})

	t.Run("skips a log that is gone", func(t *testing.T) {
		w := twoSessions()
		w.errs["s2/main"] = domain.ErrNotFound

		assert.Equal(t, 1, list(t, w.service(t), Query{}).SessionsRead)
	})
}

func TestGet(t *testing.T) {
	t.Run("returns the newest place per session, newest first and capped", func(t *testing.T) {
		w := newWorld()
		for i := range maxPlaces + 1 {
			at := testTime.Add(time.Duration(i) * time.Hour)
			w.add("HOME-alpha", "s"+strconv.Itoa(i), "main", failing(at)...)
		}
		later := testTime.Add(1000 * time.Hour)
		w.add("HOME-alpha", "s0", "agent-one", failing(later)...)
		service := w.service(t)
		id := list(t, service, Query{}).Candidates[0].ID

		detail, err := service.Get(t.Context(), id, 0)

		require.NoError(t, err)
		require.Len(t, detail.Places, maxPlaces)
		assert.Equal(t, maxPlaces+1, detail.Sessions)
		assert.Equal(t, maxPlaces+2, detail.Count)
		assert.Equal(t, Place{
			SessionID: w.refs[0].Key.ID(), Machine: "alpha-pc", Project: "HOME-alpha", Log: "agent-one",
			Entry: 1, Time: later, Text: failure, Command: "make",
		}, detail.Places[0])
		assert.True(t, detail.Places[1].Time.After(detail.Places[2].Time))
	})

	t.Run("does not find an unknown id", func(t *testing.T) {
		_, err := twoSessions().service(t).Get(t.Context(), "nope", 0)

		require.ErrorIs(t, err, domain.ErrNotFound)
	})

	t.Run("does not find a candidate below the minimum", func(t *testing.T) {
		service := twoSessions().service(t)
		id := list(t, service, Query{}).Candidates[0].ID

		_, err := service.Get(t.Context(), id, 3)

		require.ErrorIs(t, err, domain.ErrNotFound)
	})

	t.Run("opens a dismissed candidate", func(t *testing.T) {
		service := twoSessions().service(t)
		id := list(t, service, Query{}).Candidates[0].ID
		require.NoError(t, service.Dismiss(t.Context(), id))

		detail, err := service.Get(t.Context(), id, 0)

		require.NoError(t, err)
		assert.True(t, detail.Dismissed)
	})
}

func TestDismiss(t *testing.T) {
	t.Run("persists and hides the candidate", func(t *testing.T) {
		w := twoSessions()
		service := w.service(t)
		id := list(t, service, Query{}).Candidates[0].ID

		require.NoError(t, service.Dismiss(t.Context(), id))
		first, err := os.ReadFile(service.dismissedFile)
		require.NoError(t, err)
		require.NoError(t, service.Dismiss(t.Context(), id))
		second, err := os.ReadFile(service.dismissedFile)
		require.NoError(t, err)

		assert.Equal(t, string(first), string(second))
		assert.NotContains(t, string(first), failure)
		reopened := New(w.source, service.dismissedFile)
		assert.Empty(t, list(t, reopened, Query{}).Candidates)
		hidden := list(t, reopened, Query{Dismissed: true}).Candidates
		require.Len(t, hidden, 1)
		assert.True(t, hidden[0].Dismissed)
	})

	t.Run("refuses an invalid id", func(t *testing.T) {
		require.ErrorIs(t, newWorld().service(t).Dismiss(t.Context(), "../x"), domain.ErrValidation)
	})

	t.Run("does not replace a broken file", func(t *testing.T) {
		service := twoSessions().service(t)
		service.dismissedFile = filepath.Join(t.TempDir(), "dismissed.json")
		require.NoError(t, os.WriteFile(service.dismissedFile, []byte("{nope"), 0o600))

		require.Error(t, service.Dismiss(t.Context(), "00000000000000000000000000000000"))
		_, err := service.List(t.Context(), Query{})
		require.Error(t, err)
		raw, err := os.ReadFile(service.dismissedFile)
		require.NoError(t, err)
		assert.Equal(t, "{nope", string(raw))
	})
}

func TestRestore(t *testing.T) {
	t.Run("brings the candidate back and can be repeated", func(t *testing.T) {
		service := twoSessions().service(t)
		id := list(t, service, Query{}).Candidates[0].ID
		require.NoError(t, service.Dismiss(t.Context(), id))

		require.NoError(t, service.Restore(t.Context(), id))
		require.NoError(t, service.Restore(t.Context(), id))

		assert.Len(t, list(t, service, Query{}).Candidates, 1)
	})

	t.Run("refuses an invalid id", func(t *testing.T) {
		require.ErrorIs(t, newWorld().service(t).Restore(t.Context(), "ABC"), domain.ErrValidation)
	})

	t.Run("fails on a broken file", func(t *testing.T) {
		service := newWorld().service(t)
		service.dismissedFile = t.TempDir()

		require.Error(t, service.Restore(t.Context(), "00000000000000000000000000000000"))
	})
}
