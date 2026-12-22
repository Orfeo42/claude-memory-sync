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

	"claude-memory-sync/internal/archive"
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
			"sync_lists:succeeded", "project_keys:succeeded", "push:succeeded", "advance_markers:succeeded",
		}, f.stepNames())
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
		require.Empty(t, moved)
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
		f := newIntakeFixture(t, "===FILE: foo.md===\n"+broken+"===END===\n===FILE: renamed.md===\n"+broken+"===END===\n", nil)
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
	candidate := func(project, name string) intake.MemoryCandidate {
		return intake.MemoryCandidate{
			Project:   project,
			Path:      "projects/" + project + "/memory/" + name,
			StorePath: layout.NotesDir(project) + "/" + name,
		}
	}
	const project = "alpha-project"
	scan := intake.ScanResult{Clients: []intake.ClientScan{
		{ID: "alpha-pc", Memory: []intake.MemoryCandidate{
			candidate(project, "one.md"),
			candidate(project, "two.md"),
			candidate(project, "three.md"),
			candidate("beta-project", "one.md"),
		}},
		{ID: "beta-pc", Memory: []intake.MemoryCandidate{
			candidate(project, "one.md"),
		}},
	}}
	const onePath = "projects/alpha-project/memory/one.md"
	const twoPath = "projects/alpha-project/memory/two.md"
	const threePath = "projects/alpha-project/memory/three.md"

	t.Run("sources hold exactly the named candidates", func(t *testing.T) {
		held := map[string][]intake.HeldFile{}

		intakeAddHeld(project, scan, ops.RejectedOp{Name: "two.md", Reason: "bad", Sources: []string{"one.md", "two.md"}}, held)

		assert.Equal(t, []intake.HeldFile{
			{Path: onePath, Reason: "held op two.md: bad"},
			{Path: twoPath, Reason: "bad"},
		}, held["alpha-pc"])
		assert.Equal(t, []intake.HeldFile{{Path: onePath, Reason: "held op two.md: bad"}}, held["beta-pc"])
	})

	t.Run("a later op naming a file as source keeps the file's own reason", func(t *testing.T) {
		held := map[string][]intake.HeldFile{}

		intakeAddHeld(project, scan, ops.RejectedOp{Name: "one.md", Reason: "own"}, held)
		intakeAddHeld(project, scan, ops.RejectedOp{Name: "two.md", Reason: "other", Sources: []string{"one.md", "two.md"}}, held)

		kept := map[string]string{}
		for _, file := range held["alpha-pc"] {
			kept[file.Path] = file.Reason
		}
		assert.Equal(t, map[string]string{onePath: "own", twoPath: "other"}, kept)
	})

	t.Run("a source name present in two clients is held for both", func(t *testing.T) {
		held := map[string][]intake.HeldFile{}

		intakeAddHeld(project, scan, ops.RejectedOp{Name: "merged.md", Reason: "bad", Sources: []string{"one.md"}}, held)

		want := []intake.HeldFile{{Path: onePath, Reason: "held op merged.md: bad"}}
		assert.Equal(t, map[string][]intake.HeldFile{"alpha-pc": want, "beta-pc": want}, held)
	})

	t.Run("sources matching no candidate hold the whole project", func(t *testing.T) {
		held := map[string][]intake.HeldFile{}

		intakeAddHeld(project, scan, ops.RejectedOp{Name: "merged.md", Reason: "bad", Sources: []string{"missing.md"}}, held)

		reason := "unmatched held op merged.md: bad"
		assert.Equal(t, map[string][]intake.HeldFile{
			"alpha-pc": {{Path: onePath, Reason: reason}, {Path: twoPath, Reason: reason}, {Path: threePath, Reason: reason}},
			"beta-pc":  {{Path: onePath, Reason: reason}},
		}, held)
	})

	t.Run("one unmatched source among matched ones holds the whole project", func(t *testing.T) {
		held := map[string][]intake.HeldFile{}
		partial := intake.ScanResult{Clients: []intake.ClientScan{
			{ID: "alpha-pc", Memory: []intake.MemoryCandidate{candidate(project, "a.md"), candidate(project, "b.md")}},
		}}

		intakeAddHeld(project, partial, ops.RejectedOp{Name: "merged.md", Reason: "bad", Sources: []string{"a.md", "missing.md"}}, held)

		reason := "unmatched held op merged.md: bad"
		assert.Equal(t, map[string][]intake.HeldFile{"alpha-pc": {
			{Path: "projects/alpha-project/memory/a.md", Reason: reason},
			{Path: "projects/alpha-project/memory/b.md", Reason: reason},
		}}, held)
	})

	t.Run("no sources holds the exact name match", func(t *testing.T) {
		held := map[string][]intake.HeldFile{}

		intakeAddHeld(project, scan, ops.RejectedOp{Name: "two.md", Reason: "bad"}, held)

		assert.Equal(t, map[string][]intake.HeldFile{"alpha-pc": {{Path: twoPath, Reason: "bad"}}}, held)
	})

	t.Run("a candidate of another project is never held", func(t *testing.T) {
		held := map[string][]intake.HeldFile{}

		intakeAddHeld("beta-project", scan, ops.RejectedOp{Name: "merged.md", Reason: "bad", Sources: []string{"one.md"}}, held)

		assert.Equal(t, map[string][]intake.HeldFile{
			"alpha-pc": {{Path: "projects/beta-project/memory/one.md", Reason: "held op merged.md: bad"}},
		}, held)
	})
}
