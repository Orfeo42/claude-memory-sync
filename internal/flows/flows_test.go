package flows

import (
	"context"
	"encoding/json"
	"maps"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitutil/gittest"
	"claude-memory-sync/internal/machinestore"
	"claude-memory-sync/internal/notify"
	"claude-memory-sync/internal/pipeline"
	"claude-memory-sync/internal/runs"
	"claude-memory-sync/internal/tooladapter/supported"
)

type recorded struct {
	mu       sync.Mutex
	steps    []StepResult
	finished int
	status   runs.Status
	errText  *string
	summary  json.RawMessage
}

func (r *recorded) stepNamed(name string) StepResult {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, s := range r.steps {
		if s.Step == name {
			return s
		}
	}
	return StepResult{}
}

func newRecorder() (*MockRecorder, *recorded) {
	rec := &recorded{}
	mock := &MockRecorder{
		StartFunc: func(context.Context, Name, runs.Trigger) (string, error) { return "run-1", nil },
		StepFunc: func(_ context.Context, _ string, step StepResult) error {
			rec.mu.Lock()
			defer rec.mu.Unlock()
			rec.steps = append(rec.steps, step)
			return nil
		},
		FinishFunc: func(_ context.Context, _ string, status runs.Status, errText *string, summary json.RawMessage) error {
			rec.mu.Lock()
			defer rec.mu.Unlock()
			rec.finished++
			rec.status = status
			rec.errText = errText
			rec.summary = summary
			return nil
		},
	}
	return mock, rec
}

func paramValue(key string) string {
	if key == ParamNotifyURL {
		return ""
	}
	return "sonnet"
}

func newNotifySettings(url string) *MockSettings {
	return &MockSettings{
		ParamFunc: func(_ context.Context, key string) (string, error) {
			if key == ParamNotifyURL {
				return url, nil
			}
			return paramValue(key), nil
		},
	}
}

func newNotifier() *MockNotifier {
	return &MockNotifier{SendFunc: func(context.Context, string, notify.Event) error { return nil }}
}

func newFailingBodyConfig(t *testing.T) Config {
	t.Helper()
	return Config{ReposDir: t.TempDir(), WorkDir: filepath.Join(t.TempDir(), "work"), Lock: filepath.Join(t.TempDir(), "lock")}
}

func newPartialPipeline() *MockPipeline {
	p := newIdlePipeline()
	claims := []pipeline.Proposal{secretRuleProposal("bad")}
	p.ClaimFunc = func(context.Context, string, int) (pipeline.Proposal, error) {
		if len(claims) == 0 {
			return pipeline.Proposal{}, pipeline.ErrNothingToClaim
		}
		next := claims[0]
		claims = claims[1:]
		return next, nil
	}
	p.MarkFailedFunc = func(_ context.Context, id, _, _ string) (pipeline.Proposal, error) {
		return pipeline.Proposal{ID: id}, nil
	}
	return p
}

func newIdlePipeline() *MockPipeline {
	return &MockPipeline{
		ExpireFunc: func(context.Context, string, int) (int, error) { return 0, nil },
		ClaimFunc: func(context.Context, string, int) (pipeline.Proposal, error) {
			return pipeline.Proposal{}, pipeline.ErrNothingToClaim
		},
	}
}

func newTestConfig(t *testing.T, seed map[string]string) Config {
	t.Helper()

	reposDir := filepath.Join(t.TempDir(), "repos")
	bare := filepath.Join(reposDir, "canonical.git")
	gittest.InitBareRepo(t, bare)
	seed["README.md"] = "seed\n"
	gittest.CommitFiles(t, bare, seed, "seed", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))

	return Config{
		ReposDir:  reposDir,
		WorkDir:   filepath.Join(t.TempDir(), "work"),
		Lock:      filepath.Join(t.TempDir(), "lock"),
		Worker:    "w1",
		Converter: machinestore.New(supported.Registry()),
	}
}

func TestNames(t *testing.T) {
	t.Run("lists the six flows in order", func(t *testing.T) {
		assert.Equal(t, []Name{Intake, Lessons, Habits, HabitsReview, Dream, ProposalApply}, Names())
	})
}

func TestParseName(t *testing.T) {
	t.Run("known flow", func(t *testing.T) {
		name, err := ParseName("dream")
		require.NoError(t, err)
		assert.Equal(t, Dream, name)
	})

	t.Run("unknown flow is a validation error", func(t *testing.T) {
		_, err := ParseName("nope")
		require.ErrorIs(t, err, domain.ErrValidation)
	})
}

func TestRunnerRun(t *testing.T) {
	t.Run("unknown flow is a validation error", func(t *testing.T) {
		recorder, _ := newRecorder()
		r := New(Config{}, Deps{Recorder: recorder})

		_, err := r.Run(t.Context(), Name("nope"), runs.TriggerManual)
		require.ErrorIs(t, err, domain.ErrValidation)
		assert.Empty(t, recorder.StartCalls())
	})

	t.Run("second run of the same flow conflicts while the first is blocked", func(t *testing.T) {
		recorder, _ := newRecorder()
		started := make(chan struct{})
		release := make(chan struct{})
		recorder.StartFunc = func(context.Context, Name, runs.Trigger) (string, error) {
			close(started)
			<-release
			return "run-1", nil
		}
		r := New(newTestConfig(t, map[string]string{}), Deps{Recorder: recorder, Pipeline: newIdlePipeline()})

		done := make(chan error, 1)
		go func() {
			_, err := r.Run(t.Context(), ProposalApply, runs.TriggerManual)
			done <- err
		}()
		<-started

		assert.True(t, r.Running(ProposalApply))
		_, err := r.Run(t.Context(), ProposalApply, runs.TriggerManual)
		require.ErrorIs(t, err, domain.ErrConflict)

		close(release)
		require.NoError(t, <-done)
		assert.False(t, r.Running(ProposalApply))
	})

	t.Run("other flows are not blocked by dream", func(t *testing.T) {
		r := New(Config{}, Deps{})
		require.True(t, r.acquire(Dream))
		assert.True(t, r.acquire(Intake))
	})

	t.Run("recorder start error is returned and finish is not called", func(t *testing.T) {
		recorder, rec := newRecorder()
		recorder.StartFunc = func(context.Context, Name, runs.Trigger) (string, error) {
			return "", domain.Error(domain.ErrUpstream, "start failed")
		}
		r := New(Config{}, Deps{Recorder: recorder})

		_, err := r.Run(t.Context(), ProposalApply, runs.TriggerManual)
		require.ErrorIs(t, err, domain.ErrUpstream)
		assert.Zero(t, rec.finished)
		assert.False(t, r.Running(ProposalApply))
	})

	t.Run("body error finishes failed with the error text", func(t *testing.T) {
		recorder, rec := newRecorder()
		r := New(newFailingBodyConfig(t), Deps{Recorder: recorder, Pipeline: newIdlePipeline(), Settings: newNotifySettings("")})

		runID, err := r.Run(t.Context(), ProposalApply, runs.TriggerManual)
		require.Error(t, err)
		assert.Equal(t, "run-1", runID)
		assert.Equal(t, 1, rec.finished)
		assert.Equal(t, runs.StatusFailed, rec.status)
		require.NotNil(t, rec.errText)
		assert.NotEmpty(t, *rec.errText)
		assert.Equal(t, runs.StepFailed, rec.stepNamed("ensure_work").Status)
	})

	t.Run("failed step with nil body error finishes partial", func(t *testing.T) {
		recorder, rec := newRecorder()
		cfg := newTestConfig(t, map[string]string{})
		r := New(cfg, Deps{Recorder: recorder, Pipeline: newPartialPipeline(), Settings: newNotifySettings("")})

		_, err := r.Run(t.Context(), ProposalApply, runs.TriggerManual)
		require.NoError(t, err)
		assert.Equal(t, runs.StatusPartial, rec.status)
		assert.Nil(t, rec.errText)
	})

	t.Run("clean run finishes succeeded with the summary json", func(t *testing.T) {
		recorder, rec := newRecorder()
		r := New(newTestConfig(t, map[string]string{}), Deps{Recorder: recorder, Pipeline: newIdlePipeline()})

		_, err := r.Run(t.Context(), ProposalApply, runs.TriggerManual)
		require.NoError(t, err)
		assert.Equal(t, runs.StatusSucceeded, rec.status)
		assert.Nil(t, rec.errText)
		assert.JSONEq(t, `{"applied":0,"failed":0,"expired":0}`, string(rec.summary))
	})

	t.Run("commits made by others during the body are not counted", func(t *testing.T) {
		recorder, rec := newRecorder()
		cfg := newTestConfig(t, map[string]string{})
		p := newIdlePipeline()
		p.ExpireFunc = func(context.Context, string, int) (int, error) {
			gittest.CommitFiles(t, filepath.Join(cfg.ReposDir, "canonical.git"), map[string]string{"other.md": "other\n"}, "other writer", time.Now())
			return 0, nil
		}
		r := New(cfg, Deps{Recorder: recorder, Pipeline: p})

		_, err := r.Run(t.Context(), ProposalApply, runs.TriggerManual)
		require.NoError(t, err)
		assert.JSONEq(t, `{"applied":0,"failed":0,"expired":0}`, string(rec.summary))
	})

	t.Run("finish error is returned", func(t *testing.T) {
		recorder, _ := newRecorder()
		recorder.FinishFunc = func(context.Context, string, runs.Status, *string, json.RawMessage) error {
			return domain.Error(domain.ErrUpstream, "finish failed")
		}
		r := New(newTestConfig(t, map[string]string{}), Deps{Recorder: recorder, Pipeline: newIdlePipeline()})

		_, err := r.Run(t.Context(), ProposalApply, runs.TriggerManual)
		require.ErrorIs(t, err, domain.ErrUpstream)
	})
}

func TestRunnerRunNotify(t *testing.T) {
	t.Run("failed run sends the event and records a succeeded notify step", func(t *testing.T) {
		recorder, rec := newRecorder()
		notifier := newNotifier()
		r := New(newFailingBodyConfig(t), Deps{Recorder: recorder, Pipeline: newIdlePipeline(), Settings: newNotifySettings("https://hook.example/x"), Notifier: notifier})

		_, err := r.Run(t.Context(), ProposalApply, runs.TriggerManual)
		require.Error(t, err)
		calls := notifier.SendCalls()
		require.Len(t, calls, 1)
		assert.Equal(t, "https://hook.example/x", calls[0].URL)
		assert.Equal(t, "run_finished", calls[0].Ev.Event)
		assert.Equal(t, "proposal-apply", calls[0].Ev.Flow)
		assert.Equal(t, "run-1", calls[0].Ev.RunID)
		assert.Equal(t, "failed", calls[0].Ev.Status)
		require.NotNil(t, calls[0].Ev.Error)
		assert.Equal(t, *rec.errText, *calls[0].Ev.Error)
		assert.NotNil(t, calls[0].Ev.Summary)
		assert.Equal(t, "#/activity/run-1", calls[0].Ev.ReportPath)
		assert.Equal(t, runs.StepSucceeded, rec.stepNamed("notify").Status)
		assert.Equal(t, runs.StatusFailed, rec.status)
	})

	t.Run("partial run sends the event without an error text", func(t *testing.T) {
		recorder, rec := newRecorder()
		notifier := newNotifier()
		r := New(newTestConfig(t, map[string]string{}), Deps{Recorder: recorder, Pipeline: newPartialPipeline(), Settings: newNotifySettings("https://hook.example/x"), Notifier: notifier})

		_, err := r.Run(t.Context(), ProposalApply, runs.TriggerManual)
		require.NoError(t, err)
		calls := notifier.SendCalls()
		require.Len(t, calls, 1)
		assert.Equal(t, "partial", calls[0].Ev.Status)
		assert.Nil(t, calls[0].Ev.Error)
		assert.Equal(t, runs.StepSucceeded, rec.stepNamed("notify").Status)
		assert.Equal(t, runs.StatusPartial, rec.status)
	})

	t.Run("succeeded run sends nothing", func(t *testing.T) {
		recorder, rec := newRecorder()
		notifier := newNotifier()
		settings := newNotifySettings("https://hook.example/x")
		r := New(newTestConfig(t, map[string]string{}), Deps{Recorder: recorder, Pipeline: newIdlePipeline(), Settings: settings, Notifier: notifier})

		_, err := r.Run(t.Context(), ProposalApply, runs.TriggerManual)
		require.NoError(t, err)
		assert.Empty(t, notifier.SendCalls())
		assert.Empty(t, rec.stepNamed("notify").Step)
	})

	t.Run("empty url sends nothing and records no step", func(t *testing.T) {
		recorder, rec := newRecorder()
		notifier := newNotifier()
		r := New(newFailingBodyConfig(t), Deps{Recorder: recorder, Pipeline: newIdlePipeline(), Settings: newNotifySettings(""), Notifier: notifier})

		_, err := r.Run(t.Context(), ProposalApply, runs.TriggerManual)
		require.Error(t, err)
		assert.Empty(t, notifier.SendCalls())
		assert.Empty(t, rec.stepNamed("notify").Step)
	})

	t.Run("send error fails the notify step and leaves the run untouched", func(t *testing.T) {
		recorder, rec := newRecorder()
		notifier := &MockNotifier{SendFunc: func(context.Context, string, notify.Event) error {
			return domain.Error(domain.ErrUpstream, "endpoint down")
		}}
		r := New(newTestConfig(t, map[string]string{}), Deps{Recorder: recorder, Pipeline: newPartialPipeline(), Settings: newNotifySettings("https://hook.example/x"), Notifier: notifier})

		_, err := r.Run(t.Context(), ProposalApply, runs.TriggerManual)
		require.NoError(t, err)
		assert.Equal(t, runs.StatusPartial, rec.status)
		assert.Equal(t, 1, rec.finished)
		step := rec.stepNamed("notify")
		assert.Equal(t, runs.StepFailed, step.Status)
		require.NotNil(t, step.Error)
		assert.Equal(t, "endpoint down", *step.Error)
		assert.JSONEq(t, `{"applied":0,"failed":1,"expired":0,"notify_failed":1}`, string(rec.summary))
	})

	t.Run("failed notify is counted in the recorded summary and not in the sent event", func(t *testing.T) {
		recorder, rec := newRecorder()
		var sent map[string]int
		notifier := &MockNotifier{SendFunc: func(_ context.Context, _ string, ev notify.Event) error {
			sent = maps.Clone(ev.Summary)
			return domain.Error(domain.ErrUpstream, "endpoint down")
		}}
		r := New(newTestConfig(t, map[string]string{}), Deps{Recorder: recorder, Pipeline: newPartialPipeline(), Settings: newNotifySettings("https://hook.example/x"), Notifier: notifier})

		_, err := r.Run(t.Context(), ProposalApply, runs.TriggerManual)
		require.NoError(t, err)
		assert.NotContains(t, sent, "notify_failed")
		assert.Contains(t, string(rec.summary), `"notify_failed":1`)
		assert.Equal(t, runs.StatusPartial, rec.status)
	})

	t.Run("send error on a failed run returns only the flow error", func(t *testing.T) {
		recorder, rec := newRecorder()
		notifier := &MockNotifier{SendFunc: func(context.Context, string, notify.Event) error {
			return domain.Error(domain.ErrUpstream, "endpoint down")
		}}
		r := New(newFailingBodyConfig(t), Deps{Recorder: recorder, Pipeline: newIdlePipeline(), Settings: newNotifySettings("https://hook.example/x"), Notifier: notifier})

		_, err := r.Run(t.Context(), ProposalApply, runs.TriggerManual)
		require.Error(t, err)
		assert.NotContains(t, err.Error(), "endpoint down")
		assert.Equal(t, runs.StatusFailed, rec.status)
	})

	t.Run("param read error fails the notify step", func(t *testing.T) {
		recorder, rec := newRecorder()
		notifier := newNotifier()
		settings := &MockSettings{ParamFunc: func(context.Context, string) (string, error) {
			return "", domain.Error(domain.ErrUpstream, "settings down")
		}}
		r := New(newFailingBodyConfig(t), Deps{Recorder: recorder, Pipeline: newIdlePipeline(), Settings: settings, Notifier: notifier})

		_, err := r.Run(t.Context(), ProposalApply, runs.TriggerManual)
		require.Error(t, err)
		assert.Empty(t, notifier.SendCalls())
		assert.Equal(t, runs.StepFailed, rec.stepNamed("notify").Status)
		assert.Equal(t, runs.StatusFailed, rec.status)
	})

	t.Run("step record error does not change the run", func(t *testing.T) {
		recorder, rec := newRecorder()
		base := recorder.StepFunc
		recorder.StepFunc = func(ctx context.Context, id string, step StepResult) error {
			if step.Step == "notify" {
				return domain.Error(domain.ErrUpstream, "record failed")
			}
			return base(ctx, id, step)
		}
		r := New(newTestConfig(t, map[string]string{}), Deps{Recorder: recorder, Pipeline: newPartialPipeline(), Settings: newNotifySettings("https://hook.example/x"), Notifier: newNotifier()})

		_, err := r.Run(t.Context(), ProposalApply, runs.TriggerManual)
		require.NoError(t, err)
		assert.Equal(t, runs.StatusPartial, rec.status)
		assert.Equal(t, 1, rec.finished)
	})

	t.Run("cancelled run context still delivers", func(t *testing.T) {
		recorder, _ := newRecorder()
		notifier := &MockNotifier{SendFunc: func(ctx context.Context, _ string, _ notify.Event) error { return ctx.Err() }}
		r := New(newFailingBodyConfig(t), Deps{Recorder: recorder, Pipeline: newIdlePipeline(), Settings: newNotifySettings("https://hook.example/x"), Notifier: notifier})
		ctx, cancel := context.WithCancel(t.Context())
		recorder.StartFunc = func(context.Context, Name, runs.Trigger) (string, error) {
			cancel()
			return "run-1", nil
		}

		_, err := r.Run(ctx, ProposalApply, runs.TriggerManual)
		require.Error(t, err)
		require.Len(t, notifier.SendCalls(), 1)
	})
}

func TestRunnerRunning(t *testing.T) {
	t.Run("false when idle", func(t *testing.T) {
		r := New(Config{}, Deps{})
		assert.False(t, r.Running(Intake))
	})

	t.Run("true after acquire and false after release", func(t *testing.T) {
		r := New(Config{}, Deps{})
		require.True(t, r.acquire(Intake))
		assert.True(t, r.Running(Intake))
		assert.False(t, r.Running(Dream))
		r.release(Intake)
		assert.False(t, r.Running(Intake))
	})
}

func TestTail(t *testing.T) {
	t.Run("empty output is nil", func(t *testing.T) {
		assert.Nil(t, tail("  \n"))
	})

	t.Run("short output is kept trimmed", func(t *testing.T) {
		got := tail(" hello \n")
		require.NotNil(t, got)
		assert.Equal(t, "hello", *got)
	})

	t.Run("long output keeps the last 8000 bytes", func(t *testing.T) {
		got := tail(strings.Repeat("a", 5000) + strings.Repeat("b", 8000))
		require.NotNil(t, got)
		assert.Equal(t, strings.Repeat("b", 8000), *got)
	})

	t.Run("cut inside a multibyte rune stays valid utf8", func(t *testing.T) {
		got := tail(strings.Repeat("€", 4000))
		require.NotNil(t, got)
		assert.True(t, utf8.ValidString(*got))
		assert.LessOrEqual(t, len(*got), maxOutputTail)
		assert.True(t, strings.HasPrefix(*got, "€"))
	})
}
