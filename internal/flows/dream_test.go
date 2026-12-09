package flows

import (
	"cmp"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/changes"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/dream"
	"claude-memory-sync/internal/gitutil/gittest"
	"claude-memory-sync/internal/guardrails"
	"claude-memory-sync/internal/knowgraph"
	"claude-memory-sync/internal/llm"
	"claude-memory-sync/internal/pipeline/client"
	"claude-memory-sync/internal/runs"
)

const (
	dreamApp       = "HOME-dev-app"
	dreamLib       = "HOME-dev-lib"
	dreamNoBlocks  = `{"blocked": []}`
	dreamMerge     = "===MERGE: a.md <= b.md===\n---\nname: a\ndescription: merged a\nmetadata:\n  type: project\n---\nmerged body\n===END===\n"
	dreamMove      = "===MOVE: x.md => HOME-dev-lib===\n"
	dreamExpire    = "===ARCHIVE: old.md expired===\n"
	dreamMergeInto = "===MERGE-INTO: s.md => HOME-dev-lib===\n---\nname: s\ndescription: merged s\nmetadata:\n  type: project\n---\nmerged into lib\n===END===\n"
)

var dreamProjectLine = regexp.MustCompile(`PROJECT: (\S+)`)

func dreamEntry(name string) string {
	return "---\nname: " + name + "\ndescription: about " + name + "\nmetadata:\n  type: project\n---\n" + name + " body\n"
}

func dreamSeed() map[string]string {
	seed := map[string]string{
		"projects/HOME-dev-app/memory/MEMORY.md": "# Memory index\n",
		"projects/HOME-dev-lib/memory/MEMORY.md": "# Memory index\n",
		"projects/HOME-dev-lib/memory/l.md":      dreamEntry("l"),
	}
	for _, name := range []string{"a", "b", "x", "old"} {
		seed["projects/HOME-dev-app/memory/"+name+".md"] = dreamEntry(name)
	}
	return seed
}

type dreamFixture struct {
	runner       *Runner
	cfg          Config
	bare         string
	seedHead     string
	rec          *recorded
	notifier     *MockNotifier
	plans        map[string]string
	verdict      string
	planCalls    []string
	planInputs   []string
	judgeInputs  []string
	judgeCalls   int
	topicPlans   map[string]string
	topicKeys    []string
	topicInputs  []string
	curatePlan   string
	curateInputs []string
	factPlans    map[string][]string
	factTopics   []string
	factInputs   []string
	liftPlans    map[string]string
	liftInputs   []string
	factsVerdict string
	factsJudged  []string
	created      []client.CreateChangeRequest
	createErr    error
	candidates   []knowgraph.Node
	graph        knowgraph.Graph
	params       map[string]string
	rules        dreamRulesFake
	skills       dreamSkillsFake
}

func newDreamFixture(t *testing.T, seed map[string]string) *dreamFixture {
	t.Helper()

	f := &dreamFixture{
		plans:        map[string]string{},
		topicPlans:   map[string]string{},
		factPlans:    map[string][]string{},
		liftPlans:    map[string]string{},
		verdict:      dreamNoBlocks,
		factsVerdict: dreamFactsOK,
		rules:        newDreamRulesFake(),
		params:       map[string]string{ParamDreamArchiveMaxPercent: "20", ParamNotifyURL: "https://hook.example/x", ParamSkillReviewDays: "7", ParamKnowledgePages: "true"},
	}
	f.cfg = newTestConfig(t, seed)
	f.bare = filepath.Join(f.cfg.ReposDir, "canonical.git")
	f.seedHead = strings.TrimSpace(gittest.RunGit(t, f.bare, nil, "rev-parse", "main"))

	recorder, rec := newRecorder()
	f.rec = rec
	f.notifier = newNotifier()
	f.runner = New(f.cfg, Deps{
		LLM:      &MockLLM{RunFunc: f.llmRun},
		Recorder: recorder,
		Settings: &MockSettings{
			PromptFunc: func(_ context.Context, name string) (string, error) { return "PROMPT:" + name, nil },
			ParamFunc:  func(_ context.Context, key string) (string, error) { return f.params[key], nil },
		},
		Pipeline: &MockPipeline{CreateFunc: f.rules.create, ListFunc: f.rules.list, CreateChangeFunc: func(_ context.Context, req client.CreateChangeRequest) (changes.Change, error) {
			if f.createErr != nil {
				return changes.Change{}, f.createErr
			}
			f.created = append(f.created, req)
			return changes.Change{ID: "c-1"}, nil
		}},
		Notifier: f.notifier,
		Graph: &MockGraph{
			ViewFunc:             func(context.Context, knowgraph.Filter) (knowgraph.Graph, error) { return f.graph, nil },
			ForgetCandidatesFunc: func(context.Context) ([]knowgraph.Node, error) { return f.candidates, nil },
		},
	})
	return f
}

func (f *dreamFixture) llmRun(_ context.Context, req llm.Request) (string, error) {
	if out, ok := f.factsRun(req.Prompt); ok {
		return out, nil
	}
	if out, ok := f.rules.run(req.Prompt); ok {
		return out, nil
	}
	if out, ok := f.skills.run(req.Prompt); ok {
		return out, nil
	}
	if strings.HasPrefix(req.Prompt, "PROMPT:dream-fidelity") {
		f.judgeCalls++
		f.judgeInputs = append(f.judgeInputs, req.Prompt)
		return f.verdict, nil
	}
	if strings.HasPrefix(req.Prompt, "PROMPT:dream-topics-curate") {
		f.curateInputs = append(f.curateInputs, req.Prompt)
		return cmp.Or(f.curatePlan, "NOTHING"), nil
	}
	key := dreamProjectLine.FindStringSubmatch(req.Prompt)[1]
	if strings.HasPrefix(req.Prompt, "PROMPT:dream-topics") {
		f.topicKeys = append(f.topicKeys, key)
		f.topicInputs = append(f.topicInputs, req.Prompt)
		return cmp.Or(f.topicPlans[key], "NOTHING"), nil
	}
	f.planCalls = append(f.planCalls, key)
	f.planInputs = append(f.planInputs, req.Prompt)
	if plan, ok := f.plans[key]; ok {
		return plan, nil
	}
	return "NOTHING", nil
}

func (f *dreamFixture) markerAtSeed(t *testing.T) {
	t.Helper()
	require.NoError(t, dream.AdvanceMarker(t.Context(), f.cfg.ReposDir, f.seedHead))
}

func (f *dreamFixture) pushToCanonical(t *testing.T, files map[string]string) {
	t.Helper()
	gittest.CommitFiles(t, f.bare, files, "later", time.Now())
}

func (f *dreamFixture) exists(rel string) bool {
	_, err := os.Stat(filepath.Join(f.cfg.WorkDir, rel))
	return err == nil
}

func (f *dreamFixture) read(t *testing.T, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(f.cfg.WorkDir, rel))
	require.NoError(t, err)
	return string(data)
}

func (f *dreamFixture) counts(t *testing.T) map[string]int {
	t.Helper()
	out := map[string]int{}
	require.NoError(t, json.Unmarshal(f.rec.summary, &out))
	return out
}

func (f *dreamFixture) marker(t *testing.T) string {
	t.Helper()
	sha, err := dream.Marker(t.Context(), f.cfg.ReposDir)
	require.NoError(t, err)
	return sha
}

func (f *dreamFixture) run(t *testing.T) {
	t.Helper()
	_, err := f.runner.Run(t.Context(), Dream, runs.TriggerManual)
	require.NoError(t, err)
}

func TestRunnerDream(t *testing.T) {
	t.Run("first run applies a merge, a move and an archive", func(t *testing.T) {
		f := newDreamFixture(t, dreamSeed())
		f.plans[dreamApp] = dreamMerge + dreamMove + dreamExpire

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		assert.Contains(t, f.read(t, "projects/HOME-dev-app/memory/a.md"), "merged body")
		assert.False(t, f.exists("projects/HOME-dev-app/memory/b.md"))
		assert.True(t, f.exists("projects/HOME-dev-lib/memory/x.md"))
		assert.False(t, f.exists("projects/HOME-dev-app/memory/x.md"))
		assert.True(t, f.exists("archive/projects/HOME-dev-app/memory/old.md"))
		assert.Equal(t, map[string]int{"projects": 2, "index_stubbed": 0, "rejected": 0, "blocked": 0, "merged": 1, "moved": 1, "archived": 1, "topics_created": 0, "topics_linked": 0, "topics_rejected": 0}, f.counts(t))

		require.Len(t, f.created, 3)
		assert.Equal(t, []changes.Kind{changes.KindMerged, changes.KindMoved, changes.KindArchived}, []changes.Kind{f.created[0].Kind, f.created[1].Kind, f.created[2].Kind})
		subjects := strings.Fields(gittest.RunGit(t, f.cfg.WorkDir, nil, "log", "--format=%H", f.seedHead+"..HEAD"))
		assert.Len(t, subjects, 3)
		for _, req := range f.created {
			assert.Equal(t, "dream", req.Flow)
			assert.Equal(t, "run-1", req.RunID)
			assert.Contains(t, subjects, req.CommitSHA)
			touched := strings.Fields(gittest.RunGit(t, f.cfg.WorkDir, nil, "show", "--name-only", "--no-renames", "--format=", req.CommitSHA))
			assert.Subset(t, req.Paths, touched)
		}

		assert.Contains(t, gittest.RunGit(t, f.bare, nil, "log", "--format=%s", "main"), "dream: ")
		assert.Equal(t, f.seedHead, f.marker(t))
		require.Len(t, f.notifier.SendCalls(), 1)
		assert.Equal(t, "dream", f.notifier.SendCalls()[0].Ev.Flow)
		assert.Equal(t, string(runs.StatusSucceeded), f.notifier.SendCalls()[0].Ev.Status)
		assert.Equal(t, 1, f.judgeCalls)
	})

	t.Run("index stub step commits once and the second run commits nothing", func(t *testing.T) {
		seed := dreamSeed()
		seed["projects/HOME-dev-app/memory/MEMORY.md"] = "# Memory index\n\n<!-- digest -->\nx\n<!-- end -->\n\n- [a](a.md) — about a\n"
		f := newDreamFixture(t, seed)

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		assert.Equal(t, runs.StepSucceeded, f.rec.stepNamed("index_stub").Status)
		assert.Equal(t, guardrails.IndexStub, f.read(t, "projects/HOME-dev-app/memory/MEMORY.md"))
		assert.Equal(t, 1, f.counts(t)["index_stubbed"])
		require.Len(t, f.created, 1)
		assert.Equal(t, changes.KindRewritten, f.created[0].Kind)
		assert.Equal(t, "index replaced by stub", f.created[0].Reason)
		assert.Equal(t, []string{"projects/HOME-dev-app/memory/MEMORY.md"}, f.created[0].Paths)
		assert.Len(t, strings.Fields(gittest.RunGit(t, f.cfg.WorkDir, nil, "log", "--format=%H", f.seedHead+"..HEAD")), 1)

		f.run(t)

		assert.Equal(t, 0, f.counts(t)["index_stubbed"])
		assert.Len(t, f.created, 1)
		assert.Len(t, strings.Fields(gittest.RunGit(t, f.cfg.WorkDir, nil, "log", "--format=%H", f.seedHead+"..HEAD")), 1)
	})

	t.Run("failed index stub record fails the run and reverts the commit", func(t *testing.T) {
		seed := dreamSeed()
		seed["projects/HOME-dev-app/memory/MEMORY.md"] = "old index\n"
		f := newDreamFixture(t, seed)
		f.createErr = domain.Error(domain.ErrUpstream, "pipeline down")

		_, err := f.runner.Run(t.Context(), Dream, runs.TriggerManual)

		require.Error(t, err)
		assert.Equal(t, runs.StepFailed, f.rec.stepNamed("index_stub").Status)
		assert.Contains(t, gittest.RunGit(t, f.cfg.WorkDir, nil, "log", "--format=%s", f.seedHead+"..HEAD"), "Revert")
	})

	t.Run("judge blocks one change and the others are applied", func(t *testing.T) {
		f := newDreamFixture(t, dreamSeed())
		f.plans[dreamApp] = dreamMerge + dreamExpire
		f.verdict = `{"blocked": [{"file": "old.md", "why": "still needed"}]}`

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		assert.True(t, f.exists("projects/HOME-dev-app/memory/old.md"))
		assert.False(t, f.exists("projects/HOME-dev-app/memory/b.md"))
		assert.Equal(t, 1, f.counts(t)["blocked"])
		assert.Equal(t, 1, f.counts(t)["merged"])
		assert.Zero(t, f.counts(t)["archived"])
	})

	t.Run("merge into another project replaces the namesake and removes the source", func(t *testing.T) {
		seed := dreamSeed()
		seed["projects/HOME-dev-app/memory/s.md"] = dreamEntry("s-app")
		seed["projects/HOME-dev-lib/memory/s.md"] = dreamEntry("s-lib")
		f := newDreamFixture(t, seed)
		f.plans[dreamApp] = dreamMergeInto

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		require.NotEmpty(t, f.planInputs)
		assert.Contains(t, f.planInputs[0], "SAME NAME IN OTHER PROJECTS:\n--- HOME-dev-lib/s.md ---\n")
		assert.Contains(t, f.planInputs[0], "s-lib body")
		require.Len(t, f.judgeInputs, 1)
		assert.Contains(t, f.judgeInputs[0], "SAME NAME IN OTHER PROJECTS:\n--- HOME-dev-lib/s.md ---\n")
		assert.Contains(t, f.read(t, "projects/HOME-dev-lib/memory/s.md"), "merged into lib")
		assert.False(t, f.exists("projects/HOME-dev-app/memory/s.md"))
		assert.Equal(t, 1, f.counts(t)["merged"])
		require.Len(t, f.created, 1)
		assert.Equal(t, changes.KindMerged, f.created[0].Kind)
	})

	t.Run("judge blocks a merge into another project", func(t *testing.T) {
		seed := dreamSeed()
		seed["projects/HOME-dev-app/memory/s.md"] = dreamEntry("s-app")
		seed["projects/HOME-dev-lib/memory/s.md"] = dreamEntry("s-lib")
		f := newDreamFixture(t, seed)
		f.plans[dreamApp] = dreamMergeInto
		f.verdict = `{"blocked": [{"file": "s.md", "why": "facts lost"}]}`

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		assert.Equal(t, dreamEntry("s-app"), f.read(t, "projects/HOME-dev-app/memory/s.md"))
		assert.Equal(t, dreamEntry("s-lib"), f.read(t, "projects/HOME-dev-lib/memory/s.md"))
		assert.Equal(t, 1, f.counts(t)["blocked"])
		assert.Zero(t, f.counts(t)["merged"])
		assert.Empty(t, f.created)
	})

	t.Run("rewrite replaces the entry and is recorded as rewritten", func(t *testing.T) {
		f := newDreamFixture(t, dreamSeed())
		f.plans[dreamApp] = "===REWRITE: a.md===\n" + strings.Replace(dreamEntry("a"), "a body", "clear body", 1) + "===END===\n"

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		assert.Contains(t, f.read(t, "projects/HOME-dev-app/memory/a.md"), "clear body")
		assert.Equal(t, 1, f.judgeCalls)
		assert.Equal(t, 1, f.counts(t)["rewritten"])
		require.Len(t, f.created, 1)
		assert.Equal(t, changes.KindRewritten, f.created[0].Kind)
	})

	t.Run("rejected change is not applied and the judge is not asked", func(t *testing.T) {
		f := newDreamFixture(t, dreamSeed())
		f.plans[dreamApp] = "===MOVE: x.md => HOME-dev-nope===\n"

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		assert.True(t, f.exists("projects/HOME-dev-app/memory/x.md"))
		assert.Equal(t, 1, f.counts(t)["rejected"])
		assert.Zero(t, f.judgeCalls)
		assert.Empty(t, f.created)
	})

	t.Run("unused candidate is archived without a model call", func(t *testing.T) {
		f := newDreamFixture(t, dreamSeed())
		f.markerAtSeed(t)
		f.candidates = []knowgraph.Node{{ID: "projects/HOME-dev-lib/memory/l.md", Project: dreamLib}}

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		assert.Empty(t, f.planCalls)
		assert.Zero(t, f.judgeCalls)
		assert.False(t, f.exists("projects/HOME-dev-lib/memory/l.md"))
		assert.Contains(t, f.read(t, "archive/projects/HOME-dev-lib/memory/l.md"), "unused")
		require.Len(t, f.created, 1)
		assert.Equal(t, "unused", f.created[0].Reason)
		assert.Equal(t, 1, f.counts(t)["archived"])
	})

	t.Run("archive stop applies nothing and keeps the marker", func(t *testing.T) {
		f := newDreamFixture(t, dreamSeed())
		f.markerAtSeed(t)
		f.pushToCanonical(t, map[string]string{"projects/HOME-dev-app/memory/n.md": dreamEntry("n")})
		f.graph = knowgraph.Graph{Nodes: []knowgraph.Node{{ID: "projects/HOME-dev-app/memory/n.md", Kind: knowgraph.KindMemory, Project: dreamApp}}}
		f.plans[dreamApp] = dreamExpire + "===ARCHIVE: x.md expired===\n"

		f.run(t)

		assert.Equal(t, runs.StatusPartial, f.rec.status)
		assert.Equal(t, runs.StepFailed, f.rec.stepNamed("dream:HOME-dev-app").Status)
		assert.Equal(t, runs.StepSkipped, f.rec.stepNamed("advance_marker").Status)
		assert.Equal(t, 1, f.counts(t)["stopped"])
		assert.True(t, f.exists("projects/HOME-dev-app/memory/old.md"))
		assert.True(t, f.exists("projects/HOME-dev-app/memory/x.md"))
		assert.Empty(t, f.created)
		assert.Equal(t, f.seedHead, f.marker(t))
	})

	t.Run("failed change record reverts the commit", func(t *testing.T) {
		f := newDreamFixture(t, dreamSeed())
		f.plans[dreamApp] = dreamExpire
		f.createErr = domain.Error(domain.ErrUpstream, "pipeline down")

		f.run(t)

		assert.Equal(t, runs.StatusPartial, f.rec.status)
		assert.Equal(t, runs.StepFailed, f.rec.stepNamed("dream:HOME-dev-app").Status)
		assert.True(t, f.exists("projects/HOME-dev-app/memory/old.md"))
		assert.False(t, f.exists("archive/projects/HOME-dev-app/memory/old.md"))
		assert.Contains(t, gittest.RunGit(t, f.cfg.WorkDir, nil, "log", "--format=%s", f.seedHead+"..HEAD"), "Revert")
	})

	t.Run("malformed judge verdict applies nothing", func(t *testing.T) {
		f := newDreamFixture(t, dreamSeed())
		f.plans[dreamApp] = dreamMerge
		f.verdict = "looks fine to me"

		f.run(t)

		assert.Equal(t, runs.StatusPartial, f.rec.status)
		assert.Equal(t, runs.StepFailed, f.rec.stepNamed("dream:HOME-dev-app").Status)
		assert.True(t, f.exists("projects/HOME-dev-app/memory/b.md"))
		assert.Empty(t, f.created)
	})

	t.Run("later run asks the model only for the project of a changed path", func(t *testing.T) {
		f := newDreamFixture(t, dreamSeed())
		f.markerAtSeed(t)
		f.pushToCanonical(t, map[string]string{"projects/HOME-dev-lib/memory/n.md": dreamEntry("n")})
		f.graph = knowgraph.Graph{Nodes: []knowgraph.Node{
			{ID: "projects/HOME-dev-app/memory/a.md", Kind: knowgraph.KindMemory, Project: dreamApp},
			{ID: "projects/HOME-dev-lib/memory/n.md", Kind: knowgraph.KindMemory, Project: dreamLib},
		}}

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		assert.Equal(t, []string{dreamLib}, f.planCalls)
		assert.NotEqual(t, f.seedHead, f.marker(t))
	})

	t.Run("later run asks the model for projects sharing an entry name", func(t *testing.T) {
		seed := dreamSeed()
		seed["projects/HOME-dev-lib/memory/a.md"] = dreamEntry("a")
		f := newDreamFixture(t, seed)
		f.markerAtSeed(t)

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		assert.ElementsMatch(t, []string{dreamApp, dreamLib}, f.planCalls)
	})
}

func TestDreamDecodeVerdict(t *testing.T) {
	t.Run("plain json", func(t *testing.T) {
		got, err := dreamDecodeVerdict[dreamVerdict](` {"blocked": []}` + "\n")
		require.NoError(t, err)
		assert.Empty(t, got.Blocked)
	})

	t.Run("fenced json with entries", func(t *testing.T) {
		got, err := dreamDecodeVerdict[dreamVerdict]("```json\n{\"blocked\": [{\"file\": \"a.md\", \"why\": \"x\"}]}\n```")
		require.NoError(t, err)
		assert.Equal(t, []dreamBlocked{{File: "a.md", Why: "x"}}, got.Blocked)
	})

	t.Run("prose around json is rejected", func(t *testing.T) {
		_, err := dreamDecodeVerdict[dreamVerdict](`Here: {"blocked": []}`)
		require.ErrorIs(t, err, errDreamJudgeFormat)
	})

	t.Run("unknown field is rejected", func(t *testing.T) {
		_, err := dreamDecodeVerdict[dreamVerdict](`{"blocked": [], "extra": 1}`)
		require.ErrorIs(t, err, errDreamJudgeFormat)
	})

	t.Run("trailing data is rejected", func(t *testing.T) {
		_, err := dreamDecodeVerdict[dreamVerdict](`{"blocked": []} {"blocked": []}`)
		require.ErrorIs(t, err, errDreamJudgeFormat)
	})
}
