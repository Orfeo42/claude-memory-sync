package flows

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/changes"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/extractstore"
	"claude-memory-sync/internal/frontmatter"
	"claude-memory-sync/internal/gitutil/gittest"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/lessons"
	"claude-memory-sync/internal/llm"
	"claude-memory-sync/internal/pipeline/client"
	"claude-memory-sync/internal/runs"
	"claude-memory-sync/internal/sessionextract"
)

const (
	lessonsAlpha        = "HOME-alpha-project"
	lessonsBeta         = "HOME-beta-project"
	lessonsQuote        = "never retry a payment more than twice"
	lessonsLongText     = 4000
	lessonsLongMessages = 36
	lessonsStep         = stepLessonsPrefix + lessonsAlpha
)

const (
	lessonsNothing = `{"lessons":[]}`
	lessonsUnknown = `{"known":[]}`
)

func lessonsAnswer(quote string) string {
	return `{"lessons":[{"name":"retry-limit","description":"Payments are retried twice at most","type":"project",` +
		`"text":"Retry a payment at most twice because the provider blocks the card.","evidence":"` + quote + `"}]}`
}

type lessonsFixture struct {
	runner        *Runner
	cfg           Config
	bare          string
	seedHead      string
	rec           *recorded
	refs          []extractstore.LogRef
	entries       map[string][]sessionextract.Entry
	unreadable    string
	params        map[string]string
	progress      *MockLessonsProgress
	extract       string
	extractErrFor string
	check         string
	requests      []llm.Request
	created       []client.CreateChangeRequest
	createErr     error
	onExtract     func()
	onCreate      func()
}

func newLessonsFixture(t *testing.T, seed map[string]string) *lessonsFixture {
	t.Helper()

	f := &lessonsFixture{
		entries: map[string][]sessionextract.Entry{},
		params:  map[string]string{ParamLessonsMaxCalls: "5", ParamLessonsModel: "opus", ParamSynthModel: "sonnet"},
		extract: lessonsNothing,
		check:   lessonsUnknown,
		progress: &MockLessonsProgress{
			LoadFunc:    func() (map[string]time.Time, error) { return map[string]time.Time{}, nil },
			AdvanceFunc: func(map[string]time.Time) error { return nil },
		},
		onExtract: func() {},
	}
	f.cfg = newTestConfig(t, seed)
	f.bare = filepath.Join(f.cfg.ReposDir, "canonical.git")
	f.seedHead = strings.TrimSpace(gittest.RunGit(t, f.bare, nil, "rev-parse", "main"))

	recorder, rec := newRecorder()
	f.rec = rec
	f.runner = New(f.cfg, Deps{
		LLM:      &MockLLM{RunFunc: f.llmRun},
		Recorder: recorder,
		Settings: &MockSettings{
			PromptFunc: func(_ context.Context, name string) (string, error) { return "PROMPT:" + name, nil },
			ParamFunc:  func(_ context.Context, key string) (string, error) { return f.params[key], nil },
		},
		Pipeline: &MockPipeline{CreateChangeFunc: func(_ context.Context, req client.CreateChangeRequest) (changes.Change, error) {
			if f.onCreate != nil {
				f.onCreate()
			}
			if f.createErr != nil {
				return changes.Change{}, f.createErr
			}
			f.created = append(f.created, req)
			return changes.Change{ID: "c-1"}, nil
		}},
		Sessions: &MockSessions{
			LogsFunc: func(context.Context) ([]extractstore.LogRef, error) { return f.refs, nil },
			ReadLogFunc: func(_ context.Context, ref extractstore.LogRef) ([]sessionextract.Entry, error) {
				if ref.Key.Session == f.unreadable {
					return nil, domain.Error(domain.ErrInternal, "broken log")
				}
				return f.entries[ref.Key.Session], nil
			},
		},
		Progress: f.progress,
	})
	return f
}

func (f *lessonsFixture) addSession(project, session, text string) {
	at := time.Date(2026, 3, 1, len(f.refs), 0, 0, 0, time.UTC)
	f.refs = append(f.refs, extractstore.LogRef{Key: extractstore.Key{Machine: "alpha-pc", Project: project, Session: session}, Log: extractstore.MainLog})
	f.entries[session] = []sessionextract.Entry{{Time: at, Kind: sessionextract.KindUser, Text: text}}
}

func (f *lessonsFixture) addLongSession(session, text string) {
	f.addSession(lessonsAlpha, session, text)
	first := f.entries[session][0]
	for i := range lessonsLongMessages {
		f.entries[session] = append(f.entries[session], sessionextract.Entry{
			Time: first.Time.Add(time.Duration(i+1) * time.Second),
			Kind: sessionextract.KindUser,
			Text: strings.Repeat("a", lessonsLongText),
		})
	}
}

func (f *lessonsFixture) llmRun(_ context.Context, req llm.Request) (string, error) {
	f.requests = append(f.requests, req)
	if strings.HasPrefix(req.Prompt, "PROMPT:lessons-check") {
		return f.check, nil
	}
	f.onExtract()
	if f.extractErrFor != "" && strings.Contains(req.Prompt, f.extractErrFor) {
		return "", domain.Error(domain.ErrUpstream, "model down")
	}
	return f.extract, nil
}

func (f *lessonsFixture) run(t *testing.T) {
	t.Helper()
	_, err := f.runner.Run(t.Context(), Lessons, runs.TriggerManual)
	require.NoError(t, err)
}

func (f *lessonsFixture) counts(t *testing.T) map[string]int {
	t.Helper()
	out := map[string]int{}
	require.NoError(t, json.Unmarshal(f.rec.summary, &out))
	return out
}

func (f *lessonsFixture) advancedIDs() []string {
	ids := []string{}
	for _, call := range f.progress.AdvanceCalls() {
		for id := range call.Read {
			ids = append(ids, id)
		}
	}
	return ids
}

func (f *lessonsFixture) notes(t *testing.T) string {
	t.Helper()
	return gittest.RunGit(t, f.bare, nil, "ls-tree", "-r", "--name-only", "main")
}

func (f *lessonsFixture) output(t *testing.T, step string) string {
	t.Helper()
	recorded := f.rec.stepNamed(step)
	require.NotNil(t, recorded.OutputTail, step)
	return *recorded.OutputTail
}

func TestRunnerLessons(t *testing.T) {
	note := layout.Note(lessonsAlpha, "retry-limit.md")

	t.Run("saves one new note with a change and moves the progress", func(t *testing.T) {
		f := newLessonsFixture(t, map[string]string{})
		f.addSession(lessonsAlpha, "s1", lessonsQuote)
		f.extract = lessonsAnswer(lessonsQuote)

		f.run(t)

		require.Equal(t, runs.StatusSucceeded, f.rec.status, string(f.rec.summary))
		saved := gittest.RunGit(t, f.bare, nil, "show", "main:"+note)
		assert.Contains(t, saved, "type: project")
		assert.Contains(t, saved, "provider blocks the card")
		assert.Equal(t, "lesson: Payments are retried twice at most", strings.TrimSpace(gittest.RunGit(t, f.bare, nil, "log", "-1", "--format=%s", "main")))

		require.Len(t, f.created, 1)
		assert.Equal(t, client.CreateChangeRequest{
			RunID:     "run-1",
			Flow:      "lessons",
			Kind:      changes.KindLearned,
			Reason:    "Said in a session: " + lessonsQuote,
			Summary:   "Payments are retried twice at most",
			Paths:     []string{note},
			CommitSHA: strings.TrimSpace(gittest.RunGit(t, f.bare, nil, "rev-parse", "main")),
		}, f.created[0])

		assert.Equal(t, map[string]int{"commits": 1, "batches_waiting": 0, "lessons_found": 1, "lessons_dropped": 0, "learned": 1, "sessions": 1, "sessions_unreadable": 0}, f.counts(t))
		assert.Equal(t, []string{"alpha-pc/" + lessonsAlpha + "/s1"}, f.advancedIDs())
		assert.JSONEq(t, `{"batches":1,"limit":5,"unreadable":0,"planned":[{"project":"HOME-alpha-project","batches":1,"sessions":1}]}`, f.output(t, stepPickSessions))
		assert.JSONEq(t, `{"saved":["retry-limit"],"known":[],"dropped":[]}`, f.output(t, lessonsStep))

		require.Len(t, f.requests, 2)
		assert.Equal(t, "opus", f.requests[0].Model)
		assert.Contains(t, f.requests[0].Prompt, "KNOWN:\n")
		assert.Contains(t, f.requests[0].Prompt, "\n\nSESSIONS:\n")
		assert.Contains(t, f.requests[0].Prompt, lessonsQuote)
		assert.Equal(t, "sonnet", f.requests[1].Model)
		assert.Contains(t, f.requests[1].Prompt, "--- L1 ---")
		assert.JSONEq(t, lessons.ExtractSchema, f.requests[0].Schema)
		assert.Contains(t, f.requests[1].Schema, `"enum":["L1"]`)
	})

	t.Run("a saved lesson carries the time of its message and not of the run", func(t *testing.T) {
		f := newLessonsFixture(t, map[string]string{})
		f.addSession(lessonsAlpha, "s1", lessonsQuote)
		f.extract = lessonsAnswer(lessonsQuote)

		f.run(t)

		require.Equal(t, runs.StatusSucceeded, f.rec.status, string(f.rec.summary))
		doc, err := frontmatter.Parse([]byte(gittest.RunGit(t, f.bare, nil, "show", "main:"+note)))
		require.NoError(t, err)
		assert.Equal(t, f.entries["s1"][0].Time, doc.Updated)
	})

	t.Run("a known lesson is not saved", func(t *testing.T) {
		f := newLessonsFixture(t, map[string]string{layout.Rule("payments.md"): "Payments are retried twice at most by the provider client.\n"})
		f.addSession(lessonsAlpha, "s1", lessonsQuote)
		f.extract = lessonsAnswer(lessonsQuote)
		f.check = `{"known":[{"lesson":"L1","by":"P1"}]}`

		f.run(t)

		require.Equal(t, runs.StatusSucceeded, f.rec.status, string(f.rec.summary))
		assert.NotContains(t, f.notes(t), note)
		assert.Empty(t, f.created)
		assert.Equal(t, 1, f.counts(t)["lessons_known"])
		assert.Zero(t, f.counts(t)["learned"])
		assert.JSONEq(t, `{"saved":[],"known":[{"name":"retry-limit","by":"`+layout.Rule("payments.md")+`"}],"dropped":[]}`, f.output(t, lessonsStep))
		assert.Len(t, f.advancedIDs(), 1)
	})

	t.Run("a made-up quote is dropped", func(t *testing.T) {
		f := newLessonsFixture(t, map[string]string{})
		f.addSession(lessonsAlpha, "s1", lessonsQuote)
		f.extract = lessonsAnswer("the database must be restarted every night")

		f.run(t)

		require.Equal(t, runs.StatusSucceeded, f.rec.status, string(f.rec.summary))
		assert.NotContains(t, f.notes(t), note)
		assert.Len(t, f.requests, 1)
		assert.Equal(t, 1, f.counts(t)["lessons_found"])
		assert.Equal(t, 1, f.counts(t)["lessons_dropped"])
		assert.Contains(t, f.output(t, lessonsStep), `"name":"retry-limit"`)
		assert.NotContains(t, f.output(t, lessonsStep), "restarted every night")
		assert.Len(t, f.advancedIDs(), 1)
	})

	t.Run("nothing found moves the progress and saves nothing", func(t *testing.T) {
		f := newLessonsFixture(t, map[string]string{})
		f.addSession(lessonsAlpha, "s1", lessonsQuote)

		f.run(t)

		require.Equal(t, runs.StatusSucceeded, f.rec.status, string(f.rec.summary))
		assert.Equal(t, f.seedHead, strings.TrimSpace(gittest.RunGit(t, f.bare, nil, "rev-parse", "main")))
		assert.Len(t, f.requests, 1)
		assert.Empty(t, f.created)
		assert.Equal(t, []string{"alpha-pc/" + lessonsAlpha + "/s1"}, f.advancedIDs())
		assert.Equal(t, 1, f.counts(t)["sessions"])
	})

	t.Run("a model error skips the rest of that project and still handles another", func(t *testing.T) {
		f := newLessonsFixture(t, map[string]string{})
		f.addLongSession("s1", "first session")
		f.addLongSession("s2", "second session")
		f.addSession(lessonsBeta, "s3", lessonsQuote)
		f.extractErrFor = "first "

		f.run(t)

		assert.Equal(t, runs.StatusPartial, f.rec.status)
		var statuses []runs.StepStatus
		for _, step := range f.rec.steps {
			if step.Step == lessonsStep {
				statuses = append(statuses, step.Status)
			}
		}
		assert.Equal(t, []runs.StepStatus{runs.StepFailed, runs.StepSkipped}, statuses)
		assert.Equal(t, runs.StepSucceeded, f.rec.stepNamed(stepLessonsPrefix+lessonsBeta).Status)
		assert.Len(t, f.requests, 2)
		assert.Equal(t, []string{"alpha-pc/" + lessonsBeta + "/s3"}, f.advancedIDs())
		assert.Equal(t, 1, f.counts(t)["sessions"])
		assert.Equal(t, 1, f.counts(t)["batches_waiting"])
	})

	t.Run("skipped batches of a failed project do not use up the limit", func(t *testing.T) {
		f := newLessonsFixture(t, map[string]string{})
		f.addLongSession("s1", "first session")
		for _, session := range []string{"s2", "s3", "s4", "s5", "s6"} {
			f.addLongSession(session, "more sessions")
		}
		f.addSession(lessonsBeta, "s7", lessonsQuote)
		f.extractErrFor = "first "

		f.run(t)

		assert.Len(t, f.requests, 2)
		assert.Equal(t, []string{"alpha-pc/" + lessonsBeta + "/s7"}, f.advancedIDs())
		assert.Equal(t, 5, f.counts(t)["batches_waiting"])
		var skipped int
		for _, step := range f.rec.steps {
			if step.Status == runs.StepSkipped {
				skipped++
			}
		}
		assert.Equal(t, 1, skipped)
	})

	t.Run("the limit stops the walk", func(t *testing.T) {
		f := newLessonsFixture(t, map[string]string{})
		f.addSession(lessonsAlpha, "s1", lessonsQuote)
		f.addSession(lessonsBeta, "s2", lessonsQuote)
		f.params[ParamLessonsMaxCalls] = "1"

		f.run(t)

		require.Equal(t, runs.StatusSucceeded, f.rec.status, string(f.rec.summary))
		assert.Len(t, f.requests, 1)
		assert.Equal(t, []string{"alpha-pc/" + lessonsAlpha + "/s1"}, f.advancedIDs())
		assert.Equal(t, 1, f.counts(t)["batches_waiting"])
	})

	t.Run("an unreadable session does not stop another project", func(t *testing.T) {
		f := newLessonsFixture(t, map[string]string{})
		f.addSession(lessonsAlpha, "s1", lessonsQuote)
		f.addSession(lessonsBeta, "s2", lessonsQuote)
		f.unreadable = "s1"

		f.run(t)

		require.Equal(t, runs.StatusSucceeded, f.rec.status, string(f.rec.summary))
		assert.Equal(t, []string{"alpha-pc/" + lessonsBeta + "/s2"}, f.advancedIDs())
		assert.Equal(t, 1, f.counts(t)["sessions_unreadable"])
		assert.Contains(t, f.output(t, stepPickSessions), `"unreadable":1`)
		assert.NotContains(t, f.output(t, stepPickSessions), lessonsQuote)
	})

	t.Run("a prose answer fails the step and leaves the progress", func(t *testing.T) {
		f := newLessonsFixture(t, map[string]string{})
		f.addSession(lessonsAlpha, "s1", lessonsQuote)
		f.extract = "I found no lasting lesson."

		f.run(t)

		assert.Equal(t, runs.StatusPartial, f.rec.status)
		assert.Equal(t, runs.StepFailed, f.rec.stepNamed(lessonsStep).Status)
		assert.Empty(t, f.advancedIDs())
	})

	t.Run("a cover outside the schema fails the step", func(t *testing.T) {
		f := newLessonsFixture(t, map[string]string{})
		f.addSession(lessonsAlpha, "s1", lessonsQuote)
		f.extract = lessonsAnswer(lessonsQuote)
		f.check = `{"known":[{"lesson":"L1","by":"P9"}]}`

		f.run(t)

		assert.Equal(t, runs.StatusPartial, f.rec.status)
		assert.Equal(t, runs.StepFailed, f.rec.stepNamed(lessonsStep).Status)
		assert.NotContains(t, f.notes(t), note)
		assert.Empty(t, f.advancedIDs())
	})

	t.Run("a lesson named as its own cover is saved", func(t *testing.T) {
		f := newLessonsFixture(t, map[string]string{})
		f.addSession(lessonsAlpha, "s1", lessonsQuote)
		f.extract = lessonsAnswer(lessonsQuote)
		f.check = `{"known":[{"lesson":"L1","by":"L1"}]}`

		f.run(t)

		require.Equal(t, runs.StatusSucceeded, f.rec.status, string(f.rec.summary))
		assert.Contains(t, f.notes(t), note)
		assert.Len(t, f.advancedIDs(), 1)
	})

	t.Run("a lesson told by an existing note of the same name is known", func(t *testing.T) {
		f := newLessonsFixture(t, map[string]string{note: "---\nname: retry-limit\ndescription: old\ntype: project\n---\nPayments are retried twice at most by the provider client.\n"})
		f.addSession(lessonsAlpha, "s1", lessonsQuote)
		f.extract = lessonsAnswer(lessonsQuote)
		f.check = `{"known":[{"lesson":"L1","by":"P1"}]}`

		f.run(t)

		require.Equal(t, runs.StatusSucceeded, f.rec.status, string(f.rec.summary))
		assert.Empty(t, f.created)
		assert.Equal(t, 1, f.counts(t)["lessons_known"])
		assert.NotContains(t, f.notes(t), "retry-limit-2.md")
	})

	t.Run("a failed push fails the step after the progress moved", func(t *testing.T) {
		f := newLessonsFixture(t, map[string]string{})
		f.addSession(lessonsAlpha, "s1", lessonsQuote)
		f.extract = lessonsAnswer(lessonsQuote)
		require.NoError(t, os.WriteFile(filepath.Join(f.bare, "hooks", "pre-receive"), []byte("#!/bin/sh\nexit 1\n"), 0o700))

		f.run(t)

		assert.Equal(t, runs.StatusPartial, f.rec.status)
		assert.Equal(t, runs.StepFailed, f.rec.stepNamed(lessonsStep).Status)
		assert.Equal(t, []string{"alpha-pc/" + lessonsAlpha + "/s1"}, f.advancedIDs())
		assert.NotContains(t, f.notes(t), note)
	})

	t.Run("after a failed push the sessions are not asked again and the note is stored once", func(t *testing.T) {
		f := newLessonsFixture(t, map[string]string{})
		f.runner.deps.Progress = lessons.Progress{File: filepath.Join(t.TempDir(), "lessons.json")}
		f.addSession(lessonsAlpha, "s1", lessonsQuote)
		f.extract = lessonsAnswer(lessonsQuote)
		hook := filepath.Join(f.bare, "hooks", "pre-receive")
		require.NoError(t, os.WriteFile(hook, []byte("#!/bin/sh\nexit 1\n"), 0o700))
		f.run(t)
		require.NoError(t, os.Remove(hook))
		asked := len(f.requests)

		f.run(t)

		require.Equal(t, runs.StatusSucceeded, f.rec.status, string(f.rec.summary))
		assert.Len(t, f.requests, asked)

		f.addSession(lessonsBeta, "s2", "use the other port")
		f.extract = lessonsNothing

		f.run(t)

		require.Equal(t, runs.StatusSucceeded, f.rec.status, string(f.rec.summary))
		require.Len(t, f.requests, asked+1)
		assert.NotContains(t, f.requests[asked].Prompt, lessonsQuote)
		assert.Equal(t, 1, strings.Count(f.notes(t), "retry-limit"))
		assert.Equal(t, 1, strings.Count(gittest.RunGit(t, f.bare, nil, "log", "--format=%s", "main"), "lesson: "))
	})

	t.Run("an existing note is not overwritten", func(t *testing.T) {
		existing := "---\nname: retry-limit\ndescription: old\ntype: project\n---\nold body\n"
		f := newLessonsFixture(t, map[string]string{
			note: existing,
			layout.Note(lessonsAlpha, "retry-limit-2.md"): existing,
		})
		f.addSession(lessonsAlpha, "s1", lessonsQuote)
		f.extract = lessonsAnswer(lessonsQuote)

		f.run(t)

		require.Equal(t, runs.StatusSucceeded, f.rec.status, string(f.rec.summary))
		assert.Equal(t, existing, gittest.RunGit(t, f.bare, nil, "show", "main:"+note))
		third := layout.Note(lessonsAlpha, "retry-limit-3.md")
		assert.Contains(t, gittest.RunGit(t, f.bare, nil, "show", "main:"+third), "name: retry-limit-3\n")
		require.Len(t, f.created, 1)
		assert.Equal(t, []string{third}, f.created[0].Paths)
		assert.Contains(t, f.output(t, lessonsStep), `"saved":["retry-limit-3"]`)
	})

	t.Run("a change that cannot be recorded is reverted", func(t *testing.T) {
		f := newLessonsFixture(t, map[string]string{})
		f.addSession(lessonsAlpha, "s1", lessonsQuote)
		f.extract = lessonsAnswer(lessonsQuote)
		f.createErr = domain.Error(domain.ErrUpstream, "pipeline down")

		f.run(t)

		assert.Equal(t, runs.StatusPartial, f.rec.status)
		_, err := os.Stat(filepath.Join(f.cfg.WorkDir, note))
		require.ErrorIs(t, err, os.ErrNotExist)
		assert.Empty(t, f.advancedIDs())
	})

	t.Run("a change is reverted when the run is stopped while recording it", func(t *testing.T) {
		f := newLessonsFixture(t, map[string]string{})
		f.addSession(lessonsAlpha, "s1", lessonsQuote)
		f.extract = lessonsAnswer(lessonsQuote)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		f.onCreate = cancel
		f.createErr = context.Canceled

		_, err := f.runner.Run(ctx, Lessons, runs.TriggerManual)
		require.ErrorIs(t, err, context.Canceled)

		_, err = os.Stat(filepath.Join(f.cfg.WorkDir, note))
		require.ErrorIs(t, err, os.ErrNotExist)
		assert.Empty(t, f.advancedIDs())
	})

	t.Run("a limit of zero asks no model", func(t *testing.T) {
		f := newLessonsFixture(t, map[string]string{})
		f.addSession(lessonsAlpha, "s1", lessonsQuote)
		f.params[ParamLessonsMaxCalls] = "0"

		f.run(t)

		require.Equal(t, runs.StatusSucceeded, f.rec.status, string(f.rec.summary))
		assert.Empty(t, f.requests)
		assert.Empty(t, f.advancedIDs())
		assert.Equal(t, 1, f.counts(t)["batches_waiting"])
	})

	t.Run("a limit that is not a number fails the run", func(t *testing.T) {
		f := newLessonsFixture(t, map[string]string{})
		f.params[ParamLessonsMaxCalls] = "many"

		_, err := f.runner.Run(t.Context(), Lessons, runs.TriggerManual)

		require.ErrorIs(t, err, domain.ErrValidation)
		assert.Equal(t, runs.StatusFailed, f.rec.status)
		assert.Equal(t, runs.StepFailed, f.rec.stepNamed(stepPickSessions).Status)
	})

	t.Run("a cancelled run stops at the current project", func(t *testing.T) {
		f := newLessonsFixture(t, map[string]string{})
		f.addSession(lessonsAlpha, "s1", lessonsQuote)
		f.addSession(lessonsBeta, "s2", lessonsQuote)
		f.extractErrFor = lessonsQuote
		ctx, cancel := context.WithCancel(t.Context())
		f.onExtract = cancel

		_, err := f.runner.Run(ctx, Lessons, runs.TriggerManual)

		require.ErrorIs(t, err, context.Canceled)
		assert.Len(t, f.requests, 1)
		assert.Empty(t, f.advancedIDs())
	})
}
