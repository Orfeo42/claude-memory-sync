package lessons_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/extractstore"
	"claude-memory-sync/internal/lessons"
	"claude-memory-sync/internal/sessionextract"
)

const (
	planBatchBytes = 150_000
	planHalfBytes  = 80_000
	planMinutes    = 100
	planProject    = "HOME-alpha-project"
	planOther      = "HOME-alice-other"
	planID         = "alpha-pc/HOME-alpha-project/one"
	planUndated    = "=== session 0001-01-01 ===\n\n"
)

type memorySource struct {
	refs    []extractstore.LogRef
	entries map[string][]sessionextract.Entry
	listErr error
	readErr error
	broken  map[string]error
}

func (m *memorySource) Logs(context.Context) ([]extractstore.LogRef, error) {
	return m.refs, m.listErr
}

func (m *memorySource) ReadLog(_ context.Context, ref extractstore.LogRef) ([]sessionextract.Entry, error) {
	if m.readErr != nil {
		return nil, m.readErr
	}
	if err := m.broken[ref.Key.Session]; err != nil {
		return nil, err
	}
	return m.entries[ref.Key.Session], nil
}

func (m *memorySource) add(project, session string, entries ...sessionextract.Entry) {
	if m.entries == nil {
		m.entries = map[string][]sessionextract.Entry{}
	}
	m.entries[session] = entries
	m.refs = append(m.refs, extractstore.LogRef{
		Key:     extractstore.Key{Machine: "alpha-pc", Project: project, Session: session},
		Log:     extractstore.MainLog,
		ModTime: planTime(planMinutes),
	})
}

func planTime(minute int) time.Time {
	return time.Date(2026, time.March, 1, 10, 0, 0, 0, time.UTC).Add(time.Duration(minute) * time.Minute)
}

func userAt(minute int, text string) sessionextract.Entry {
	return sessionextract.Entry{Time: planTime(minute), Kind: sessionextract.KindUser, Text: text}
}

func toolAt(minute int) sessionextract.Entry {
	return sessionextract.Entry{Time: planTime(minute), Kind: sessionextract.KindToolCall, Text: "ls"}
}

func userSaid(text string) sessionextract.Entry {
	return sessionextract.Entry{Kind: sessionextract.KindUser, Text: text}
}

func assistantSaid(text string) sessionextract.Entry {
	return sessionextract.Entry{Kind: sessionextract.KindAssistant, Text: text}
}

func planText(t *testing.T, entries ...sessionextract.Entry) string {
	t.Helper()
	source := &memorySource{}
	source.add(planProject, "one", entries...)
	got, err := lessons.Plan(context.Background(), source, nil)
	require.NoError(t, err)
	texts := make([]string, 0, len(got.Batches))
	for _, batch := range got.Batches {
		texts = append(texts, batch.Text)
	}
	return strings.Join(texts, "\n\n")
}

func TestPlan(t *testing.T) {
	ctx := context.Background()

	t.Run("one session becomes one batch", func(t *testing.T) {
		source := &memorySource{}
		source.add(planProject, "one", userAt(1, "first"), userAt(2, "second"), toolAt(3))
		got, err := lessons.Plan(ctx, source, nil)
		require.NoError(t, err)
		assert.Equal(t, []lessons.Batch{{
			Project:  planProject,
			Text:     "=== session 2026-03-01 ===\n\n[user] first\n\n[user] second",
			Passages: []lessons.PlacedPassage{{At: planTime(1), Text: "[user] first"}, {At: planTime(2), Text: "[user] second"}},
			Sessions: 1,
			Read:     map[string]time.Time{planID: planTime(3)},
		}}, got.Batches)
		assert.Zero(t, got.Unreadable)
		assert.Empty(t, got.Empty)
	})

	t.Run("only new entries are taken and category uses the full log", func(t *testing.T) {
		source := &memorySource{}
		source.add(planProject, "one",
			userAt(1, "old"),
			sessionextract.Entry{Time: planTime(2), Kind: sessionextract.KindAssistant, Text: "It must work."},
			userAt(3, "new"),
		)
		got, err := lessons.Plan(ctx, source, map[string]time.Time{planID: planTime(1)})
		require.NoError(t, err)
		require.Len(t, got.Batches, 1)
		assert.Equal(t, "=== session 2026-03-01 ===\n\n[final answer] It must work.\n\n[user] new", got.Batches[0].Text)
	})

	t.Run("new entry is found although the file is older than the last read", func(t *testing.T) {
		source := &memorySource{}
		source.add(planProject, "one", userAt(1, "old"), userAt(3, "new"))
		source.refs[0].ModTime = planTime(0)
		got, err := lessons.Plan(ctx, source, map[string]time.Time{planID: planTime(2)})
		require.NoError(t, err)
		require.Len(t, got.Batches, 1)
		assert.Equal(t, "=== session 2026-03-01 ===\n\n[user] new", got.Batches[0].Text)
	})

	t.Run("fully read session gives nothing", func(t *testing.T) {
		source := &memorySource{}
		source.add(planProject, "one", userAt(1, "old"))
		got, err := lessons.Plan(ctx, source, map[string]time.Time{planID: planTime(1)})
		require.NoError(t, err)
		assert.Empty(t, got.Batches)
		assert.Empty(t, got.Empty)
	})

	t.Run("new entries without passages are empty", func(t *testing.T) {
		source := &memorySource{}
		source.add(planProject, "one", toolAt(1), toolAt(2))
		source.add(planProject, "two", userAt(1, "seen"))
		read := map[string]time.Time{"alpha-pc/HOME-alpha-project/two": planTime(1)}
		got, err := lessons.Plan(ctx, source, read)
		require.NoError(t, err)
		assert.Empty(t, got.Batches)
		assert.Equal(t, map[string]time.Time{planID: planTime(2)}, got.Empty)
	})

	t.Run("subagent logs are ignored", func(t *testing.T) {
		source := &memorySource{}
		source.add(planProject, "one", userAt(1, "text"))
		source.refs[0].Log = "agent-a"
		got, err := lessons.Plan(ctx, source, nil)
		require.NoError(t, err)
		assert.Empty(t, got.Batches)
		assert.Empty(t, got.Empty)
	})

	t.Run("gone log is skipped", func(t *testing.T) {
		source := &memorySource{readErr: domain.Error(domain.ErrNotFound, "gone")}
		source.add(planProject, "one")
		got, err := lessons.Plan(ctx, source, nil)
		require.NoError(t, err)
		assert.Empty(t, got.Batches)
		assert.Zero(t, got.Unreadable)
	})

	t.Run("unreadable session is skipped and counted", func(t *testing.T) {
		source := &memorySource{broken: map[string]error{"one": domain.ErrInternal}}
		source.add(planProject, "one", userAt(1, "lost"))
		source.add(planOther, "two", userAt(2, "kept"))
		got, err := lessons.Plan(ctx, source, nil)
		require.NoError(t, err)
		assert.Equal(t, 1, got.Unreadable)
		assert.Empty(t, got.Empty)
		require.Len(t, got.Batches, 1)
		assert.Equal(t, planOther, got.Batches[0].Project)
	})

	t.Run("list failure is returned", func(t *testing.T) {
		_, err := lessons.Plan(ctx, &memorySource{listErr: domain.ErrInternal}, nil)
		require.ErrorIs(t, err, domain.ErrInternal)
	})

	t.Run("cancelled context stops", func(t *testing.T) {
		cancelled, cancel := context.WithCancel(ctx)
		cancel()
		source := &memorySource{}
		source.add(planProject, "one", userAt(1, "text"))
		_, err := lessons.Plan(cancelled, source, nil)
		require.ErrorIs(t, err, context.Canceled)
	})

	t.Run("all batches are ordered by oldest entry", func(t *testing.T) {
		source := &memorySource{}
		source.add(planProject, "late", userAt(5, "late"))
		source.add(planOther, "early", userAt(1, "early"))
		got, err := lessons.Plan(ctx, source, nil)
		require.NoError(t, err)
		require.Len(t, got.Batches, 2)
		assert.Equal(t, planOther, got.Batches[0].Project)
		assert.Equal(t, planProject, got.Batches[1].Project)
	})

	t.Run("sessions of one project share a batch", func(t *testing.T) {
		source := &memorySource{}
		source.add(planProject, "two", userAt(2, "b"))
		source.add(planProject, "one", userAt(1, "a"))
		got, err := lessons.Plan(ctx, source, nil)
		require.NoError(t, err)
		require.Len(t, got.Batches, 1)
		assert.Equal(t, 2, got.Batches[0].Sessions)
		assert.Equal(t, "=== session 2026-03-01 ===\n\n[user] a\n\n=== session 2026-03-01 ===\n\n[user] b", got.Batches[0].Text)
	})

	t.Run("session is split between passages", func(t *testing.T) {
		source := &memorySource{}
		long := strings.Repeat("a", planHalfBytes)
		source.add(planProject, "one", userAt(1, long), userAt(2, long), toolAt(3))
		got, err := lessons.Plan(ctx, source, nil)
		require.NoError(t, err)
		require.Len(t, got.Batches, 2)
		assert.Equal(t, map[string]time.Time{planID: planTime(1)}, got.Batches[0].Read)
		assert.Equal(t, map[string]time.Time{planID: planTime(3)}, got.Batches[1].Read)
		assert.Equal(t, 1, got.Batches[0].Sessions+got.Batches[1].Sessions)
		assert.True(t, strings.HasPrefix(got.Batches[1].Text, "=== session 2026-03-01 ===\n\n[user] a"))
	})

	t.Run("shared time is not claimed while partly uncovered", func(t *testing.T) {
		source := &memorySource{}
		long := strings.Repeat("a", planHalfBytes)
		source.add(planProject, "one", userAt(1, long), userAt(1, long))
		got, err := lessons.Plan(ctx, source, nil)
		require.NoError(t, err)
		require.Len(t, got.Batches, 2)
		assert.Empty(t, got.Batches[0].Read)
		assert.Equal(t, map[string]time.Time{planID: planTime(1)}, got.Batches[1].Read)
	})

	t.Run("session read before is not read again when it is sent complete later", func(t *testing.T) {
		source := &memorySource{}
		source.add(planProject, "one", userAt(1, "the complete text of a message that was stored shortened before"))
		got, err := lessons.Plan(ctx, source, map[string]time.Time{planID: planTime(1)})
		require.NoError(t, err)
		assert.Empty(t, got.Batches)
		assert.Empty(t, got.Empty)
	})
	t.Run("oversized passage gets a batch of its own and is not cut", func(t *testing.T) {
		source := &memorySource{}
		huge := strings.Repeat("è", planBatchBytes)
		source.add(planProject, "one", userAt(1, "small"), userAt(2, huge), userAt(3, "after"))
		got, err := lessons.Plan(ctx, source, nil)
		require.NoError(t, err)
		require.Len(t, got.Batches, 3)
		assert.Equal(t, "=== session 2026-03-01 ===\n\n[user] "+huge, got.Batches[1].Text)
		assert.Equal(t, map[string]time.Time{planID: planTime(1)}, got.Batches[0].Read)
		assert.Equal(t, map[string]time.Time{planID: planTime(2)}, got.Batches[1].Read)
		assert.Equal(t, map[string]time.Time{planID: planTime(3)}, got.Batches[2].Read)
	})
	t.Run("user text is kept trimmed", func(t *testing.T) {
		got := planText(t, userSaid("  use the other port\n"))
		assert.Equal(t, planUndated+"[user] use the other port", got)
	})

	t.Run("empty user text is skipped", func(t *testing.T) {
		assert.Empty(t, planText(t, userSaid("   ")))
	})

	t.Run("every non empty user entry is kept", func(t *testing.T) {
		got := planText(t, userSaid("Caveat: the port is taken"), userSaid("Stop hook feedback"))
		assert.Equal(t, planUndated+"[user] Caveat: the port is taken\n\n[user] Stop hook feedback", got)
	})

	t.Run("tool entries are ignored and do not separate", func(t *testing.T) {
		got := planText(t,
			assistantSaid("It must run first."),
			sessionextract.Entry{Kind: sessionextract.KindToolCall, Text: "never"},
			sessionextract.Entry{Kind: sessionextract.KindToolOutput, Text: "never"},
			userSaid("ok"),
		)
		assert.Equal(t, planUndated+"[final answer] It must run first.\n\n[user] ok", got)
	})

	t.Run("assistant followed by assistant is between steps", func(t *testing.T) {
		got := planText(t, assistantSaid("This is wrong."), assistantSaid("Never do it."))
		assert.Equal(t, planUndated+"[between steps] This is wrong.\n\n[final answer] Never do it.", got)
	})

	t.Run("signal sentences keep their neighbours and mark gaps", func(t *testing.T) {
		got := planText(t, assistantSaid("One. Two. It failed because of x! Four? Five. Six. Seven:\nwe avoid it\nNine. Ten."))
		assert.Equal(t, planUndated+"[final answer] Two. It failed because of x! Four? [...] Seven: we avoid it Nine.", got)
	})

	t.Run("signal words match whole words in any case", func(t *testing.T) {
		assert.Empty(t, planText(t, assistantSaid("The causeway is mustard. Nevertheless fine.")))
	})

	t.Run("typographic apostrophe matches and is kept", func(t *testing.T) {
		got := planText(t, assistantSaid("It DOESN’T start."))
		assert.Equal(t, planUndated+"[final answer] It DOESN’T start.", got)
	})

	t.Run("fenced code is removed", func(t *testing.T) {
		assert.Empty(t, planText(t, assistantSaid("Run this.\n```\nnever\n```\nDone.\n```\nmust stay open")))
	})

	t.Run("long texts are passed on complete", func(t *testing.T) {
		text := "It must start.\n" + strings.Repeat("a", 169_000) + "\nNever in the middle."
		assert.Equal(t, planUndated+"[user] "+text, planText(t, userSaid(text)))
		assert.Contains(t, planText(t, assistantSaid(text)), "Never in the middle.")
	})

	t.Run("text larger than one model call keeps its start and end", func(t *testing.T) {
		head := strings.Repeat("é", 250_000)
		tail := strings.Repeat("ü", 150_000)
		got := planText(t, userSaid(head+strings.Repeat("a", 700)+tail))
		assert.Equal(t, planUndated+"[user] "+head+"\n[... 700 characters cut ...]\n"+tail, got)
	})

	t.Run("text of an already cut entry is passed on unchanged", func(t *testing.T) {
		text := strings.Repeat("a", 2500) + "\n[... 700 characters cut ...]\n" + strings.Repeat("b", 1500)
		got := planText(t, sessionextract.Entry{Kind: sessionextract.KindUser, Text: text, Cut: 700})
		assert.Equal(t, planUndated+"[user] "+text, got)
	})
}
