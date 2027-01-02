package flows

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/extractstore"
	"claude-memory-sync/internal/habits"
	"claude-memory-sync/internal/llm"
	"claude-memory-sync/internal/runs"
	"claude-memory-sync/internal/sessionextract"
)

const (
	habitsPlaced     = `{"moments":[{"number":1,"habit":"h-a","second":"none"}]}`
	habitsNoMarks    = `{"corrections":[]}`
	habitsLongText   = 80_000
	habitsFirstStep  = stepHabitsPrefix + "1"
	habitsSecondStep = stepHabitsPrefix + "2"
	habitsMainKey    = "alpha-pc/HOME-alpha-project/one/main"
)

type habitsFixture struct {
	runner   *Runner
	rec      *recorded
	refs     []extractstore.LogRef
	entries  map[string][]sessionextract.Entry
	params   map[string]string
	store    *MockHabitStore
	progress *MockLessonsProgress
	sessions *MockSessions
	marks    []string
	sorts    []string
	requests []llm.Request
}

func newHabitsFixture(t *testing.T) *habitsFixture {
	t.Helper()

	f := &habitsFixture{
		entries: map[string][]sessionextract.Entry{},
		params:  map[string]string{ParamHabitsMaxCalls: "10", ParamHabitsMarkModel: "sonnet", ParamHabitsSortModel: "opus"},
		store: &MockHabitStore{
			ListHabitsFunc: func(context.Context) ([]habits.Habit, error) {
				return []habits.Habit{{ID: "h-a", Name: "Alpha"}}, nil
			},
			AddCasesFunc: func(_ context.Context, cases []habits.NewCase) (int, error) { return len(cases), nil },
			DeleteSessionDataFunc: func(context.Context, []habits.SessionScope) (int, error) {
				return 0, nil
			},
			StoreSessionDaysFunc: func(_ context.Context, days []habits.SessionDay) (int, error) { return len(days), nil },
		},
		progress: &MockLessonsProgress{
			LoadFunc:    func() (map[string]time.Time, error) { return map[string]time.Time{}, nil },
			AdvanceFunc: func(map[string]time.Time) error { return nil },
		},
	}

	f.sessions = &MockSessions{
		LogsFunc: func(context.Context) ([]extractstore.LogRef, error) { return f.refs, nil },
		ReadLogFunc: func(_ context.Context, ref extractstore.LogRef) ([]sessionextract.Entry, error) {
			return f.entries[ref.Key.Session], nil
		},
		DeletedFunc:     func(extractstore.Key) (bool, error) { return false, nil },
		DeletedKeysFunc: func(context.Context) ([]extractstore.Key, error) { return nil, nil },
	}

	recorder, rec := newRecorder()
	f.rec = rec
	f.runner = New(Config{}, Deps{
		LLM:      &MockLLM{RunFunc: f.llmRun},
		Recorder: recorder,
		Settings: &MockSettings{
			PromptFunc: func(_ context.Context, name string) (string, error) { return "PROMPT:" + name, nil },
			ParamFunc:  func(_ context.Context, key string) (string, error) { return f.params[key], nil },
		},
		Sessions:       f.sessions,
		Habits:         f.store,
		HabitsProgress: f.progress,
	})
	return f
}

func (f *habitsFixture) addSession(session string, messages ...string) {
	start := time.Date(2026, 3, 1, len(f.refs), 0, 0, 0, time.UTC)
	f.refs = append(f.refs, extractstore.LogRef{Key: extractstore.Key{Machine: "alpha-pc", Project: "HOME-alpha-project", Session: session}, Log: extractstore.MainLog})
	for i, message := range messages {
		f.entries[session] = append(f.entries[session], sessionextract.Entry{Time: start.Add(time.Duration(i) * time.Minute), Kind: sessionextract.KindUser, Text: message})
	}
}

func (f *habitsFixture) llmRun(_ context.Context, req llm.Request) (string, error) {
	f.requests = append(f.requests, req)
	queue := &f.sorts
	if strings.HasPrefix(req.Prompt, "PROMPT:habits-mark") {
		queue = &f.marks
	}
	if len(*queue) == 0 {
		return "", domain.Error(domain.ErrUpstream, "model down")
	}
	answer := (*queue)[0]
	*queue = (*queue)[1:]
	return answer, nil
}

func (f *habitsFixture) run(t *testing.T) {
	t.Helper()
	_, err := f.runner.Run(t.Context(), Habits, runs.TriggerManual)
	require.NoError(t, err)
}

func (f *habitsFixture) counts(t *testing.T) map[string]int {
	t.Helper()
	out := map[string]int{}
	require.NoError(t, json.Unmarshal(f.rec.summary, &out))
	return out
}

func (f *habitsFixture) output(t *testing.T, step string) string {
	t.Helper()
	recorded := f.rec.stepNamed(step)
	require.NotNil(t, recorded.OutputTail, step)
	return *recorded.OutputTail
}

func TestRunnerHabits(t *testing.T) {
	long := strings.Repeat("a", habitsLongText)

	t.Run("nothing new asks no model", func(t *testing.T) {
		f := newHabitsFixture(t)

		f.run(t)

		require.Equal(t, runs.StatusSucceeded, f.rec.status, string(f.rec.summary))
		assert.Empty(t, f.requests)
		assert.Empty(t, f.progress.AdvanceCalls())
		assert.Equal(t, map[string]int{"messages_read": 0, "corrections_found": 0, "corrections_without_habit": 0, "batches_waiting": 0, "sessions_unreadable": 0}, f.counts(t))
	})

	t.Run("a first message only stores days and progress", func(t *testing.T) {
		f := newHabitsFixture(t)
		f.addSession("one", "start")

		f.run(t)

		require.Equal(t, runs.StatusSucceeded, f.rec.status, string(f.rec.summary))
		assert.Empty(t, f.requests)
		require.Len(t, f.store.StoreSessionDaysCalls(), 1)
		assert.Len(t, f.progress.AdvanceCalls(), 1)
	})

	t.Run("no corrections stores no case", func(t *testing.T) {
		f := newHabitsFixture(t)
		f.addSession("one", "start", "next")
		f.marks = []string{habitsNoMarks}

		f.run(t)

		require.Equal(t, runs.StatusSucceeded, f.rec.status, string(f.rec.summary))
		require.Len(t, f.requests, 1)
		assert.Equal(t, "sonnet", f.requests[0].Model)
		assert.Empty(t, f.store.AddCasesCalls())
		assert.Len(t, f.store.StoreSessionDaysCalls(), 1)
		require.Len(t, f.progress.AdvanceCalls(), 1)
		assert.Contains(t, f.progress.AdvanceCalls()[0].Read, habitsMainKey)
		assert.Equal(t, 1, f.counts(t)["messages_read"])
	})

	t.Run("corrections in two groups are sorted and stored", func(t *testing.T) {
		f := newHabitsFixture(t)
		f.addSession("one", long, "no", "still no")
		first := f.entries["one"][1]
		f.entries["one"] = slices.Insert(f.entries["one"], 2, sessionextract.Entry{Time: first.Time.Add(time.Second), Kind: sessionextract.KindAssistant, Text: long})
		f.marks = []string{`{"corrections":[1,2]}`}
		f.sorts = []string{habitsPlaced, `{"moments":[{"number":1,"habit":"none","second":"none"}]}`}

		f.run(t)

		require.Equal(t, runs.StatusSucceeded, f.rec.status, string(f.rec.summary))
		require.Len(t, f.requests, 3)
		assert.Equal(t, "opus", f.requests[1].Model)
		assert.Contains(t, f.requests[1].Schema, `"h-a"`)
		require.Len(t, f.store.AddCasesCalls(), 1)
		cases := f.store.AddCasesCalls()[0].Cases
		require.Len(t, cases, 2)
		require.NotNil(t, cases[0].HabitID)
		assert.Equal(t, "h-a", *cases[0].HabitID)
		assert.Nil(t, cases[1].HabitID)
		assert.Equal(t, long, cases[0].Asked)
		assert.Equal(t, long, cases[1].Said)
		assert.Equal(t, 2, f.counts(t)["corrections_found"])
		assert.Equal(t, 1, f.counts(t)["corrections_without_habit"])
		assert.JSONEq(t, `{"messages":2,"corrections":2,"without_habit":1,"not_correction":0}`, f.output(t, habitsFirstStep))
		assert.JSONEq(t, `{"batches":1,"limit":10,"unreadable":0,"messages":2}`, f.output(t, stepPickSessions))
	})

	t.Run("an invalid mark answer fails the step and leaves the progress", func(t *testing.T) {
		f := newHabitsFixture(t)
		f.addSession("one", "start", "no")
		f.marks = []string{"prose"}

		f.run(t)

		assert.Equal(t, runs.StatusPartial, f.rec.status)
		assert.Equal(t, runs.StepFailed, f.rec.stepNamed(habitsFirstStep).Status)
		assert.Empty(t, f.progress.AdvanceCalls())
		assert.Empty(t, f.store.StoreSessionDaysCalls())
	})

	t.Run("an invalid sort answer fails the step and stores nothing", func(t *testing.T) {
		f := newHabitsFixture(t)
		f.addSession("one", "start", "no")
		f.marks = []string{`{"corrections":[1]}`}
		f.sorts = []string{`{"moments":[]}`}

		f.run(t)

		assert.Equal(t, runs.StatusPartial, f.rec.status)
		assert.Empty(t, f.store.AddCasesCalls())
		assert.Empty(t, f.progress.AdvanceCalls())
		assert.Zero(t, f.counts(t)["corrections_found"])
	})

	t.Run("a failed case store leaves the progress", func(t *testing.T) {
		f := newHabitsFixture(t)
		f.addSession("one", "start", "no")
		f.marks = []string{`{"corrections":[1]}`}
		f.sorts = []string{habitsPlaced}
		f.store.AddCasesFunc = func(context.Context, []habits.NewCase) (int, error) {
			return 0, domain.Error(domain.ErrUpstream, "pipeline down")
		}

		f.run(t)

		assert.Equal(t, runs.StatusPartial, f.rec.status)
		assert.Empty(t, f.store.StoreSessionDaysCalls())
		assert.Empty(t, f.progress.AdvanceCalls())
	})

	t.Run("the limit leaves batches waiting", func(t *testing.T) {
		f := newHabitsFixture(t)
		f.params[ParamHabitsMaxCalls] = "1"
		f.addSession("one", "start", long)
		f.addSession("two", "start", long)
		f.marks = []string{habitsNoMarks}

		f.run(t)

		require.Equal(t, runs.StatusSucceeded, f.rec.status, string(f.rec.summary))
		assert.Len(t, f.requests, 1)
		assert.Equal(t, 1, f.counts(t)["batches_waiting"])
		assert.Len(t, f.progress.AdvanceCalls(), 1)
	})

	t.Run("a limit of zero asks no model", func(t *testing.T) {
		f := newHabitsFixture(t)
		f.params[ParamHabitsMaxCalls] = "0"
		f.addSession("one", "start", "no")

		f.run(t)

		require.Equal(t, runs.StatusSucceeded, f.rec.status, string(f.rec.summary))
		assert.Empty(t, f.requests)
		assert.Equal(t, 1, f.counts(t)["batches_waiting"])
		assert.Empty(t, f.progress.AdvanceCalls())
	})

	t.Run("a later part of a failed session is skipped and another session still runs", func(t *testing.T) {
		f := newHabitsFixture(t)
		f.addSession("one", "start", long, long)
		f.addSession("two", "start", long)
		f.marks = []string{"prose", habitsNoMarks}

		f.run(t)

		assert.Equal(t, runs.StatusPartial, f.rec.status)
		assert.Equal(t, runs.StepSkipped, f.rec.stepNamed(habitsSecondStep).Status)
		assert.Equal(t, runs.StepSucceeded, f.rec.stepNamed(stepHabitsPrefix+"3").Status)
		assert.Len(t, f.requests, 2)
		assert.Equal(t, 1, f.counts(t)["batches_waiting"])
		require.Len(t, f.progress.AdvanceCalls(), 1)
		assert.NotContains(t, f.progress.AdvanceCalls()[0].Read, habitsMainKey)
	})

	t.Run("a session deleted during the run loses its data and the progress advances", func(t *testing.T) {
		f := newHabitsFixture(t)
		f.addSession("one", "start", "no")
		f.addSession("two", "start")
		f.marks = []string{`{"corrections":[1]}`}
		f.sorts = []string{habitsPlaced}
		f.sessions.DeletedFunc = func(key extractstore.Key) (bool, error) { return key.Session == "one", nil }
		var order []string
		f.store.AddCasesFunc = func(_ context.Context, cases []habits.NewCase) (int, error) {
			order = append(order, "cases")
			return len(cases), nil
		}
		f.store.StoreSessionDaysFunc = func(_ context.Context, days []habits.SessionDay) (int, error) {
			order = append(order, "days")
			return len(days), nil
		}
		f.store.DeleteSessionDataFunc = func(context.Context, []habits.SessionScope) (int, error) {
			order = append(order, "delete")
			return 1, nil
		}

		f.run(t)

		require.Equal(t, runs.StatusSucceeded, f.rec.status, string(f.rec.summary))
		assert.Equal(t, []string{"cases", "days", "delete"}, order)
		require.Len(t, f.store.DeleteSessionDataCalls(), 1)
		assert.Equal(t, []habits.SessionScope{{Machine: "alpha-pc", Project: "HOME-alpha-project", Session: "one"}}, f.store.DeleteSessionDataCalls()[0].Scopes)
		assert.Len(t, f.progress.AdvanceCalls(), 1)
	})

	t.Run("no deleted session deletes no data", func(t *testing.T) {
		f := newHabitsFixture(t)
		f.addSession("one", "start", "no")
		f.marks = []string{`{"corrections":[1]}`}
		f.sorts = []string{habitsPlaced}

		f.run(t)

		require.Equal(t, runs.StatusSucceeded, f.rec.status, string(f.rec.summary))
		assert.Len(t, f.sessions.DeletedCalls(), 1)
		assert.Empty(t, f.store.DeleteSessionDataCalls())
		assert.Len(t, f.progress.AdvanceCalls(), 1)
	})

	t.Run("a failed deletion check leaves the progress", func(t *testing.T) {
		f := newHabitsFixture(t)
		f.addSession("one", "start")
		f.sessions.DeletedFunc = func(extractstore.Key) (bool, error) {
			return false, domain.Error(domain.ErrInternal, "marker unreadable")
		}

		f.run(t)

		assert.Equal(t, runs.StatusPartial, f.rec.status)
		assert.Equal(t, runs.StepFailed, f.rec.stepNamed(habitsFirstStep).Status)
		assert.Empty(t, f.progress.AdvanceCalls())
	})

	t.Run("a failed data deletion leaves the progress", func(t *testing.T) {
		f := newHabitsFixture(t)
		f.addSession("one", "start")
		f.sessions.DeletedFunc = func(extractstore.Key) (bool, error) { return true, nil }
		f.store.DeleteSessionDataFunc = func(context.Context, []habits.SessionScope) (int, error) {
			return 0, domain.Error(domain.ErrUpstream, "pipeline down")
		}

		f.run(t)

		assert.Equal(t, runs.StatusPartial, f.rec.status)
		assert.Equal(t, runs.StepFailed, f.rec.stepNamed(habitsFirstStep).Status)
		assert.Empty(t, f.progress.AdvanceCalls())
	})

	t.Run("a marked session loses its data when nothing is new", func(t *testing.T) {
		f := newHabitsFixture(t)
		f.sessions.DeletedKeysFunc = func(context.Context) ([]extractstore.Key, error) {
			return []extractstore.Key{{Machine: "alpha-pc", Project: "HOME-alpha-project", Session: "gone"}}, nil
		}

		f.run(t)

		require.Equal(t, runs.StatusSucceeded, f.rec.status, string(f.rec.summary))
		require.Len(t, f.store.DeleteSessionDataCalls(), 1)
		assert.Equal(t, []habits.SessionScope{{Machine: "alpha-pc", Project: "HOME-alpha-project", Session: "gone"}}, f.store.DeleteSessionDataCalls()[0].Scopes)
	})

	t.Run("two marked sessions are deleted with one call", func(t *testing.T) {
		f := newHabitsFixture(t)
		f.sessions.DeletedKeysFunc = func(context.Context) ([]extractstore.Key, error) {
			return []extractstore.Key{
				{Machine: "alpha-pc", Project: "HOME-alpha-project", Session: "gone"},
				{Machine: "beta-pc", Project: "HOME-beta-project", Session: "lost"},
			}, nil
		}

		f.run(t)

		require.Equal(t, runs.StatusSucceeded, f.rec.status, string(f.rec.summary))
		require.Len(t, f.store.DeleteSessionDataCalls(), 1)
		assert.Equal(t, []habits.SessionScope{
			{Machine: "alpha-pc", Project: "HOME-alpha-project", Session: "gone"},
			{Machine: "beta-pc", Project: "HOME-beta-project", Session: "lost"},
		}, f.store.DeleteSessionDataCalls()[0].Scopes)
	})

	t.Run("more marked sessions than one call takes are deleted in two calls", func(t *testing.T) {
		f := newHabitsFixture(t)
		keys := make([]extractstore.Key, 1001)
		want := make([]habits.SessionScope, len(keys))
		for i := range keys {
			session := "s" + strconv.Itoa(i)
			keys[i] = extractstore.Key{Machine: "alpha-pc", Project: "HOME-alpha-project", Session: session}
			want[i] = habits.SessionScope{Machine: "alpha-pc", Project: "HOME-alpha-project", Session: session}
		}
		f.sessions.DeletedKeysFunc = func(context.Context) ([]extractstore.Key, error) { return keys, nil }

		f.run(t)

		require.Equal(t, runs.StatusSucceeded, f.rec.status, string(f.rec.summary))
		calls := f.store.DeleteSessionDataCalls()
		require.Len(t, calls, 2)
		assert.Len(t, calls[0].Scopes, 1000)
		assert.Len(t, calls[1].Scopes, 1)
		assert.Equal(t, want, slices.Concat(calls[0].Scopes, calls[1].Scopes))
	})

	t.Run("no marked session means no deletion call", func(t *testing.T) {
		f := newHabitsFixture(t)

		f.run(t)

		require.Equal(t, runs.StatusSucceeded, f.rec.status, string(f.rec.summary))
		assert.Len(t, f.sessions.DeletedKeysCalls(), 1)
		assert.Empty(t, f.store.DeleteSessionDataCalls())
	})

	t.Run("the next run deletes what a failed run stored for a deleted session", func(t *testing.T) {
		f := newHabitsFixture(t)
		f.addSession("one", "start", "no")
		f.marks = []string{`{"corrections":[1]}`}
		f.sorts = []string{habitsPlaced}
		f.store.StoreSessionDaysFunc = func(context.Context, []habits.SessionDay) (int, error) {
			return 0, domain.Error(domain.ErrUpstream, "pipeline down")
		}
		f.run(t)
		require.Len(t, f.store.AddCasesCalls(), 1)
		require.Empty(t, f.store.DeleteSessionDataCalls())
		f.refs = nil
		f.sessions.DeletedKeysFunc = func(context.Context) ([]extractstore.Key, error) {
			return []extractstore.Key{{Machine: "alpha-pc", Project: "HOME-alpha-project", Session: "one"}}, nil
		}

		f.run(t)

		require.Equal(t, runs.StatusSucceeded, f.rec.status, string(f.rec.summary))
		require.Len(t, f.store.DeleteSessionDataCalls(), 1)
		assert.Equal(t, []habits.SessionScope{{Machine: "alpha-pc", Project: "HOME-alpha-project", Session: "one"}}, f.store.DeleteSessionDataCalls()[0].Scopes)
	})

	t.Run("unreadable deletion markers fail the step before any model call", func(t *testing.T) {
		f := newHabitsFixture(t)
		f.addSession("one", "start", "no")
		f.sessions.DeletedKeysFunc = func(context.Context) ([]extractstore.Key, error) {
			return nil, domain.Error(domain.ErrInternal, "markers unreadable")
		}

		_, err := f.runner.Run(t.Context(), Habits, runs.TriggerManual)

		require.ErrorIs(t, err, domain.ErrInternal)
		assert.Equal(t, runs.StepFailed, f.rec.stepNamed(stepPickSessions).Status)
		assert.Empty(t, f.requests)
	})

	t.Run("a failed deletion at the start fails the step before any model call", func(t *testing.T) {
		f := newHabitsFixture(t)
		f.addSession("one", "start", "no")
		f.sessions.DeletedKeysFunc = func(context.Context) ([]extractstore.Key, error) {
			return []extractstore.Key{{Machine: "alpha-pc", Project: "HOME-alpha-project", Session: "gone"}}, nil
		}
		f.store.DeleteSessionDataFunc = func(context.Context, []habits.SessionScope) (int, error) {
			return 0, domain.Error(domain.ErrUpstream, "pipeline down")
		}

		_, err := f.runner.Run(t.Context(), Habits, runs.TriggerManual)

		require.ErrorIs(t, err, domain.ErrUpstream)
		assert.Equal(t, runs.StepFailed, f.rec.stepNamed(stepPickSessions).Status)
		assert.Empty(t, f.requests)
	})

	t.Run("an empty habit list fails before any model call", func(t *testing.T) {
		f := newHabitsFixture(t)
		f.addSession("one", "start", "no")
		f.store.ListHabitsFunc = func(context.Context) ([]habits.Habit, error) { return nil, nil }

		_, err := f.runner.Run(t.Context(), Habits, runs.TriggerManual)

		require.ErrorIs(t, err, domain.ErrValidation)
		assert.Equal(t, runs.StatusFailed, f.rec.status)
		assert.Empty(t, f.requests)
		assert.Empty(t, f.progress.AdvanceCalls())
	})
}
