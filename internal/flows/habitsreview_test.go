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
	"claude-memory-sync/internal/habits"
	"claude-memory-sync/internal/llm"
	"claude-memory-sync/internal/notify"
	"claude-memory-sync/internal/runs"
)

const (
	reviewFound   = `{"patterns":[{"name":"Guesses facts","definition":"d","instead":"i","signs":["s"],"not_this":["n"],"why_not_covered":"w","cases":[1,2,3,4,5]}]}`
	reviewNothing = `{"patterns":[]}`
	reviewDefined = `{"changes":[{"habit":"h-a","name":"Alpha","definition":"clearer","instead":"i","signs":["s"],"not_this":["n"],"reason":"r","cases":[1]}]}`
	reviewNoDef   = `{"changes":[]}`
)

type reviewFixture struct {
	runner   *Runner
	rec      *recorded
	store    *MockHabitStore
	notifier *MockNotifier
	cases    []habits.Case
	finds    []string
	defines  []string
	requests []llm.Request
	state    habits.ReviewState
}

func reviewCase(number int, decided *time.Time, sorted, final *string) habits.Case {
	verdict := habits.VerdictCounted
	return habits.Case{
		ID: "c" + strconv.Itoa(number), DecidedAt: decided, SortedHabitID: sorted, SortedVerdict: &verdict,
		NewCase: habits.NewCase{
			Moment:  habits.Moment{Machine: "m", Project: "p", Session: "s" + strconv.Itoa(number%3), At: time.Date(2026, 5, number, 0, 0, 0, 0, time.UTC), User: "no " + strconv.Itoa(number)},
			HabitID: final, Verdict: habits.VerdictCounted,
		},
	}
}

func newReviewFixture(t *testing.T) *reviewFixture {
	t.Helper()
	habitA := "h-a"
	last := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
	decided := last.AddDate(0, 0, 1)
	f := &reviewFixture{
		finds:   []string{reviewFound, reviewFound, reviewNothing},
		defines: []string{reviewDefined},
		state:   habits.ReviewState{LastUntil: &last, Now: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)},
		cases: []habits.Case{
			reviewCase(6, &decided, nil, &habitA),
			reviewCase(5, nil, &habitA, &habitA),
			reviewCase(4, nil, &habitA, &habitA),
			reviewCase(3, nil, &habitA, &habitA),
			reviewCase(2, nil, &habitA, &habitA),
			reviewCase(1, nil, &habitA, &habitA),
		},
		notifier: newNotifier(),
	}
	f.store = &MockHabitStore{
		HabitReviewStateFunc: func(context.Context) (habits.ReviewState, error) { return f.state, nil },
		ListHabitsFunc: func(context.Context) ([]habits.Habit, error) {
			return []habits.Habit{{ID: "h-a", Name: "Alpha", Definition: "d", Instead: "i", Signs: []string{"s"}, NotThis: []string{"n"}}}, nil
		},
		ListHabitSuggestionsFunc: func(context.Context, habits.SuggestionStatus) ([]habits.Suggestion, error) { return nil, nil },
		ListCasesFunc:            func(context.Context, habits.CaseFilter) ([]habits.Case, error) { return f.cases, nil },
		AddHabitReviewFunc:       func(context.Context, habits.Review) ([]habits.Suggestion, error) { return nil, nil },
	}
	recorder, rec := newRecorder()
	f.rec = rec
	f.runner = New(Config{}, Deps{
		LLM:      &MockLLM{RunFunc: f.llmRun},
		Recorder: recorder,
		Settings: &MockSettings{
			PromptFunc: func(_ context.Context, name string) (string, error) { return "PROMPT:" + name, nil },
			ParamFunc: func(_ context.Context, key string) (string, error) {
				if key == ParamNotifyURL {
					return "https://hook.example/x", nil
				}
				return "opus", nil
			},
		},
		Habits:   f.store,
		Notifier: f.notifier,
	})
	return f
}

func (f *reviewFixture) llmRun(_ context.Context, req llm.Request) (string, error) {
	f.requests = append(f.requests, req)
	queue := &f.defines
	if strings.HasPrefix(req.Prompt, "PROMPT:habits-review") {
		queue = &f.finds
	}
	if len(*queue) == 0 {
		return "", domain.Error(domain.ErrUpstream, "model down")
	}
	answer := (*queue)[0]
	*queue = (*queue)[1:]
	if answer == "" {
		return "", domain.Error(domain.ErrUpstream, "model down")
	}
	return answer, nil
}

func (f *reviewFixture) run(t *testing.T) {
	t.Helper()
	_, err := f.runner.Run(t.Context(), HabitsReview, runs.TriggerManual)
	require.NoError(t, err)
}

func (f *reviewFixture) counts(t *testing.T) map[string]int {
	t.Helper()
	out := map[string]int{}
	require.NoError(t, json.Unmarshal(f.rec.summary, &out))
	return out
}

func (f *reviewFixture) review(t *testing.T) habits.Review {
	t.Helper()
	require.Len(t, f.store.AddHabitReviewCalls(), 1)
	return f.store.AddHabitReviewCalls()[0].Review
}

func TestRunnerHabitsReview(t *testing.T) {
	t.Run("finds habits, improves definitions, saves and notifies", func(t *testing.T) {
		f := newReviewFixture(t)

		f.run(t)

		require.Equal(t, runs.StatusSucceeded, f.rec.status, string(f.rec.summary))
		assert.Equal(t, map[string]int{"cases_read": 6, "cases_moved": 1, "cases_left_out": 0, "moved_left_out": 0, "habits_suggested": 1, "definitions_suggested": 1}, f.counts(t))
		require.Len(t, f.requests, 4)
		for _, req := range f.requests {
			assert.Equal(t, "opus", req.Model)
			assert.NotEmpty(t, req.Schema)
		}
		assert.Contains(t, f.requests[0].Prompt, "SORTED INTO none\nUSER CHOSE h-a\n")
		assert.Contains(t, f.requests[1].Prompt, "CASE 1 (session 1, sorted into: Alpha)\nUSER ASKED BEFORE")
		assert.Less(t, strings.Index(f.requests[1].Prompt, "no 1"), strings.Index(f.requests[1].Prompt, "no 6"))
		assert.Greater(t, strings.Index(f.requests[2].Prompt, "no 1"), strings.Index(f.requests[2].Prompt, "no 6"))
		review := f.review(t)
		assert.Equal(t, f.state.Now, review.Until)
		require.Len(t, review.Suggestions, 2)
		assert.Equal(t, habits.SuggestionNew, review.Suggestions[0].Kind)
		assert.Equal(t, 2, review.Suggestions[0].RunsFound)
		assert.Equal(t, []string{"c1", "c2", "c3", "c4", "c5"}, review.Suggestions[0].CaseIDs)
		assert.Equal(t, habits.SuggestionDefinition, review.Suggestions[1].Kind)
		assert.Equal(t, []string{"c6"}, review.Suggestions[1].CaseIDs)
		require.Len(t, f.notifier.SendCalls(), 1)
		event := f.notifier.SendCalls()[0].Ev
		assert.Equal(t, "#/inbox", event.ReportPath)
		assert.Equal(t, []notify.Suggestion{{Kind: "new", Name: "Guesses facts", Reason: "w"}, {Kind: "definition", Name: "Alpha", Reason: "r"}}, event.Suggestions)
		filter := f.store.ListCasesCalls()[0].Filter
		assert.Equal(t, f.state.LastUntil, filter.ChangedAfter)
		assert.Equal(t, f.state.Now, *filter.ChangedUntil)
	})

	t.Run("no suggestion is saved without a notification", func(t *testing.T) {
		f := newReviewFixture(t)
		f.finds = []string{reviewNothing, reviewNothing, reviewNothing}
		f.defines = []string{reviewNoDef}

		f.run(t)

		require.Equal(t, runs.StatusSucceeded, f.rec.status, string(f.rec.summary))
		assert.NotNil(t, f.review(t).Suggestions)
		assert.Empty(t, f.review(t).Suggestions)
		assert.Empty(t, f.notifier.SendCalls())
	})

	skipped := func(t *testing.T, f *reviewFixture) {
		t.Helper()
		f.run(t)

		require.Equal(t, runs.StatusSucceeded, f.rec.status, string(f.rec.summary))
		assert.Empty(t, f.requests)
		step := f.rec.stepNamed(stepFindPrefix + "1")
		assert.Equal(t, runs.StepSkipped, step.Status)
		require.NotNil(t, step.OutputTail)
		assert.Equal(t, "fewer than 5 corrections from 3 sessions; they are read again next time", *step.OutputTail)
		assert.Empty(t, f.store.AddHabitReviewCalls())
		assert.Empty(t, f.notifier.SendCalls())
	}

	t.Run("four cases in the first run store nothing", func(t *testing.T) {
		f := newReviewFixture(t)
		f.state.LastUntil = nil
		f.cases = []habits.Case{f.cases[0], f.cases[3], f.cases[4], f.cases[5]}

		skipped(t, f)
	})

	t.Run("too few sessions store nothing", func(t *testing.T) {
		f := newReviewFixture(t)
		for i := range f.cases {
			f.cases[i].Session = "only"
		}

		skipped(t, f)
	})

	t.Run("only the newest counted cases are read", func(t *testing.T) {
		f := newReviewFixture(t)
		f.cases = nil
		for number := habitsReviewMaxCases + 1; number > 0; number-- {
			f.cases = append(f.cases, reviewCase(number, nil, nil, nil))
		}

		f.run(t)

		assert.Equal(t, habitsReviewMaxCases, f.counts(t)["cases_read"])
		assert.Equal(t, 1, f.counts(t)["cases_left_out"])
		require.NotEmpty(t, f.requests)
		assert.Contains(t, f.requests[0].Prompt, "  no "+strconv.Itoa(habitsReviewMaxCases+1)+"\n")
		assert.NotContains(t, f.requests[0].Prompt, "  no 1\n")
	})

	t.Run("only the newest moved cases are read", func(t *testing.T) {
		f := newReviewFixture(t)
		habitA := "h-a"
		decided := f.state.LastUntil.Add(time.Hour)
		f.cases = nil
		for number := habitsReviewMaxCases + 1; number > 0; number-- {
			f.cases = append(f.cases, reviewCase(number, &decided, nil, &habitA))
		}

		f.run(t)

		assert.Equal(t, habitsReviewMaxCases, f.counts(t)["cases_moved"])
		assert.Equal(t, 1, f.counts(t)["moved_left_out"])
		require.NotEmpty(t, f.requests)
		assert.NotContains(t, f.requests[0].Prompt, "  no 1\n")
	})

	twoHabits := func(context.Context) ([]habits.Habit, error) {
		return []habits.Habit{
			{ID: "h-a", Name: "Alpha", Definition: "d", Instead: "i", Signs: []string{"s"}, NotThis: []string{"n"}},
			{ID: "h-b", Name: "Beta", Definition: "d", Instead: "i"},
		}, nil
	}
	waiting := func(ids ...string) func(context.Context, habits.SuggestionStatus) ([]habits.Suggestion, error) {
		return func(context.Context, habits.SuggestionStatus) ([]habits.Suggestion, error) {
			out := make([]habits.Suggestion, 0, len(ids))
			for _, id := range ids {
				out = append(out, habits.Suggestion{Status: habits.SuggestionPending, NewSuggestion: habits.NewSuggestion{Kind: habits.SuggestionDefinition, HabitID: &id}})
			}
			return out, nil
		}
	}

	t.Run("an entry for an open habit is dropped and the valid one kept", func(t *testing.T) {
		f := newReviewFixture(t)
		f.store.ListHabitsFunc = twoHabits
		f.store.ListHabitSuggestionsFunc = waiting("h-b")
		open := `{"habit":"h-b","name":"Beta","definition":"x","instead":"i","signs":[],"not_this":[],"reason":"r","cases":[1]}`
		f.defines = []string{strings.Replace(reviewDefined, `{"changes":[`, `{"changes":[`+open+`,`, 1)}

		f.run(t)

		require.Equal(t, runs.StatusSucceeded, f.rec.status, string(f.rec.summary))
		assert.Contains(t, f.requests[0].Schema, `"enum":["h-a"]`)
		assert.Equal(t, `{"definitions":1,"dropped":1}`, *f.rec.stepNamed(stepDefine).OutputTail)
		assert.Equal(t, 1, f.counts(t)["definitions_suggested"])
	})

	t.Run("every habit waiting skips the definitions", func(t *testing.T) {
		f := newReviewFixture(t)
		f.store.ListHabitSuggestionsFunc = waiting("h-a")

		f.run(t)

		require.Equal(t, runs.StatusSucceeded, f.rec.status, string(f.rec.summary))
		assert.Len(t, f.requests, 3)
		step := f.rec.stepNamed(stepDefine)
		assert.Equal(t, runs.StepSkipped, step.Status)
		assert.Equal(t, "every habit has a definition waiting for a decision", *step.OutputTail)
		assert.Len(t, f.review(t).Suggestions, 1)
	})

	t.Run("an invalid pattern is counted as dropped", func(t *testing.T) {
		f := newReviewFixture(t)
		mixed := strings.Replace(reviewFound, `{"patterns":[`, `{"patterns":[{"name":"","definition":"d","instead":"i","signs":[],"not_this":[],"why_not_covered":"w","cases":[1]},`, 1)
		f.finds = []string{mixed, reviewFound, reviewNothing}

		f.run(t)

		assert.Equal(t, `{"patterns":1,"dropped":1}`, *f.rec.stepNamed(stepFindPrefix + "1").OutputTail)
		assert.Equal(t, 1, f.counts(t)["habits_suggested"])
	})

	t.Run("a move to a habit younger than the case does not count", func(t *testing.T) {
		f := newReviewFixture(t)
		f.store.ListHabitsFunc = func(context.Context) ([]habits.Habit, error) {
			return []habits.Habit{{ID: "h-a", Name: "Alpha", CreatedAt: f.state.Now}}, nil
		}

		f.run(t)

		assert.Zero(t, f.counts(t)["cases_moved"])
		assert.Equal(t, runs.StepSkipped, f.rec.stepNamed(stepDefine).Status)
	})

	t.Run("one failed call leaves the others counting", func(t *testing.T) {
		f := newReviewFixture(t)
		f.finds = []string{"", reviewFound, reviewFound}

		f.run(t)

		assert.Equal(t, runs.StatusPartial, f.rec.status)
		assert.Equal(t, runs.StepFailed, f.rec.stepNamed(stepFindPrefix+"1").Status)
		assert.Len(t, f.review(t).Suggestions, 2)
		require.Len(t, f.notifier.SendCalls(), 1)
		assert.Equal(t, "#/inbox", f.notifier.SendCalls()[0].Ev.ReportPath)
	})

	t.Run("two failed calls store no review", func(t *testing.T) {
		f := newReviewFixture(t)
		f.finds = []string{"prose", "", reviewFound}

		_, err := f.runner.Run(t.Context(), HabitsReview, runs.TriggerManual)

		require.ErrorIs(t, err, domain.ErrUpstream)
		assert.Equal(t, runs.StatusFailed, f.rec.status)
		assert.Empty(t, f.store.AddHabitReviewCalls())
		assert.Len(t, f.requests, 4)
		require.Len(t, f.notifier.SendCalls(), 1)
		assert.Equal(t, "#/activity/run-1", f.notifier.SendCalls()[0].Ev.ReportPath)
	})

	t.Run("no moved correction skips the definitions", func(t *testing.T) {
		f := newReviewFixture(t)
		f.cases[0].DecidedAt = nil

		f.run(t)

		require.Equal(t, runs.StatusSucceeded, f.rec.status, string(f.rec.summary))
		assert.Len(t, f.requests, 3)
		assert.Equal(t, runs.StepSkipped, f.rec.stepNamed(stepDefine).Status)
		assert.Len(t, f.review(t).Suggestions, 1)
	})

	t.Run("only decisions inside the window that changed the answer count as moved", func(t *testing.T) {
		f := newReviewFixture(t)
		habitA := "h-a"
		before := f.state.LastUntil.Add(-time.Hour)
		after := f.state.Now.Add(time.Hour)
		inside := f.state.LastUntil.Add(time.Hour)
		dismissed := reviewCase(10, &inside, &habitA, nil)
		dismissed.Verdict = habits.VerdictNotCorrection
		f.cases = []habits.Case{
			reviewCase(7, &before, nil, &habitA),
			reviewCase(8, &after, nil, &habitA),
			reviewCase(9, &inside, &habitA, &habitA),
			dismissed,
		}

		f.run(t)

		assert.Equal(t, 1, f.counts(t)["cases_moved"])
		assert.Equal(t, 3, f.counts(t)["cases_read"])
	})

	t.Run("a failed definition call stores nothing", func(t *testing.T) {
		f := newReviewFixture(t)
		f.defines = []string{"prose"}

		_, err := f.runner.Run(t.Context(), HabitsReview, runs.TriggerManual)

		require.ErrorIs(t, err, domain.ErrValidation)
		assert.Equal(t, runs.StatusFailed, f.rec.status)
		assert.Equal(t, runs.StepFailed, f.rec.stepNamed(stepDefine).Status)
		assert.Len(t, f.requests, 1)
		assert.Empty(t, f.store.AddHabitReviewCalls())
	})

	t.Run("cases are read page by page", func(t *testing.T) {
		f := newReviewFixture(t)
		first := make([]habits.Case, habitsReviewPageSize)
		for i := range first {
			first[i] = reviewCase(1, nil, nil, nil)
		}
		first[len(first)-1].ID = "cursor"
		f.store.ListCasesFunc = func(_ context.Context, filter habits.CaseFilter) ([]habits.Case, error) {
			if filter.Before == nil {
				return first, nil
			}
			return slices.Clone(f.cases), nil
		}

		f.run(t)

		calls := f.store.ListCasesCalls()
		require.Len(t, calls, 2)
		assert.Equal(t, habitsReviewPageSize, calls[0].Filter.Limit)
		assert.Equal(t, &habits.CaseCursor{At: first[len(first)-1].At, ID: "cursor"}, calls[1].Filter.Before)
		assert.Equal(t, habitsReviewPageSize+len(f.cases), f.counts(t)["cases_read"]+f.counts(t)["cases_left_out"])
	})

	t.Run("the first review reads everything", func(t *testing.T) {
		f := newReviewFixture(t)
		f.state.LastUntil = nil

		f.run(t)

		assert.Nil(t, f.store.ListCasesCalls()[0].Filter.ChangedAfter)
		assert.Equal(t, 1, f.counts(t)["cases_moved"])
	})

	failsCollect := func(t *testing.T, f *reviewFixture) {
		t.Helper()
		_, err := f.runner.Run(t.Context(), HabitsReview, runs.TriggerManual)

		require.ErrorIs(t, err, domain.ErrUpstream)
		assert.Equal(t, runs.StepFailed, f.rec.stepNamed(stepCollect).Status)
		assert.Empty(t, f.requests)
	}

	t.Run("an unreadable state fails the collect step", func(t *testing.T) {
		f := newReviewFixture(t)
		f.store.HabitReviewStateFunc = func(context.Context) (habits.ReviewState, error) { return habits.ReviewState{}, domain.ErrUpstream }

		failsCollect(t, f)
	})

	t.Run("unreadable habits fail the collect step", func(t *testing.T) {
		f := newReviewFixture(t)
		f.store.ListHabitsFunc = func(context.Context) ([]habits.Habit, error) { return nil, domain.ErrUpstream }

		failsCollect(t, f)
	})

	t.Run("unreadable suggestions fail the collect step", func(t *testing.T) {
		f := newReviewFixture(t)
		f.store.ListHabitSuggestionsFunc = func(context.Context, habits.SuggestionStatus) ([]habits.Suggestion, error) {
			return nil, domain.ErrUpstream
		}

		failsCollect(t, f)
	})

	t.Run("unreadable cases fail the collect step", func(t *testing.T) {
		f := newReviewFixture(t)
		f.store.ListCasesFunc = func(context.Context, habits.CaseFilter) ([]habits.Case, error) { return nil, domain.ErrUpstream }

		failsCollect(t, f)
	})

	t.Run("a failed save fails the run and counts no suggestion", func(t *testing.T) {
		f := newReviewFixture(t)
		f.store.AddHabitReviewFunc = func(context.Context, habits.Review) ([]habits.Suggestion, error) { return nil, domain.ErrUpstream }

		_, err := f.runner.Run(t.Context(), HabitsReview, runs.TriggerManual)

		require.ErrorIs(t, err, domain.ErrUpstream)
		assert.Zero(t, f.counts(t)["habits_suggested"])
		assert.Equal(t, "#/activity/run-1", f.notifier.SendCalls()[0].Ev.ReportPath)
	})
}
