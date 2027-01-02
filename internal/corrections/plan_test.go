package corrections_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/corrections"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/extractstore"
	"claude-memory-sync/internal/habits"
	"claude-memory-sync/internal/sessionextract"
)

const (
	oneID = "alpha-pc/HOME-alpha-project/one"
	twoID = "alpha-pc/HOME-alpha-project/two"
)

type memorySource struct {
	refs    []extractstore.LogRef
	logs    map[string][]sessionextract.Entry
	broken  map[string]error
	listErr error
}

func (m *memorySource) Logs(context.Context) ([]extractstore.LogRef, error) {
	return m.refs, m.listErr
}

func (m *memorySource) ReadLog(_ context.Context, ref extractstore.LogRef) ([]sessionextract.Entry, error) {
	name := ref.Key.Session + "/" + ref.Log
	return m.logs[name], m.broken[name]
}

func (m *memorySource) add(session, log string, entries ...sessionextract.Entry) {
	if m.logs == nil {
		m.logs = map[string][]sessionextract.Entry{}
	}
	m.logs[session+"/"+log] = entries
	m.refs = append(m.refs, extractstore.LogRef{
		Key: extractstore.Key{Machine: "alpha-pc", Project: "HOME-alpha-project", Session: session},
		Log: log,
	})
}

func at(minute int) time.Time {
	return time.Date(2026, time.March, 1, 10, 0, 0, 0, time.UTC).Add(time.Duration(minute) * time.Minute)
}

func user(minute int, text string) sessionextract.Entry {
	return sessionextract.Entry{Time: at(minute), Kind: sessionextract.KindUser, Text: text}
}

func said(minute int, text string) sessionextract.Entry {
	return sessionextract.Entry{Time: at(minute), Kind: sessionextract.KindAssistant, Text: text}
}

func shell(minute, call int, text string) sessionextract.Entry {
	return sessionextract.Entry{Time: at(minute), Kind: sessionextract.KindToolCall, Tool: sessionextract.ToolShell, Text: text, Call: call}
}

func result(minute, call int, text string) sessionextract.Entry {
	return sessionextract.Entry{Time: at(minute), Kind: sessionextract.KindToolOutput, Tool: sessionextract.ToolShell, Text: text, Call: call}
}

func plan(t *testing.T, source *memorySource, read map[string]time.Time) corrections.Planned {
	t.Helper()
	planned, err := corrections.Plan(t.Context(), source, read)
	require.NoError(t, err)
	return planned
}

func users(moments []habits.Moment) []string {
	texts := make([]string, 0, len(moments))
	for _, moment := range moments {
		texts = append(texts, moment.User)
	}
	return texts
}

func TestPlanMoments(t *testing.T) {
	t.Run("builds every field of a moment", func(t *testing.T) {
		source := &memorySource{}
		source.add("one", extractstore.MainLog,
			user(0, "start"), shell(1, 1, "ls\n  -la"), said(2, "first"), said(3, "done"),
			user(4, "no, wrong"), said(5, "sorry"), said(6, "later"))

		got := plan(t, source, nil)

		assert.Equal(t, []habits.Moment{{
			Machine: "alpha-pc", Project: "HOME-alpha-project", Session: "one", At: at(4),
			Asked: "start", Did: "shell: ls -la", Said: "done", User: "no, wrong", Afterward: "sorry",
		}}, got.Moments)
	})

	t.Run("keeps the last four calls cut to 80 characters", func(t *testing.T) {
		source := &memorySource{}
		source.add("one", extractstore.MainLog,
			user(0, "start"), shell(1, 1, "a"), shell(2, 2, "b"), shell(3, 3, "c"), shell(4, 4, "d"),
			shell(5, 5, strings.Repeat("é", 81)), user(6, "no"))

		got := plan(t, source, nil)

		require.Len(t, got.Moments, 1)
		assert.Equal(t, "shell: b; shell: c; shell: d; shell: "+strings.Repeat("é", 80), got.Moments[0].Did)
	})

	t.Run("skips interruption markers and empty messages", func(t *testing.T) {
		source := &memorySource{}
		source.add("one", extractstore.MainLog,
			user(0, sessionextract.InterruptionText), user(1, "start"), said(2, "done"),
			user(3, " "+sessionextract.InterruptionText+"\n"), user(4, "  "), user(5, "no"))

		got := plan(t, source, nil)

		assert.Equal(t, []string{"no"}, users(got.Moments))
		assert.Equal(t, "done", got.Moments[0].Said)
		assert.Equal(t, "start", got.Moments[0].Asked)
	})

	t.Run("leaves afterward empty when the next message comes first", func(t *testing.T) {
		source := &memorySource{}
		source.add("one", extractstore.MainLog, user(0, "start"), user(1, "two"), user(2, "three"), said(3, "reply"))

		got := plan(t, source, nil)

		require.Len(t, got.Moments, 2)
		assert.Empty(t, got.Moments[0].Afterward)
		assert.Equal(t, "reply", got.Moments[1].Afterward)
	})

	t.Run("keeps long texts complete", func(t *testing.T) {
		source := &memorySource{}
		long := strings.Repeat("a", 2000) + strings.Repeat("b", 3000)
		source.add("one", extractstore.MainLog,
			user(0, long), said(1, long), user(2, long), said(3, long))

		got := plan(t, source, nil)

		require.Len(t, got.Moments, 1)
		assert.Equal(t, long, got.Moments[0].Asked)
		assert.Equal(t, long, got.Moments[0].Said)
		assert.Equal(t, long, got.Moments[0].User)
		assert.Equal(t, long, got.Moments[0].Afterward)
	})

	t.Run("orders by session time then message time", func(t *testing.T) {
		source := &memorySource{}
		source.add("one", extractstore.MainLog, user(10, "start"), user(11, "late"))
		source.add("two", extractstore.MainLog, user(0, "start"), user(20, "early"), user(21, "early too"))

		got := plan(t, source, nil)

		assert.Equal(t, []string{"early", "early too", "late"}, users(got.Moments))
	})

	t.Run("gives only new messages and remembers the newest time of each log", func(t *testing.T) {
		source := &memorySource{}
		source.add("one", "agent-a", said(9, "sub"))
		source.add("one", extractstore.MainLog, user(0, "start"), user(1, "old"), user(3, "new"))

		got := plan(t, source, map[string]time.Time{oneID + "/main": at(1)})

		assert.Equal(t, []string{"new"}, users(got.Moments))
		assert.Equal(t, "old", got.Moments[0].Asked)
		assert.Equal(t, map[string]time.Time{oneID + "/main": at(3), oneID + "/agent-a": at(9)}, got.Read)
	})

	t.Run("gives the messages of a main log that arrives after a newer subagent log", func(t *testing.T) {
		source := &memorySource{}
		source.add("one", "agent-a", said(9, "sub"))
		source.add("one", extractstore.MainLog, user(0, "start"), user(1, "late"))

		got := plan(t, source, map[string]time.Time{oneID + "/agent-a": at(9)})

		assert.Equal(t, []string{"late"}, users(got.Moments))
	})

	t.Run("leaves out a session with nothing new", func(t *testing.T) {
		source := &memorySource{}
		source.add("one", extractstore.MainLog, user(0, "start"), user(1, "old"))

		got := plan(t, source, map[string]time.Time{oneID + "/main": at(1)})

		assert.Empty(t, got.Moments)
		assert.Empty(t, got.Days)
		assert.Empty(t, got.Read)
	})
}

func TestPlanDays(t *testing.T) {
	t.Run("counts the whole session per UTC day", func(t *testing.T) {
		source := &memorySource{}
		source.add("one", extractstore.MainLog,
			user(0, "start"), shell(1, 1, "a"), result(1, 1, "alpha: failed"), user(2, sessionextract.InterruptionText),
			user(24*60, "next day"), shell(24*60+1, 2, "b"), result(24*60+1, 2, "fine"))
		source.add("one", "agent-a", user(3, "task"), shell(4, 1, "c"), result(4, 1, "fine"), shell(5, 2, "d"), result(5, 2, "delta: not found"))

		got := plan(t, source, map[string]time.Time{oneID + "/main": at(2)})

		assert.Equal(t, []habits.SessionDay{
			{Machine: "alpha-pc", Project: "HOME-alpha-project", Session: "one", Day: "2026-03-01", Messages: 1, Commands: 3, CommandsWithErrors: 2},
			{Machine: "alpha-pc", Project: "HOME-alpha-project", Session: "one", Day: "2026-03-02", Messages: 1, Commands: 1},
		}, got.Days)
	})

	t.Run("a newer subagent entry makes the session new", func(t *testing.T) {
		source := &memorySource{}
		source.add("one", extractstore.MainLog, user(0, "start"))
		source.add("one", "agent-a", shell(5, 1, "c"))

		got := plan(t, source, map[string]time.Time{oneID + "/main": at(0)})

		assert.Len(t, got.Days, 1)
		assert.Equal(t, map[string]time.Time{oneID + "/main": at(0), oneID + "/agent-a": at(5)}, got.Read)
	})
}

func sessionDay(session string, messages, commands, withErrors int) habits.SessionDay {
	return habits.SessionDay{
		Machine: "alpha-pc", Project: "HOME-alpha-project", Session: session, Day: "2026-03-01",
		Messages: messages, Commands: commands, CommandsWithErrors: withErrors,
	}
}

func TestPlanCopies(t *testing.T) {
	t.Run("counts copied messages and commands once, in the earlier session", func(t *testing.T) {
		source := &memorySource{}
		source.add("two", extractstore.MainLog,
			shell(1, 1, "a"), result(1, 1, "alpha: failed"), user(2, "no"), user(5, "own"), shell(6, 2, "b"))
		source.add("one", extractstore.MainLog,
			user(0, "start"), shell(1, 1, "a"), result(1, 1, "alpha: failed"), user(2, "no"))

		got := plan(t, source, nil)

		assert.Equal(t, []habits.SessionDay{sessionDay("one", 2, 1, 1), sessionDay("two", 1, 1, 0)}, got.Days)
		assert.Equal(t, []string{"no", "own"}, users(got.Moments))
		assert.Equal(t, "one", got.Moments[0].Session)
		assert.Equal(t, "two", got.Moments[1].Session)
	})

	t.Run("knows a copy of a session read on an earlier night", func(t *testing.T) {
		source := &memorySource{}
		source.add("one", extractstore.MainLog, user(0, "start"), shell(1, 1, "a"), user(2, "no"))
		source.add("two", extractstore.MainLog, shell(1, 1, "a"), user(2, "no"), user(5, "own"))

		got := plan(t, source, map[string]time.Time{oneID + "/main": at(2)})

		assert.Equal(t, []string{"own"}, users(got.Moments))
		assert.Equal(t, []habits.SessionDay{sessionDay("two", 1, 0, 0)}, got.Days)
		assert.Equal(t, map[string]time.Time{twoID + "/main": at(5)}, got.Read)
	})

	t.Run("gives a whole copy with the same first time to the session that ends earlier", func(t *testing.T) {
		source := &memorySource{}
		source.add("one", extractstore.MainLog, user(0, "start"), user(1, "no"), user(5, "own"))
		source.add("two", extractstore.MainLog, user(0, "start"), user(1, "no"))

		got := plan(t, source, nil)

		assert.Equal(t, []habits.SessionDay{sessionDay("two", 2, 0, 0), sessionDay("one", 1, 0, 0)}, got.Days)
		require.Len(t, got.Moments, 2)
		assert.Equal(t, "two", got.Moments[0].Session)
		assert.Equal(t, "one", got.Moments[1].Session)
	})

	t.Run("counts equal entries inside one session both", func(t *testing.T) {
		source := &memorySource{}
		source.add("one", extractstore.MainLog,
			user(0, "start"), user(1, "no"), user(1, "no"), shell(2, 1, "a"), shell(2, 1, "a"))

		got := plan(t, source, nil)

		assert.Equal(t, []habits.SessionDay{sessionDay("one", 3, 2, 0)}, got.Days)
		assert.Equal(t, []string{"no", "no"}, users(got.Moments))
	})

	t.Run("gives the first own message after a copied block the copied context", func(t *testing.T) {
		source := &memorySource{}
		source.add("one", extractstore.MainLog, user(0, "start"), user(1, "do it"), shell(2, 1, "a"), said(3, "done"))
		source.add("two", extractstore.MainLog, user(1, "do it"), shell(2, 1, "a"), said(3, "done"), user(4, "wrong"), said(5, "sorry"))

		got := plan(t, source, map[string]time.Time{oneID + "/main": at(3)})

		assert.Equal(t, []habits.Moment{{
			Machine: "alpha-pc", Project: "HOME-alpha-project", Session: "two", At: at(4),
			Asked: "do it", Did: "shell: a", Said: "done", User: "wrong", Afterward: "sorry",
		}}, got.Moments)
	})

	t.Run("gives the first own message a moment when the copied block has no user message", func(t *testing.T) {
		source := &memorySource{}
		source.add("one", extractstore.MainLog, user(0, "start"), shell(2, 1, "a"), said(3, "done"))
		source.add("two", extractstore.MainLog, shell(2, 1, "a"), said(3, "done"), user(4, "wrong"))

		got := plan(t, source, map[string]time.Time{oneID + "/main": at(3)})

		assert.Equal(t, []string{"wrong"}, users(got.Moments))
		assert.Equal(t, "done", got.Moments[0].Said)
		assert.Equal(t, "shell: a", got.Moments[0].Did)
	})

	t.Run("keeps the entries of an unreadable session as its own", func(t *testing.T) {
		source := &memorySource{broken: map[string]error{"one/agent-a": errors.New("broken")}}
		source.add("one", extractstore.MainLog, user(0, "start"), user(1, "no"))
		source.add("one", "agent-a")
		source.add("two", extractstore.MainLog, user(1, "no"), user(5, "own"))

		got := plan(t, source, nil)

		assert.Equal(t, []string{"own"}, users(got.Moments))
		assert.Equal(t, []habits.SessionDay{sessionDay("two", 1, 0, 0)}, got.Days)
	})
}

func TestPlanErrors(t *testing.T) {
	t.Run("an unreadable log leaves its session unread", func(t *testing.T) {
		source := &memorySource{broken: map[string]error{"one/agent-a": errors.New("broken")}}
		source.add("one", extractstore.MainLog, user(0, "start"), user(1, "no"))
		source.add("one", "agent-a")
		source.add("two", extractstore.MainLog, user(0, "start"), user(1, "other"))

		got := plan(t, source, nil)

		assert.Equal(t, 1, got.Unreadable)
		assert.Equal(t, []string{"other"}, users(got.Moments))
		assert.Equal(t, map[string]time.Time{twoID + "/main": at(1)}, got.Read)
		assert.Len(t, got.Days, 1)
	})

	t.Run("a log that is gone is skipped", func(t *testing.T) {
		source := &memorySource{broken: map[string]error{"one/agent-a": domain.ErrNotFound}}
		source.add("one", extractstore.MainLog, user(0, "start"), user(1, "no"))
		source.add("one", "agent-a")

		got := plan(t, source, nil)

		assert.Zero(t, got.Unreadable)
		assert.Equal(t, []string{"no"}, users(got.Moments))
	})

	t.Run("a failed log list stops the plan", func(t *testing.T) {
		_, err := corrections.Plan(t.Context(), &memorySource{listErr: domain.ErrInternal}, nil)

		require.ErrorIs(t, err, domain.ErrInternal)
	})

	t.Run("a cancelled context stops the plan", func(t *testing.T) {
		source := &memorySource{}
		source.add("one", extractstore.MainLog, user(0, "start"))
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		_, err := corrections.Plan(ctx, source, nil)

		require.ErrorIs(t, err, context.Canceled)
	})
}

func TestPlanUnansweredMessages(t *testing.T) {
	t.Run("two messages in a row get the same asked, did and said", func(t *testing.T) {
		source := &memorySource{}
		source.add("one", extractstore.MainLog,
			user(0, "start"), shell(1, 1, "a"), said(2, "done"), user(3, "no"), user(4, "still no"))

		got := plan(t, source, nil)

		assert.Equal(t, []habits.Moment{
			{
				Machine: "alpha-pc", Project: "HOME-alpha-project", Session: "one", At: at(3),
				Asked: "start", Did: "shell: a", Said: "done", User: "no",
			},
			{
				Machine: "alpha-pc", Project: "HOME-alpha-project", Session: "one", At: at(4),
				Asked: "start", Did: "shell: a", Said: "done", User: "still no",
			},
		}, got.Moments)
	})

	t.Run("three messages in a row get the same asked, did and said", func(t *testing.T) {
		source := &memorySource{}
		source.add("one", extractstore.MainLog,
			user(0, "start"), shell(1, 1, "a"), said(2, "done"), user(3, "no"), user(4, "still no"), user(5, "stop"))

		got := plan(t, source, nil)

		assert.Equal(t, []habits.Moment{
			{
				Machine: "alpha-pc", Project: "HOME-alpha-project", Session: "one", At: at(3),
				Asked: "start", Did: "shell: a", Said: "done", User: "no",
			},
			{
				Machine: "alpha-pc", Project: "HOME-alpha-project", Session: "one", At: at(4),
				Asked: "start", Did: "shell: a", Said: "done", User: "still no",
			},
			{
				Machine: "alpha-pc", Project: "HOME-alpha-project", Session: "one", At: at(5),
				Asked: "start", Did: "shell: a", Said: "done", User: "stop",
			},
		}, got.Moments)
	})

	t.Run("the answer starts the exchange of the last unanswered message", func(t *testing.T) {
		source := &memorySource{}
		source.add("one", extractstore.MainLog,
			user(0, "start"), shell(1, 1, "a"), said(2, "done"), user(3, "no"), user(4, "still no"),
			shell(5, 2, "b"), said(6, "fixed"), user(7, "good"))

		got := plan(t, source, nil)

		require.Len(t, got.Moments, 3)
		assert.Equal(t, habits.Moment{
			Machine: "alpha-pc", Project: "HOME-alpha-project", Session: "one", At: at(7),
			Asked: "still no", Did: "shell: b", Said: "fixed", User: "good",
		}, got.Moments[2])
	})

	t.Run("a tool call alone starts the new exchange", func(t *testing.T) {
		source := &memorySource{}
		source.add("one", extractstore.MainLog,
			user(0, "start"), said(1, "done"), user(2, "no"), shell(3, 1, "b"), user(4, "wrong"))

		got := plan(t, source, nil)

		require.Len(t, got.Moments, 2)
		assert.Equal(t, "no", got.Moments[1].Asked)
		assert.Equal(t, "shell: b", got.Moments[1].Did)
		assert.Empty(t, got.Moments[1].Said)
	})

	t.Run("the second message at the start of a log has the first as asked", func(t *testing.T) {
		source := &memorySource{}
		source.add("one", extractstore.MainLog, user(0, "start"), user(1, "two"))

		got := plan(t, source, nil)

		require.Len(t, got.Moments, 1)
		assert.Equal(t, "start", got.Moments[0].Asked)
		assert.Empty(t, got.Moments[0].Did)
		assert.Empty(t, got.Moments[0].Said)
	})
}
