package flows

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"claude-memory-sync/internal/workrepo"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/archive"
	"claude-memory-sync/internal/frontmatter"
	"claude-memory-sync/internal/gitutil"
	"claude-memory-sync/internal/gitutil/gittest"
	"claude-memory-sync/internal/intake"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/llm"
	"claude-memory-sync/internal/machinestore"
	"claude-memory-sync/internal/ops"
	"claude-memory-sync/internal/runs"
	"claude-memory-sync/internal/synclist"
	"claude-memory-sync/internal/tooladapter/supported"
)

const intakeEntry = "---\n" +
	"name: foo\n" +
	"description: a test entry\n" +
	"type: fact\n" +
	"---\n" +
	"body\n"

type intakeFixture struct {
	runner   *Runner
	llm      *MockLLM
	recorder *MockRecorder
	reposDir string
	workDir  string
	canon    string
	client   string
	params   map[string]string
}

func newIntakeFixture(t *testing.T, llmOutput string, llmErr error) *intakeFixture {
	t.Helper()

	base := t.TempDir()
	f := &intakeFixture{
		reposDir: filepath.Join(base, "repos"),
		workDir:  filepath.Join(base, "work"),
		params: map[string]string{
			ParamSyncInclude: synclist.JoinLines(synclist.DefaultServer().Include),
			ParamSyncExclude: synclist.JoinLines(synclist.DefaultServer().Exclude),
		},
	}
	f.canon = filepath.Join(f.reposDir, "canonical.git")
	f.client = filepath.Join(f.reposDir, "clients", "c1.git")
	gittest.InitBareRepo(t, f.canon)
	gittest.CommitFiles(t, f.canon, map[string]string{"README.md": "seed"}, "seed", time.Now())
	gittest.InitBareRepo(t, f.client)

	f.llm = &MockLLM{RunFunc: func(_ context.Context, _ llm.Request) (string, error) {
		return llmOutput, llmErr
	}}
	f.recorder = &MockRecorder{
		StartFunc:  func(_ context.Context, _ Name, _ runs.Trigger) (string, error) { return "run-1", nil },
		StepFunc:   func(_ context.Context, _ string, _ StepResult) error { return nil },
		FinishFunc: func(_ context.Context, _ string, _ runs.Status, _ *string, _ json.RawMessage) error { return nil },
	}
	settings := &MockSettings{
		PromptFunc: func(_ context.Context, _ string) (string, error) { return "judge prompt", nil },
		ParamFunc: func(_ context.Context, key string) (string, error) {
			if value, ok := f.params[key]; ok {
				return value, nil
			}
			return paramValue(key), nil
		},
	}
	f.runner = New(
		Config{ReposDir: f.reposDir, WorkDir: f.workDir, Lock: filepath.Join(base, "state", "canonical.lock"), Converter: machinestore.New(supported.Registry())},
		Deps{LLM: f.llm, Recorder: f.recorder, Settings: settings},
	)
	return f
}

func (f *intakeFixture) stepNames() []string {
	names := make([]string, 0, len(f.recorder.StepCalls()))
	for _, call := range f.recorder.StepCalls() {
		names = append(names, call.Step.Step+":"+string(call.Step.Status))
	}
	return names
}

func (f *intakeFixture) finishStatus() runs.Status {
	calls := f.recorder.FinishCalls()
	return calls[len(calls)-1].Status
}

func TestRunnerIntake(t *testing.T) {
	ctx := context.Background()

	t.Run("no client changes makes no llm call and succeeds", func(t *testing.T) {
		f := newIntakeFixture(t, "", nil)

		_, err := f.runner.Run(ctx, Intake, runs.TriggerManual)

		require.NoError(t, err)
		assert.Empty(t, f.llm.RunCalls())
		assert.Equal(t, runs.StatusSucceeded, f.finishStatus())
		assert.Equal(t, []string{
			"sync_rules:succeeded", "ensure_work:succeeded", "scan:succeeded", "drop_archived:succeeded", "config_merge:succeeded",
			"sync_lists:succeeded", "project_keys:succeeded", "links:succeeded", "push:succeeded", "advance_markers:succeeded",
		}, f.stepNames())
	})

	t.Run("a run with nothing to do has no commit count", func(t *testing.T) {
		f := newIntakeFixture(t, "", nil)
		_, err := f.runner.Run(ctx, Intake, runs.TriggerManual)
		require.NoError(t, err)
		head := gittest.RunGit(t, f.canon, nil, "rev-parse", "main")

		_, err = f.runner.Run(ctx, Intake, runs.TriggerManual)

		require.NoError(t, err)
		assert.Equal(t, head, gittest.RunGit(t, f.canon, nil, "rev-parse", "main"))
		assert.JSONEq(t, `{"projects":0,"unchanged":0,"dated":0,"lists_removed":0,"lists_restored":0,"lists_waiting":0}`, string(f.recorder.FinishCalls()[1].Summary))
	})

	t.Run("a push of only config files counts its commits", func(t *testing.T) {
		f := newIntakeFixture(t, "", nil)
		_, err := f.runner.Run(ctx, Intake, runs.TriggerManual)
		require.NoError(t, err)
		head := strings.TrimSpace(gittest.RunGit(t, f.canon, nil, "rev-parse", "main"))
		gittest.CommitFiles(t, f.client, map[string]string{"global/CLAUDE.md": "claude"}, "client change", time.Now())

		_, err = f.runner.Run(ctx, Intake, runs.TriggerManual)

		require.NoError(t, err)
		assert.Empty(t, f.llm.RunCalls())
		assert.Equal(t, "intake: config\n", gittest.RunGit(t, f.canon, nil, "log", "--format=%s", head+"..main"))
		assert.JSONEq(t, `{"projects":0,"redacted":0,"cleaned":0,"unchanged":0,"dated":0,"lists_removed":0,"lists_restored":0,"lists_waiting":0,"commits":1}`, string(f.recorder.FinishCalls()[1].Summary))
	})

	t.Run("changed project is judged, committed, pushed and marker advanced", func(t *testing.T) {
		f := newIntakeFixture(t, "===FILE: foo.md===\n"+intakeEntry+"===END===\n", nil)
		head := gittest.CommitFiles(t, f.client, map[string]string{
			"projects/proj1/memory/foo.md": intakeEntry,
		}, "client change", time.Now())

		_, err := f.runner.Run(ctx, Intake, runs.TriggerManual)

		require.NoError(t, err)
		require.Len(t, f.llm.RunCalls(), 1)
		req := f.llm.RunCalls()[0].Req
		assert.Equal(t, "sonnet", req.Model)
		assert.True(t, strings.HasPrefix(req.Prompt, "judge prompt\n\n"))

		content, err := os.ReadFile(filepath.Join(f.workDir, filepath.FromSlash(layout.Note("proj1", "foo.md"))))
		require.NoError(t, err)
		assert.Equal(t, intakeEntry, string(content))

		log := gittest.RunGit(t, f.canon, nil, "log", "--format=%s", "main")
		assert.Contains(t, log, "intake: proj1")
		marker := strings.TrimSpace(gittest.RunGit(t, f.client, nil, "rev-parse", "refs/intake/last-processed"))
		assert.Equal(t, head, marker)
		assert.Equal(t, runs.StatusSucceeded, f.finishStatus())
		assert.Contains(t, f.stepNames(), "judge:proj1:succeeded")
	})

	t.Run("archived identical candidate is dropped before the judge", func(t *testing.T) {
		f := newIntakeFixture(t, "", nil)
		gittest.CommitFiles(t, f.client, map[string]string{
			"projects/proj1/memory/foo.md": intakeEntry,
		}, "client change", time.Now())
		scratch := t.TempDir()
		entryDir := filepath.Join(scratch, filepath.FromSlash(layout.NotesDir("proj1")))
		require.NoError(t, os.MkdirAll(entryDir, 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(entryDir, "foo.md"), []byte(intakeEntry), 0o600))
		moved, err := archive.Move(scratch, archive.Record{
			Project: "proj1", File: "foo.md", Reason: archive.ReasonExpired, RunID: "r", At: time.Now(),
		})
		require.NoError(t, err)
		require.Empty(t, moved.Changed)
		archived, err := os.ReadFile(filepath.Join(scratch, filepath.FromSlash(archive.Path("proj1", "foo.md"))))
		require.NoError(t, err)
		gittest.CommitFiles(t, f.canon, map[string]string{
			archive.Path("proj1", "foo.md"): string(archived),
		}, "archive foo", time.Now())

		_, err = f.runner.Run(ctx, Intake, runs.TriggerManual)

		require.NoError(t, err)
		assert.Empty(t, f.llm.RunCalls())
		assert.Equal(t, runs.StatusSucceeded, f.finishStatus())
		assert.Contains(t, f.stepNames(), "drop_archived:succeeded")
		assert.NotContains(t, f.stepNames(), "judge:proj1:succeeded")
	})

	t.Run("llm error aborts before push and marker advance", func(t *testing.T) {
		f := newIntakeFixture(t, "", assert.AnError)
		gittest.CommitFiles(t, f.client, map[string]string{
			"projects/proj1/memory/foo.md": intakeEntry,
		}, "client change", time.Now())

		_, err := f.runner.Run(ctx, Intake, runs.TriggerManual)

		require.Error(t, err)
		assert.Equal(t, runs.StatusFailed, f.finishStatus())
		assert.Equal(t, []string{
			"sync_rules:succeeded", "ensure_work:succeeded", "scan:succeeded", "drop_archived:succeeded", "config_merge:succeeded",
			"sync_lists:succeeded", "project_keys:succeeded", "judge:proj1:failed",
		}, f.stepNames())
		out := gittest.RunGit(t, f.client, nil, "for-each-ref", "refs/intake")
		assert.Empty(t, strings.TrimSpace(out))
	})

	t.Run("recent client without lists holds the removal back", func(t *testing.T) {
		f := newIntakeFixture(t, "", nil)
		f.params[ParamSyncExclude] = "global/skills"
		gittest.CommitFiles(t, f.client, map[string]string{"global/CLAUDE.md": "claude"}, "client change", time.Now())
		gittest.CommitFiles(t, f.canon, map[string]string{
			"sync.yaml":         "include: [global]\nexclude: []\n",
			layout.Skill("old"): "old",
		}, "canonical skill", time.Now())

		_, err := f.runner.Run(ctx, Intake, runs.TriggerManual)

		require.NoError(t, err)
		assert.FileExists(t, filepath.Join(f.workDir, filepath.FromSlash(layout.Skill("old"))))
		var counted map[string]int
		finish := f.recorder.FinishCalls()
		require.NoError(t, json.Unmarshal(finish[len(finish)-1].Summary, &counted))
		assert.Equal(t, 1, counted["lists_waiting"])
	})

	t.Run("invalid sync setting fails at the first step", func(t *testing.T) {
		f := newIntakeFixture(t, "", nil)
		f.params[ParamSyncInclude] = "global/../x"

		_, err := f.runner.Run(ctx, Intake, runs.TriggerManual)

		require.Error(t, err)
		assert.Equal(t, []string{"sync_rules:failed"}, f.stepNames())
		assert.Equal(t, runs.StatusFailed, f.finishStatus())
	})

	t.Run("sync rules reach the scan and sync_lists removes unmanaged files", func(t *testing.T) {
		f := newIntakeFixture(t, "", nil)
		f.params[ParamSyncExclude] = "global/skills\nglobal/rules"
		gittest.CommitFiles(t, f.client, map[string]string{
			"sync.yaml":                "conflict: local\n",
			"global/CLAUDE.md":         "claude",
			"global/rules/a.md":        "rule",
			"global/skills/s/SKILL.md": "skill",
		}, "client change", time.Now())
		gittest.CommitFiles(t, f.canon, map[string]string{
			layout.Skill("old"): "old",
		}, "canonical skill", time.Now())

		_, err := f.runner.Run(ctx, Intake, runs.TriggerManual)

		require.NoError(t, err)
		_, err = os.Stat(filepath.Join(f.workDir, filepath.FromSlash(layout.Instructions())))
		require.NoError(t, err)
		assert.NoFileExists(t, filepath.Join(f.workDir, filepath.FromSlash(layout.Rule("a.md"))))
		assert.NoFileExists(t, filepath.Join(f.workDir, filepath.FromSlash(layout.Skill("s"))))
		assert.NoFileExists(t, filepath.Join(f.workDir, filepath.FromSlash(layout.Skill("old"))))
		assert.FileExists(t, filepath.Join(f.workDir, synclist.FileName))
		assert.Contains(t, f.stepNames(), "sync_lists:succeeded")
		log := gittest.RunGit(t, f.canon, nil, "log", "--format=%s", "main")
		assert.Contains(t, log, "intake: sync lists")
		var counted map[string]int
		finish := f.recorder.FinishCalls()
		require.NoError(t, json.Unmarshal(finish[len(finish)-1].Summary, &counted))
		assert.Equal(t, 1, counted["lists_removed"])
		assert.Contains(t, counted, "lists_restored")
		assert.Contains(t, counted, "lists_waiting")
	})

	t.Run("roots files are merged and committed when the server lists name them", func(t *testing.T) {
		f := newIntakeFixture(t, "", nil)
		f.params[ParamSyncInclude] += "\nroots/tool"
		gittest.CommitFiles(t, f.client, map[string]string{
			"sync.yaml":       "roots:\n  claude:\n    path: ~/.claude\n    kind: claude\n  tool:\n    path: ~/tool\n    kind: plain\n",
			"roots/tool/a.md": "tool note",
		}, "client change", time.Now())

		_, err := f.runner.Run(ctx, Intake, runs.TriggerManual)

		require.NoError(t, err)
		content, err := os.ReadFile(filepath.Join(f.workDir, filepath.FromSlash(layout.PlainFile("tool", "a.md"))))
		require.NoError(t, err)
		assert.Equal(t, "tool note", string(content))
		tree := gittest.RunGit(t, f.canon, nil, "ls-tree", "-r", "--name-only", "main")
		assert.Contains(t, tree, layout.PlainFile("tool", "a.md"))
	})

	t.Run("a missing roots directory does not fail the commits", func(t *testing.T) {
		f := newIntakeFixture(t, "", nil)
		gittest.CommitFiles(t, f.client, map[string]string{"global/CLAUDE.md": "claude"}, "client change", time.Now())

		_, err := f.runner.Run(ctx, Intake, runs.TriggerManual)

		require.NoError(t, err)
		assert.NoDirExists(t, filepath.Join(f.workDir, filepath.FromSlash(layout.PlainDir())))
	})

	t.Run("an empty store is synced until the first notes arrive", func(t *testing.T) {
		f := newIntakeFixture(t, "===FILE: foo.md===\n"+intakeEntry+"===END===\n", nil)
		require.NoError(t, os.RemoveAll(f.canon))
		gittest.InitBareRepo(t, f.canon)
		require.NoError(t, workrepo.EnsureWork(ctx, f.reposDir, f.workDir))

		_, err := f.runner.Run(ctx, Intake, runs.TriggerManual)
		require.NoError(t, err)
		_, err = f.runner.Run(ctx, Intake, runs.TriggerManual)
		require.NoError(t, err)
		gittest.CommitFiles(t, f.client, map[string]string{"projects/proj1/memory/foo.md": intakeEntry}, "client change", time.Now())

		_, err = f.runner.Run(ctx, Intake, runs.TriggerManual)

		require.NoError(t, err)
		assert.Equal(t, intakeEntry, gittest.RunGit(t, f.canon, nil, "show", "main:"+layout.Note("proj1", "foo.md")))
		_, err = f.runner.Run(ctx, Intake, runs.TriggerManual)
		require.NoError(t, err)
		assert.Equal(t, runs.StatusSucceeded, f.finishStatus())
	})

	links := func(t *testing.T, seed, pushed map[string]string, answers map[string]string) *intakeFixture {
		t.Helper()
		f := newIntakeFixture(t, "", nil)
		if len(seed) > 0 {
			gittest.CommitFiles(t, f.canon, seed, "seed notes", time.Now())
		}
		gittest.CommitFiles(t, f.client, pushed, "client change", time.Now())
		f.llm.RunFunc = func(_ context.Context, req llm.Request) (string, error) {
			for candidate, answer := range answers {
				if strings.Contains(req.Prompt, "--- "+candidate+" ---") {
					return answer, nil
				}
			}
			return "NOTHING", nil
		}
		_, err := f.runner.Run(ctx, Intake, runs.TriggerManual)
		require.NoError(t, err)
		return f
	}
	note := func(name, body string) string {
		return "---\nname: " + name + "\ndescription: a test entry\ntype: fact\n---\n" + body + "\n"
	}
	block := func(file, source, body string) string {
		return "===FILE: " + file + ".md FROM: " + source + "===\n" + note(file, body) + "===END===\n"
	}
	published := func(t *testing.T, f *intakeFixture, project, file string) string {
		t.Helper()
		content := gittest.RunGit(t, f.canon, nil, "show", "main:"+layout.Note(project, file))
		return string(frontmatter.SetUpdated([]byte(content), time.Time{}))
	}
	linksOutput := func(f *intakeFixture) string {
		for _, call := range f.recorder.StepCalls() {
			if call.Step.Step == stepLinks && call.Step.OutputTail != nil {
				return *call.Step.OutputTail
			}
		}
		return ""
	}

	t.Run("a candidate saved under another name updates links in another project", func(t *testing.T) {
		f := links(t,
			map[string]string{layout.Note("beta-project", "linker.md"): note("linker", "see [[old-name]]")},
			map[string]string{"projects/alpha-project/memory/old-name.md": note("old-name", "body")},
			map[string]string{"old-name.md": block("new-name", "old-name.md", "body")},
		)

		assert.Equal(t, note("linker", "see [[new-name]]"), published(t, f, "beta-project", "linker.md"))
		assert.Contains(t, gittest.RunGit(t, f.canon, nil, "log", "--format=%s", "main"), "intake: links")
		assert.Contains(t, f.stepNames(), "links:succeeded")
		assert.Contains(t, linksOutput(f), "updated links in 1 files")
	})

	t.Run("links of two candidates merged into one point to the merged note", func(t *testing.T) {
		f := links(t,
			map[string]string{layout.Note("alpha-project", "linker.md"): note("linker", "see [[one]] and [[two]]")},
			map[string]string{
				"projects/alpha-project/memory/one.md": note("one", "first"),
				"projects/alpha-project/memory/two.md": note("two", "second"),
			},
			map[string]string{"one.md": block("merged", "one.md, two.md", "both")},
		)

		assert.Equal(t, note("linker", "see [[merged]] and [[merged]]"), published(t, f, "alpha-project", "linker.md"))
	})

	t.Run("links of a covered candidate point to the covering note", func(t *testing.T) {
		f := links(t,
			map[string]string{
				layout.Note("alpha-project", "keeper.md"): note("keeper", "body"),
				layout.Note("alpha-project", "linker.md"): note("linker", "see [[dup]]"),
			},
			map[string]string{"projects/alpha-project/memory/dup.md": note("dup", "body")},
			map[string]string{"dup.md": "===COVERED: dup.md BY: keeper.md===\n"},
		)

		assert.Equal(t, note("linker", "see [[keeper]]"), published(t, f, "alpha-project", "linker.md"))
		assert.Equal(t, runs.StatusSucceeded, f.finishStatus())
	})

	t.Run("a candidate covered by two notes leaves links alone", func(t *testing.T) {
		f := links(t,
			map[string]string{
				layout.Note("alpha-project", "first.md"):  note("first", "one"),
				layout.Note("alpha-project", "second.md"): note("second", "two"),
				layout.Note("alpha-project", "linker.md"): note("linker", "see [[dup]]"),
			},
			map[string]string{"projects/alpha-project/memory/dup.md": note("dup", "body")},
			map[string]string{"dup.md": "===COVERED: dup.md BY: first.md===\n===COVERED: dup.md BY: second.md===\n"},
		)

		assert.Equal(t, note("linker", "see [[dup]]"), published(t, f, "alpha-project", "linker.md"))
		assert.Equal(t, runs.StatusSucceeded, f.finishStatus())
	})

	t.Run("a linking note judged before its target project is updated", func(t *testing.T) {
		f := links(t,
			map[string]string{},
			map[string]string{
				"projects/alpha-project/memory/linker.md":  note("linker", "see [[old-name]]"),
				"projects/beta-project/memory/old-name.md": note("old-name", "body"),
			},
			map[string]string{
				"linker.md":   block("linker", "linker.md", "see [[old-name]]"),
				"old-name.md": block("new-name", "old-name.md", "body"),
			},
		)

		assert.Equal(t, note("linker", "see [[new-name]]"), published(t, f, "alpha-project", "linker.md"))
	})

	t.Run("a linking note judged after its target project is updated", func(t *testing.T) {
		f := links(t,
			map[string]string{},
			map[string]string{
				"projects/alpha-project/memory/old-name.md": note("old-name", "body"),
				"projects/beta-project/memory/linker.md":    note("linker", "see [[old-name]]"),
			},
			map[string]string{
				"linker.md":   block("linker", "linker.md", "see [[old-name]]"),
				"old-name.md": block("new-name", "old-name.md", "body"),
			},
		)

		assert.Equal(t, note("linker", "see [[new-name]]"), published(t, f, "beta-project", "linker.md"))
	})

	t.Run("a source that is also a live note keeps its links", func(t *testing.T) {
		f := links(t,
			map[string]string{
				layout.Note("alpha-project", "old-name.md"): note("old-name", "body"),
				layout.Note("alpha-project", "linker.md"):   note("linker", "see [[old-name]]"),
			},
			map[string]string{"projects/alpha-project/memory/old-name.md": note("old-name", "more")},
			map[string]string{"old-name.md": block("new-name", "old-name.md", "more")},
		)

		assert.Equal(t, note("linker", "see [[old-name]]"), published(t, f, "alpha-project", "linker.md"))
		assert.Contains(t, linksOutput(f), "no links to update")
	})

	t.Run("a held op leaves links alone", func(t *testing.T) {
		f := links(t,
			map[string]string{layout.Note("alpha-project", "linker.md"): note("linker", "see [[old-name]]")},
			map[string]string{"projects/alpha-project/memory/old-name.md": note("old-name", "body")},
			map[string]string{"old-name.md": "===FILE: new-name.md FROM: old-name.md===\n---\nname: new-name\ndescription: d\ntype: fact\nmetadata:\n  a: b\n---\nbody\n===END===\n"},
		)

		assert.Equal(t, note("linker", "see [[old-name]]"), published(t, f, "alpha-project", "linker.md"))
		assert.Contains(t, linksOutput(f), "no links to update")
	})

	skill := "---\nname: deploy-app\ndescription: d\n---\nskill\n"
	record := func(reason, detail string) string {
		return "<!-- archived\nreason: " + reason + "\ndetail: " + detail + "\nrun: run-0\nat: 2026-12-06T03:00:00Z\nsha256: abc\n-->\n" + note("gone", "archived body")
	}
	lifted := func() map[string]string {
		return map[string]string{
			layout.Skill("deploy-app"):                      skill,
			layout.ArchivedNote("alpha-project", "gone.md"): record("lifted", layout.Skill("deploy-app")),
		}
	}

	t.Run("a new note linking to an archived note is published with the link to the covering skill", func(t *testing.T) {
		f := links(t,
			lifted(),
			map[string]string{"projects/alpha-project/memory/late.md": note("late", "see [[gone]]")},
			map[string]string{"late.md": block("late", "late.md", "see [[gone]]")},
		)

		assert.Equal(t, note("late", "see [[deploy-app]]"), published(t, f, "alpha-project", "late.md"))
	})

	t.Run("a run without projects follows links to archived notes", func(t *testing.T) {
		seed := lifted()
		seed[layout.Note("beta-project", "linker.md")] = note("linker", "see [[gone]]")
		f := links(t, seed, map[string]string{"README.md": "client"}, nil)

		assert.Empty(t, f.llm.RunCalls())
		assert.Equal(t, note("linker", "see [[deploy-app]]"), published(t, f, "beta-project", "linker.md"))
		assert.Contains(t, linksOutput(f), "updated links in 1 files")
	})

	t.Run("a late link to an expired note stays", func(t *testing.T) {
		f := links(t,
			map[string]string{layout.ArchivedNote("alpha-project", "gone.md"): record("expired", "")},
			map[string]string{"projects/alpha-project/memory/late.md": note("late", "see [[gone]]")},
			map[string]string{"late.md": block("late", "late.md", "see [[gone]]")},
		)

		assert.Equal(t, note("late", "see [[gone]]"), published(t, f, "alpha-project", "late.md"))
		assert.Contains(t, linksOutput(f), "no links to update")
	})

	t.Run("a split candidate leaves links alone", func(t *testing.T) {
		f := links(t,
			map[string]string{layout.Note("alpha-project", "linker.md"): note("linker", "see [[wide]]")},
			map[string]string{"projects/alpha-project/memory/wide.md": note("wide", "two things")},
			map[string]string{"wide.md": block("first", "wide.md", "one") + block("second", "wide.md", "two")},
		)

		assert.Equal(t, note("linker", "see [[wide]]"), published(t, f, "alpha-project", "linker.md"))
		assert.Contains(t, linksOutput(f), "no links to update")
	})

	t.Run("a candidate split between its own name and another leaves links alone", func(t *testing.T) {
		f := links(t,
			map[string]string{layout.Note("alpha-project", "linker.md"): note("linker", "see [[long-wide]]")},
			map[string]string{"projects/alpha-project/memory/wide.md": note("long-wide", "two things")},
			map[string]string{"wide.md": block("wide", "wide.md", "one") + block("second", "wide.md", "two")},
		)

		assert.Equal(t, note("linker", "see [[long-wide]]"), published(t, f, "alpha-project", "linker.md"))
		assert.Contains(t, linksOutput(f), "no links to update")
	})

	t.Run("a run without renamed candidates has no links to update", func(t *testing.T) {
		f := links(t,
			map[string]string{},
			map[string]string{"projects/alpha-project/memory/foo.md": intakeEntry},
			map[string]string{"foo.md": block("foo", "foo.md", "body")},
		)

		assert.Contains(t, f.stepNames(), "links:succeeded")
		assert.Contains(t, linksOutput(f), "no links to update")
		assert.NotContains(t, gittest.RunGit(t, f.canon, nil, "log", "--format=%s", "main"), "intake: links")
	})

	older := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	newer := time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC)
	dated := func(at time.Time) string {
		return string(frontmatter.SetUpdated([]byte(intakeEntry), at))
	}
	machineNote := func(at time.Time, body string) string {
		return "---\nname: foo\ndescription: a test entry\nmetadata:\n  type: fact\n  modified: " + at.Format(time.RFC3339) + "\n---\n" + body
	}
	counts := func(t *testing.T, f *intakeFixture) map[string]int {
		t.Helper()
		var counted map[string]int
		require.NoError(t, json.Unmarshal(f.recorder.FinishCalls()[0].Summary, &counted))
		return counted
	}

	t.Run("candidates that equal the store make no model call", func(t *testing.T) {
		f := newIntakeFixture(t, "", nil)
		gittest.CommitFiles(t, f.canon, map[string]string{
			layout.Note("proj1", "foo.md"): dated(older),
			layout.Note("proj2", "foo.md"): intakeEntry,
		}, "notes", time.Now())
		gittest.CommitFiles(t, f.client, map[string]string{
			"projects/proj1/memory/foo.md": intakeEntry,
			"projects/proj2/memory/foo.md": intakeEntry,
		}, "client change", time.Now())

		_, err := f.runner.Run(ctx, Intake, runs.TriggerManual)

		require.NoError(t, err)
		assert.Empty(t, f.llm.RunCalls())
		assert.Equal(t, runs.StatusSucceeded, f.finishStatus())
		assert.Equal(t, 2, counts(t, f)["unchanged"])
		assert.Equal(t, 0, counts(t, f)["dated"])
	})

	t.Run("a same text note with a later date updates the stored date without a model call", func(t *testing.T) {
		f := newIntakeFixture(t, "", nil)
		gittest.CommitFiles(t, f.canon, map[string]string{layout.Note("proj1", "foo.md"): dated(older)}, "notes", time.Now())
		gittest.CommitFiles(t, f.client, map[string]string{
			"projects/proj1/memory/foo.md": machineNote(newer, "body\n"),
		}, "client change", time.Now())

		_, err := f.runner.Run(ctx, Intake, runs.TriggerManual)

		require.NoError(t, err)
		assert.Empty(t, f.llm.RunCalls())
		assert.Equal(t, 1, counts(t, f)["dated"])
		assert.Equal(t, dated(newer), gittest.RunGit(t, f.canon, nil, "show", "main:"+layout.Note("proj1", "foo.md")))
		assert.Contains(t, gittest.RunGit(t, f.canon, nil, "log", "--format=%s", "main"), "intake: dates")
	})

	t.Run("a written note gets the newest date of its sources across machines", func(t *testing.T) {
		written := "---\nname: foo\ndescription: a test entry\ntype: fact\n---\nmerged\n"
		f := newIntakeFixture(t, "===FILE: foo.md FROM: foo.md===\n"+written+"===END===\n", nil)
		second := filepath.Join(f.reposDir, "clients", "c2.git")
		gittest.InitBareRepo(t, second)
		gittest.CommitFiles(t, f.client, map[string]string{"projects/proj1/memory/foo.md": machineNote(newer, "body\n")}, "first", time.Now())
		gittest.CommitFiles(t, second, map[string]string{"projects/proj1/memory/foo.md": machineNote(older, "body\nmore\n")}, "second", time.Now())

		_, err := f.runner.Run(ctx, Intake, runs.TriggerManual)

		require.NoError(t, err)
		assert.Equal(t, string(frontmatter.SetUpdated([]byte(written), newer)),
			gittest.RunGit(t, f.canon, nil, "show", "main:"+layout.Note("proj1", "foo.md")))
	})

	t.Run("a written note has no date when one machine gave none", func(t *testing.T) {
		written := "---\nname: foo\ndescription: a test entry\ntype: fact\n---\nmerged\n"
		f := newIntakeFixture(t, "===FILE: foo.md FROM: foo.md===\n"+written+"===END===\n", nil)
		second := filepath.Join(f.reposDir, "clients", "c2.git")
		gittest.InitBareRepo(t, second)
		gittest.CommitFiles(t, f.client, map[string]string{"projects/proj1/memory/foo.md": intakeEntry}, "first", time.Now())
		gittest.CommitFiles(t, second, map[string]string{"projects/proj1/memory/foo.md": machineNote(newer, "body\nmore\n")}, "second", time.Now())

		_, err := f.runner.Run(ctx, Intake, runs.TriggerManual)

		require.NoError(t, err)
		assert.Equal(t, written, gittest.RunGit(t, f.canon, nil, "show", "main:"+layout.Note("proj1", "foo.md")))
	})
}

func discardWhileHoldingLock(ctx context.Context, lock, workDir string) <-chan error {
	const discardHold = 300 * time.Millisecond
	locked := make(chan struct{})
	discarded := make(chan error, 1)
	go func() {
		discarded <- gitutil.WithFileLock(lock, func() error {
			close(locked)
			time.Sleep(discardHold)
			return workrepo.Discard(context.WithoutCancel(ctx), workDir)
		})
	}()
	<-locked
	return discarded
}

func TestRunnerIntakeStore(t *testing.T) {
	const discardHold = 300 * time.Millisecond

	t.Run("a gitignore in a skill folder does not keep files out of the store", func(t *testing.T) {
		f := newIntakeFixture(t, "", nil)
		gittest.CommitFiles(t, f.client, map[string]string{"global/skills/demo/data.txt": "data\n"}, "data", time.Now())
		gittest.CommitFiles(t, f.client, map[string]string{
			"global/skills/demo/.gitignore": "data.txt\n",
			"global/skills/demo/SKILL.md":   "---\nname: demo\ndescription: d\n---\nbody\n",
		}, "skill", time.Now())

		_, err := f.runner.Run(t.Context(), Intake, runs.TriggerManual)

		require.NoError(t, err)
		tree := gittest.RunGit(t, f.canon, nil, "ls-tree", "-r", "--name-only", "main")
		assert.Contains(t, tree, layout.SkillFile("demo", ".gitignore"))
		assert.Contains(t, tree, layout.Skill("demo"))
		assert.Contains(t, tree, layout.SkillFile("demo", "data.txt"))
	})

	t.Run("a discard during the judge does not lose the written note", func(t *testing.T) {
		f := newIntakeFixture(t, "", nil)
		gittest.CommitFiles(t, f.client, map[string]string{"projects/proj1/memory/foo.md": intakeEntry}, "client change", time.Now())
		discarded := make(chan error, 1)
		f.llm.RunFunc = func(ctx context.Context, _ llm.Request) (string, error) {
			locked := make(chan struct{})
			go func() {
				discarded <- gitutil.WithFileLock(f.runner.cfg.Lock, func() error {
					close(locked)
					time.Sleep(discardHold)
					return workrepo.Discard(context.WithoutCancel(ctx), f.workDir)
				})
			}()
			<-locked
			return "===FILE: foo.md===\n" + intakeEntry + "===END===\n", nil
		}

		_, err := f.runner.Run(t.Context(), Intake, runs.TriggerManual)

		require.NoError(t, err)
		require.NoError(t, <-discarded)
		assert.Equal(t, intakeEntry, gittest.RunGit(t, f.canon, nil, "show", "main:"+layout.Note("proj1", "foo.md")))
	})

	t.Run("a discard before the config merge does not lose the merged skill", func(t *testing.T) {
		f := newIntakeFixture(t, "", nil)
		skill := "---\nname: demo\ndescription: d\n---\nbody\n"
		gittest.CommitFiles(t, f.client, map[string]string{"global/skills/demo/SKILL.md": skill}, "skill", time.Now())
		var discarded <-chan error
		f.recorder.StepFunc = func(ctx context.Context, _ string, step StepResult) error {
			if step.Step == stepDropArchived {
				discarded = discardWhileHoldingLock(ctx, f.runner.cfg.Lock, f.workDir)
			}
			return nil
		}

		_, err := f.runner.Run(t.Context(), Intake, runs.TriggerManual)

		require.NoError(t, err)
		require.NotNil(t, discarded)
		require.NoError(t, <-discarded)
		assert.Equal(t, skill, gittest.RunGit(t, f.canon, nil, "show", "main:"+layout.Skill("demo")))
	})

	t.Run("a discard before the sync lists write does not lose the lists", func(t *testing.T) {
		f := newIntakeFixture(t, "", nil)
		var discarded <-chan error
		f.recorder.StepFunc = func(ctx context.Context, _ string, step StepResult) error {
			if step.Step == stepConfigMerge {
				discarded = discardWhileHoldingLock(ctx, f.runner.cfg.Lock, f.workDir)
			}
			return nil
		}

		_, err := f.runner.Run(t.Context(), Intake, runs.TriggerManual)

		require.NoError(t, err)
		require.NotNil(t, discarded)
		require.NoError(t, <-discarded)
		assert.Contains(t, gittest.RunGit(t, f.canon, nil, "ls-tree", "-r", "--name-only", "main"), synclist.FileName)
	})
}

func TestRunnerIntakeHeld(t *testing.T) {
	ctx := context.Background()

	t.Run("a file op that cannot be imported is held, retried and released", func(t *testing.T) {
		brokenOutput := "===FILE: foo.md===\n---\nname: foo\ndescription: a test entry\ntype: fact\nmetadata:\n  a: b\n---\nbody\n===END===\n" +
			"===FILE: bar.md===\n---\nname: bar\ndescription: a bar entry\n---\nbody\n===END===\n"
		f := newIntakeFixture(t, brokenOutput, nil)
		head := gittest.CommitFiles(t, f.client, map[string]string{
			"projects/proj1/memory/foo.md": intakeEntry,
			"projects/proj1/memory/bar.md": intakeEntry,
		}, "client change", time.Now())

		_, err := f.runner.Run(ctx, Intake, runs.TriggerManual)

		require.NoError(t, err)
		assert.Equal(t, runs.StatusPartial, f.finishStatus())
		assert.Contains(t, f.stepNames(), "advance_markers:succeeded")
		assert.Contains(t, f.stepNames(), "held:failed")
		marker := strings.TrimSpace(gittest.RunGit(t, f.client, nil, "rev-parse", "refs/intake/last-processed"))
		assert.Equal(t, head, marker)
		heldList, err := intake.ReadHeld(ctx, f.client)
		require.NoError(t, err)
		require.Len(t, heldList.Files, 1)
		assert.Equal(t, "projects/proj1/memory/foo.md", heldList.Files[0].Path)
		var counted map[string]int
		finish := f.recorder.FinishCalls()
		require.NoError(t, json.Unmarshal(finish[len(finish)-1].Summary, &counted))
		assert.Equal(t, 1, counted["held"])
		assert.Equal(t, 1, counted["repaired"])
		assert.Equal(t, 1, counted["fix_type_unknown"])

		f.llm.RunFunc = func(_ context.Context, _ llm.Request) (string, error) {
			return "===FILE: foo.md===\n" + intakeEntry + "===END===\n", nil
		}

		_, err = f.runner.Run(ctx, Intake, runs.TriggerManual)

		require.NoError(t, err)
		assert.Equal(t, runs.StatusSucceeded, f.finishStatus())
		heldList, err = intake.ReadHeld(ctx, f.client)
		require.NoError(t, err)
		assert.Empty(t, heldList.Files)
		out := gittest.RunGit(t, f.client, nil, "for-each-ref", intake.HeldRef)
		assert.Empty(t, strings.TrimSpace(out))
	})

	t.Run("a held op matching no candidate holds every candidate of the project", func(t *testing.T) {
		f := newIntakeFixture(t, "===FILE: renamed.md===\n---\nname: x\ndescription: d\ntype: fact\nmetadata:\n  a: b\n---\nbody\n===END===\n", nil)
		gittest.CommitFiles(t, f.client, map[string]string{
			"projects/proj1/memory/foo.md": intakeEntry,
		}, "client change", time.Now())

		_, err := f.runner.Run(ctx, Intake, runs.TriggerManual)

		require.NoError(t, err)
		assert.Equal(t, runs.StatusPartial, f.finishStatus())
		assert.Contains(t, f.stepNames(), "held:failed")
		heldList, err := intake.ReadHeld(ctx, f.client)
		require.NoError(t, err)
		require.Len(t, heldList.Files, 1)
		assert.Equal(t, "projects/proj1/memory/foo.md", heldList.Files[0].Path)
		assert.True(t, strings.HasPrefix(heldList.Files[0].Reason, "unmatched held op renamed.md: "))
	})

	t.Run("an unmatched op never replaces the reason of an exact hold", func(t *testing.T) {
		broken := "---\nname: x\ndescription: d\ntype: fact\nmetadata:\n  a: b\n---\nbody\n"
		f := newIntakeFixture(t, "===FILE: renamed.md===\n"+broken+"===END===\n===FILE: foo.md===\n"+broken+"===END===\n", nil)
		gittest.CommitFiles(t, f.client, map[string]string{
			"projects/proj1/memory/foo.md": intakeEntry,
			"projects/proj1/memory/bar.md": intakeEntry,
		}, "client change", time.Now())

		_, err := f.runner.Run(ctx, Intake, runs.TriggerManual)

		require.NoError(t, err)
		heldList, err := intake.ReadHeld(ctx, f.client)
		require.NoError(t, err)
		require.Len(t, heldList.Files, 2)
		assert.Equal(t, "projects/proj1/memory/bar.md", heldList.Files[0].Path)
		assert.True(t, strings.HasPrefix(heldList.Files[0].Reason, "unmatched held op renamed.md: "))
		assert.Equal(t, "projects/proj1/memory/foo.md", heldList.Files[1].Path)
		assert.False(t, strings.HasPrefix(heldList.Files[1].Reason, "unmatched held op"))
	})
}

func TestIntakeAddHeld(t *testing.T) {
	const project = "alpha-project"
	candidate := func(project, name string) intake.MemoryCandidate {
		return intake.MemoryCandidate{
			Project:   project,
			Path:      "projects/" + project + "/memory/" + name,
			StorePath: layout.NotesDir(project) + "/" + name,
		}
	}
	client := func(id string, names ...string) intake.ClientScan {
		scan := intake.ClientScan{ID: id}
		for _, name := range names {
			scan.Memory = append(scan.Memory, candidate(project, name))
		}
		return scan
	}
	file := func(name, reason string) intake.HeldFile {
		return intake.HeldFile{Path: candidate(project, name).Path, Reason: reason}
	}
	run := func(applied ops.ApplyResult, clients ...intake.ClientScan) map[string][]intake.HeldFile {
		held := map[string][]intake.HeldFile{}
		intakeAddHeld(project, intake.ScanResult{Clients: clients}, applied, held)
		return held
	}

	t.Run("a source matching no candidate releases nothing", func(t *testing.T) {
		applied := ops.ApplyResult{Held: []ops.RejectedOp{{Name: "one.md", Reason: "bad", Sources: []string{"two.md", "typo.md"}}}}

		held := run(applied, client("alpha-pc", "one.md", "two.md", "three.md"))

		assert.Equal(t, map[string][]intake.HeldFile{"alpha-pc": {
			file("one.md", "bad"),
			file("two.md", "held op one.md: bad"),
			file("three.md", "unmatched held op one.md: bad"),
		}}, held)
	})

	t.Run("a source the judge omitted is held", func(t *testing.T) {
		applied := ops.ApplyResult{Held: []ops.RejectedOp{{Name: "merged.md", Reason: "bad", Sources: []string{"one.md"}}}}

		held := run(applied, client("alpha-pc", "one.md", "two.md"))

		assert.Equal(t, map[string][]intake.HeldFile{"alpha-pc": {
			file("one.md", "held op merged.md: bad"),
			file("two.md", "unmatched held op merged.md: bad"),
		}}, held)
	})

	t.Run("applied names and applied sources are released", func(t *testing.T) {
		applied := ops.ApplyResult{
			AppliedSources: map[string][]string{"good.md": {}, "merged.md": {"two.md"}},
			Held:           []ops.RejectedOp{{Name: "bad.md", Reason: "bad"}},
		}

		held := run(applied, client("alpha-pc", "bad.md", "good.md", "two.md", "four.md"))

		assert.Equal(t, map[string][]intake.HeldFile{"alpha-pc": {
			file("bad.md", "bad"),
			file("four.md", "unmatched held op bad.md: bad"),
		}}, held)
	})

	t.Run("a source shared by an applied op and a held op is held", func(t *testing.T) {
		applied := ops.ApplyResult{
			AppliedSources: map[string][]string{"good.md": {"split.md"}},
			Held:           []ops.RejectedOp{{Name: "bad.md", Reason: "bad", Sources: []string{"split.md"}}},
		}

		held := run(applied, client("alpha-pc", "split.md"))

		assert.Equal(t, map[string][]intake.HeldFile{"alpha-pc": {file("split.md", "held op bad.md: bad")}}, held)
	})

	t.Run("an applied name listed by a held op is held", func(t *testing.T) {
		applied := ops.ApplyResult{
			AppliedSources: map[string][]string{"one.md": {}},
			Held:           []ops.RejectedOp{{Name: "bad.md", Reason: "bad", Sources: []string{"one.md"}}},
		}

		held := run(applied, client("alpha-pc", "one.md"))

		assert.Equal(t, map[string][]intake.HeldFile{"alpha-pc": {file("one.md", "held op bad.md: bad")}}, held)
	})

	t.Run("an applied name does not release a candidate its sources omit", func(t *testing.T) {
		applied := ops.ApplyResult{
			AppliedSources: map[string][]string{"one.md": {"two.md"}},
			Held:           []ops.RejectedOp{{Name: "bad.md", Reason: "bad"}},
		}

		held := run(applied, client("alpha-pc", "one.md", "two.md"))

		assert.Equal(t, map[string][]intake.HeldFile{"alpha-pc": {file("one.md", "unmatched held op bad.md: bad")}}, held)
	})

	t.Run("sources of an overwritten write do not release", func(t *testing.T) {
		applied := ops.ApplyResult{
			Applied:        []string{"x.md", "x.md"},
			AppliedSources: map[string][]string{"x.md": {"two.md"}},
			Held:           []ops.RejectedOp{{Name: "bad.md", Reason: "bad"}},
		}

		held := run(applied, client("alpha-pc", "one.md", "two.md"))

		assert.Equal(t, map[string][]intake.HeldFile{"alpha-pc": {file("one.md", "unmatched held op bad.md: bad")}}, held)
	})

	t.Run("sources release only the exact file name", func(t *testing.T) {
		applied := ops.ApplyResult{
			AppliedSources: map[string][]string{"foo-bar.md": {"foo-bar.md"}},
			Held:           []ops.RejectedOp{{Name: "bad.md", Reason: "bad"}},
		}

		held := run(applied, client("alpha-pc", "foo_bar.md", "foo-bar.md"))

		assert.Equal(t, map[string][]intake.HeldFile{"alpha-pc": {file("foo_bar.md", "unmatched held op bad.md: bad")}}, held)
	})

	t.Run("names are compared in normalized form", func(t *testing.T) {
		applied := ops.ApplyResult{Held: []ops.RejectedOp{{Name: "feedback-x.md", Reason: "bad"}}}

		held := run(applied, client("alpha-pc", "feedback_x.md"))

		assert.Equal(t, map[string][]intake.HeldFile{"alpha-pc": {file("feedback_x.md", "bad")}}, held)
	})

	t.Run("a name present in two clients is held for both", func(t *testing.T) {
		applied := ops.ApplyResult{Held: []ops.RejectedOp{{Name: "one.md", Reason: "bad"}}}

		held := run(applied, client("alpha-pc", "one.md"), client("beta-pc", "one.md"))

		want := []intake.HeldFile{file("one.md", "bad")}
		assert.Equal(t, map[string][]intake.HeldFile{"alpha-pc": want, "beta-pc": want}, held)
	})

	t.Run("a candidate of another project is never held", func(t *testing.T) {
		applied := ops.ApplyResult{Held: []ops.RejectedOp{{Name: "merged.md", Reason: "bad", Sources: []string{"one.md"}}}}
		other := intake.ClientScan{ID: "alpha-pc", Memory: []intake.MemoryCandidate{candidate("beta-project", "one.md")}}

		assert.Empty(t, run(applied, other))
	})

	t.Run("no held op holds nothing", func(t *testing.T) {
		assert.Empty(t, run(ops.ApplyResult{AppliedSources: map[string][]string{"one.md": {}}}, client("alpha-pc", "one.md", "two.md")))
	})

	t.Run("a file keeps its own reason over a later op listing it as a source", func(t *testing.T) {
		applied := ops.ApplyResult{Held: []ops.RejectedOp{
			{Name: "one.md", Reason: "own"},
			{Name: "two.md", Reason: "other", Sources: []string{"one.md", "two.md"}},
		}}

		held := run(applied, client("alpha-pc", "one.md", "two.md"))

		assert.Equal(t, map[string][]intake.HeldFile{"alpha-pc": {file("one.md", "own"), file("two.md", "other")}}, held)
	})
}
