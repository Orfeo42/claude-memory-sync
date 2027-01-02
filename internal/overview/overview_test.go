package overview

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"claude-memory-sync/internal/changes"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/flows"
	"claude-memory-sync/internal/gitutil/gittest"
	"claude-memory-sync/internal/habits"
	"claude-memory-sync/internal/intake"
	"claude-memory-sync/internal/knowgraph"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/pipeline"
	"claude-memory-sync/internal/pipeline/client"
	"claude-memory-sync/internal/runs"
	"claude-memory-sync/internal/synclist"
	"claude-memory-sync/internal/syncstatus"
	"claude-memory-sync/internal/synthsettings"
	"claude-memory-sync/internal/workrepo"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	instructionsText = "instructions\n"
	plainRuleText    = "plain rule\n"
	scopedRuleText   = "---\napplies_to:\n  - \"*.go\"\n---\nscoped\n"
)

var testNow = time.Date(2026, 12, 22, 10, 7, 0, 0, time.Local)

type fixture struct {
	pipe     *MockPipeline
	settings *MockSettings
	flows    *MockFlowState
	graph    *MockGraph
	sync     *MockSyncStatus
	workDir  string
	reposDir string
}

func initWorkRepo(t *testing.T) string {
	t.Helper()
	workDir := filepath.Join(t.TempDir(), "work")
	gittest.RunGit(t, "", nil, "init", "--initial-branch=main", workDir)
	gittest.RunGit(t, workDir, nil, "-c", "user.name=test-seed", "-c", "user.email=test-seed@test.local", "commit", "--allow-empty", "-m", "seed")
	return workDir
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	return &fixture{
		pipe: &MockPipeline{
			ListFunc:     func(_ context.Context, _ client.ListParams) ([]pipeline.Proposal, error) { return nil, nil },
			ListRunsFunc: func(_ context.Context, _ client.ListRunsParams) ([]runs.Run, error) { return nil, nil },
			ListHabitSuggestionsFunc: func(_ context.Context, _ habits.SuggestionStatus) ([]habits.Suggestion, error) {
				return nil, nil
			},
			ListChangesFunc: func(_ context.Context, _ client.ListChangesParams) ([]changes.Change, error) {
				return nil, nil
			},
		},
		settings: &MockSettings{
			ParamsFunc:   func(_ context.Context) ([]synthsettings.Param, error) { return nil, nil },
			ScheduleFunc: func(_ context.Context, _ flows.Name) (string, error) { return "0 1 * * *", nil },
		},
		flows: &MockFlowState{RunningFunc: func(_ flows.Name) bool { return false }},
		graph: &MockGraph{
			ViewFunc: func(_ context.Context, _ knowgraph.Filter) (knowgraph.Graph, error) { return knowgraph.Graph{}, nil },
		},
		sync:     &MockSyncStatus{MachinesFunc: func(_ context.Context, _ synclist.Rules) ([]syncstatus.Machine, error) { return nil, nil }},
		workDir:  initWorkRepo(t),
		reposDir: t.TempDir(),
	}
}

func (f *fixture) service() Service {
	return Service{Pipeline: f.pipe, Settings: f.settings, Flows: f.flows, Graph: f.graph, Sync: f.sync, WorkDir: f.workDir, ReposDir: f.reposDir}
}

func writeStoreFile(t *testing.T, workDir, path, content string) {
	t.Helper()
	full := filepath.Join(workDir, filepath.FromSlash(path))
	require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o750))
	require.NoError(t, os.WriteFile(full, []byte(content), 0o600))
}

func seedHeld(t *testing.T, reposDir, machine string, files []intake.HeldFile) {
	t.Helper()
	gittest.InitBareRepo(t, filepath.Join(reposDir, "clients", machine+".git"))
	require.NoError(t, intake.WriteHeld(t.Context(), reposDir, machine, "", files))
}

func run(id string, status runs.Status, age time.Duration) runs.Run {
	return runs.Run{ID: id, Status: status, StartedAt: testNow.Add(-age)}
}

func (f *fixture) listRuns(byFlow map[flows.Name][]runs.Run) {
	f.pipe.ListRunsFunc = func(_ context.Context, params client.ListRunsParams) ([]runs.Run, error) {
		return byFlow[flows.Name(params.Flow)], nil
	}
}

func buildWith(t *testing.T, f *fixture) Overview {
	t.Helper()
	got, err := f.service().Build(t.Context(), testNow)
	require.NoError(t, err)
	return got
}

func assertUpstreamFailure(t *testing.T, f *fixture) {
	t.Helper()
	_, err := f.service().Build(t.Context(), testNow)
	assert.ErrorIs(t, err, domain.ErrUpstream)
}

func emptyStoreFixture(t *testing.T) *fixture {
	t.Helper()
	f := newFixture(t)
	f.pipe.ListFunc = func(_ context.Context, _ client.ListParams) ([]pipeline.Proposal, error) {
		return []pipeline.Proposal{{ID: "p1"}}, nil
	}
	f.pipe.ListChangesFunc = func(_ context.Context, _ client.ListChangesParams) ([]changes.Change, error) {
		return []changes.Change{{ID: "c1"}}, nil
	}
	return f
}

func assertEmptyStore(t *testing.T, got Overview) {
	t.Helper()
	assert.Equal(t, Store{}, got.Store)
	assert.Zero(t, got.Attention.BrokenLinks)
	assert.Equal(t, 1, got.Attention.PendingProposals)
	assert.Equal(t, 1, got.Attention.Total)
	assert.Len(t, got.Flows, len(flows.Names()))
	assert.Equal(t, []changes.Change{{ID: "c1"}}, got.LatestChanges)
}

func TestBuild(t *testing.T) {
	t.Run("empty sources give empty arrays and the six flows", func(t *testing.T) {
		got, err := newFixture(t).service().Build(t.Context(), testNow)

		require.NoError(t, err)
		assert.Equal(t, testNow, got.GeneratedAt)
		assert.Equal(t, Attention{FailedRuns: []runs.Run{}, HeldFiles: []HeldFile{}, MachinesWithoutToken: []string{}}, got.Attention)
		assert.Equal(t, []MachineState{}, got.Machines)
		assert.Equal(t, []changes.Change{}, got.LatestChanges)
		assert.Equal(t, Store{}, got.Store)
		next := time.Date(2026, 12, 23, 1, 0, 0, 0, time.Local)
		assert.Equal(t, []Flow{
			{Name: "intake", NextRun: &next},
			{Name: "lessons", NextRun: &next},
			{Name: "habits", NextRun: &next},
			{Name: "habits-review", NextRun: &next},
			{Name: "dream", NextRun: &next},
			{Name: "proposal-apply", NextRun: &next},
		}, got.Flows)
	})

	t.Run("collects attention and totals it", func(t *testing.T) {
		f := newFixture(t)
		f.pipe.ListFunc = func(_ context.Context, _ client.ListParams) ([]pipeline.Proposal, error) {
			return []pipeline.Proposal{{ID: "p1"}, {ID: "p2"}}, nil
		}
		f.listRuns(map[flows.Name][]runs.Run{
			flows.Intake:        {run("partial", runs.StatusPartial, 72*time.Hour)},
			flows.Dream:         {run("interrupted", runs.StatusInterrupted, time.Hour)},
			flows.ProposalApply: {run("failed", runs.StatusFailed, 2*time.Hour)},
		})
		f.graph.ViewFunc = func(_ context.Context, _ knowgraph.Filter) (knowgraph.Graph, error) {
			return knowgraph.Graph{BrokenLinks: []knowgraph.BrokenLink{{Source: "a"}, {Source: "b"}, {Source: "c"}}}, nil
		}
		seedHeld(t, f.reposDir, "beta-laptop", []intake.HeldFile{{Path: "global/a.md", Reason: "r3"}})
		seedHeld(t, f.reposDir, "alpha-pc", []intake.HeldFile{{Path: "global/b.md", Reason: "r2"}, {Path: "global/a.md", Reason: "r1"}})
		pushed := testNow.Add(-time.Hour)
		f.sync.MachinesFunc = func(_ context.Context, _ synclist.Rules) ([]syncstatus.Machine, error) {
			return []syncstatus.Machine{
				{ID: "gamma-pc"},
				{ID: "beta-laptop"},
				{ID: "alpha-pc", LastPush: &pushed, Lists: &syncstatus.Lists{Conflict: "local"}, Access: &syncstatus.Access{ID: "2"}},
			}, nil
		}

		got := buildWith(t, f)

		assert.Equal(t, 2, got.Attention.PendingProposals)
		require.Len(t, got.Attention.FailedRuns, 3)
		assert.Equal(t, "interrupted", got.Attention.FailedRuns[0].ID)
		assert.Equal(t, "failed", got.Attention.FailedRuns[1].ID)
		assert.Equal(t, "partial", got.Attention.FailedRuns[2].ID)
		assert.Equal(t, []HeldFile{
			{Machine: "alpha-pc", Path: "global/a.md", Reason: "r1"},
			{Machine: "alpha-pc", Path: "global/b.md", Reason: "r2"},
			{Machine: "beta-laptop", Path: "global/a.md", Reason: "r3"},
		}, got.Attention.HeldFiles)
		assert.Equal(t, []string{"beta-laptop", "gamma-pc"}, got.Attention.MachinesWithoutToken)
		assert.Equal(t, 3, got.Attention.BrokenLinks)
		assert.Equal(t, 2+3+3+2+3, got.Attention.Total)
		assert.Equal(t, []MachineState{
			{Name: "alpha-pc", LastPush: &pushed, Conflict: "local", ActiveToken: true, HeldFiles: 2},
			{Name: "beta-laptop", HeldFiles: 1},
			{Name: "gamma-pc"},
		}, got.Machines)
		require.Len(t, f.pipe.ListCalls(), 1)
		require.NotNil(t, f.pipe.ListCalls()[0].Params.Status)
		assert.Equal(t, pipeline.StatusPending, *f.pipe.ListCalls()[0].Params.Status)
		assert.Equal(t, pendingLimit, f.pipe.ListCalls()[0].Params.Limit)
		require.Len(t, f.pipe.ListRunsCalls(), len(flows.Names()))
		assert.Equal(t, client.ListRunsParams{Flow: "intake", Limit: runHistoryLimit}, f.pipe.ListRunsCalls()[0].Params)
		assert.Len(t, f.graph.ViewCalls(), 1)
	})

	t.Run("counts pending habit suggestions into the total", func(t *testing.T) {
		f := newFixture(t)
		f.pipe.ListHabitSuggestionsFunc = func(_ context.Context, _ habits.SuggestionStatus) ([]habits.Suggestion, error) {
			return []habits.Suggestion{{ID: "s1"}, {ID: "s2"}}, nil
		}

		got := buildWith(t, f)

		assert.Equal(t, 2, got.Attention.PendingHabitSuggestions)
		assert.Equal(t, 2, got.Attention.Total)
		require.Len(t, f.pipe.ListHabitSuggestionsCalls(), 1)
		assert.Equal(t, habits.SuggestionPending, f.pipe.ListHabitSuggestionsCalls()[0].Status)
	})

	t.Run("habit suggestions error fails the build with its section", func(t *testing.T) {
		f := newFixture(t)
		f.pipe.ListHabitSuggestionsFunc = func(_ context.Context, _ habits.SuggestionStatus) ([]habits.Suggestion, error) {
			return nil, domain.Error(domain.ErrUpstream, "down")
		}

		_, err := f.service().Build(t.Context(), testNow)

		require.ErrorIs(t, err, domain.ErrUpstream)
		assert.Contains(t, domain.ErrorAttrs(err), slog.String("section", "habit_suggestions"))
	})

	t.Run("revoked machine needs no attention", func(t *testing.T) {
		f := newFixture(t)
		revoked := testNow.Add(-time.Hour)
		f.sync.MachinesFunc = func(_ context.Context, _ synclist.Rules) ([]syncstatus.Machine, error) {
			return []syncstatus.Machine{{ID: "alpha-pc", Access: &syncstatus.Access{ID: "1", RevokedAt: &revoked}}}, nil
		}

		got := buildWith(t, f)

		assert.Equal(t, []string{}, got.Attention.MachinesWithoutToken)
		assert.Zero(t, got.Attention.Total)
		assert.Equal(t, []MachineState{{Name: "alpha-pc"}}, got.Machines)
	})

	t.Run("failed then succeeded is cleared", func(t *testing.T) {
		f := newFixture(t)
		f.listRuns(map[flows.Name][]runs.Run{
			flows.Dream: {run("ok", runs.StatusSucceeded, time.Hour), run("bad", runs.StatusFailed, 2*time.Hour)},
		})

		got := buildWith(t, f)

		assert.Equal(t, []runs.Run{}, got.Attention.FailedRuns)
		assert.Equal(t, "ok", got.Flows[4].LastRun.ID)
	})

	t.Run("running after failed still lists the failed one", func(t *testing.T) {
		f := newFixture(t)
		f.listRuns(map[flows.Name][]runs.Run{
			flows.Dream: {run("now", runs.StatusRunning, time.Minute), run("bad", runs.StatusFailed, time.Hour)},
		})

		got := buildWith(t, f)

		require.Len(t, got.Attention.FailedRuns, 1)
		assert.Equal(t, "bad", got.Attention.FailedRuns[0].ID)
		assert.Equal(t, "now", got.Flows[4].LastRun.ID)
	})

	t.Run("reports flows with running flag and last run", func(t *testing.T) {
		f := newFixture(t)
		f.flows.RunningFunc = func(flow flows.Name) bool { return flow == flows.Dream }
		f.pipe.ListRunsFunc = func(_ context.Context, params client.ListRunsParams) ([]runs.Run, error) {
			if params.Flow != string(flows.Intake) {
				return nil, nil
			}
			return []runs.Run{{ID: "last"}}, nil
		}
		f.settings.ScheduleFunc = func(_ context.Context, _ flows.Name) (string, error) { return "0 0 31 2 *", nil }

		got, err := f.service().Build(t.Context(), testNow)

		require.NoError(t, err)
		assert.Equal(t, []Flow{
			{Name: "intake", LastRun: &runs.Run{ID: "last"}},
			{Name: "lessons"},
			{Name: "habits"},
			{Name: "habits-review"},
			{Name: "dream", Running: true},
			{Name: "proposal-apply"},
		}, got.Flows)
	})

	t.Run("summarises the store and latest changes", func(t *testing.T) {
		f := newFixture(t)
		writeStoreFile(t, f.workDir, layout.Instructions(), instructionsText)
		writeStoreFile(t, f.workDir, layout.Rule("plain.md"), plainRuleText)
		writeStoreFile(t, f.workDir, layout.Rule("scoped.md"), scopedRuleText)
		f.graph.ViewFunc = func(_ context.Context, _ knowgraph.Filter) (knowgraph.Graph, error) {
			return knowgraph.Graph{Nodes: []knowgraph.Node{
				{Kind: knowgraph.KindMemory, Project: "alpha-project", Bytes: 10},
				{Kind: knowgraph.KindMemory, Project: "alpha-project", Bytes: 20},
				{Kind: knowgraph.KindRule, Bytes: 5},
				{Kind: knowgraph.KindTopic, Bytes: 100},
				{Kind: knowgraph.KindProject, Project: "beta-project", Bytes: 100},
			}}, nil
		}
		f.pipe.ListChangesFunc = func(_ context.Context, _ client.ListChangesParams) ([]changes.Change, error) {
			return []changes.Change{{ID: "c1"}}, nil
		}

		got, err := f.service().Build(t.Context(), testNow)

		require.NoError(t, err)
		assert.Equal(t, Store{Files: 3, Topics: 1, Projects: 1, Bytes: 35, AlwaysLoadedBytes: len(instructionsText) + len(plainRuleText)}, got.Store)
		assert.Equal(t, []changes.Change{{ID: "c1"}}, got.LatestChanges)
		require.Len(t, f.pipe.ListChangesCalls(), 1)
		assert.Equal(t, latestChangesMax, f.pipe.ListChangesCalls()[0].Params.Limit)
	})

	t.Run("proposals error fails the build", func(t *testing.T) {
		f := newFixture(t)
		f.pipe.ListFunc = func(_ context.Context, _ client.ListParams) ([]pipeline.Proposal, error) {
			return nil, domain.Error(domain.ErrUpstream, "down")
		}

		assertUpstreamFailure(t, f)
	})

	t.Run("runs error fails the build", func(t *testing.T) {
		f := newFixture(t)
		f.pipe.ListRunsFunc = func(_ context.Context, _ client.ListRunsParams) ([]runs.Run, error) {
			return nil, domain.Error(domain.ErrUpstream, "down")
		}

		assertUpstreamFailure(t, f)
	})

	t.Run("schedule error fails the build", func(t *testing.T) {
		f := newFixture(t)
		f.settings.ScheduleFunc = func(_ context.Context, _ flows.Name) (string, error) {
			return "", domain.Error(domain.ErrUpstream, "down")
		}

		assertUpstreamFailure(t, f)
	})

	t.Run("params error fails the build", func(t *testing.T) {
		f := newFixture(t)
		f.settings.ParamsFunc = func(_ context.Context) ([]synthsettings.Param, error) {
			return nil, domain.Error(domain.ErrUpstream, "down")
		}

		assertUpstreamFailure(t, f)
	})

	t.Run("sync status error fails the build", func(t *testing.T) {
		f := newFixture(t)
		f.sync.MachinesFunc = func(_ context.Context, _ synclist.Rules) ([]syncstatus.Machine, error) {
			return nil, domain.Error(domain.ErrUpstream, "down")
		}

		assertUpstreamFailure(t, f)
	})

	t.Run("graph view error fails the build", func(t *testing.T) {
		f := newFixture(t)
		f.graph.ViewFunc = func(_ context.Context, _ knowgraph.Filter) (knowgraph.Graph, error) {
			return knowgraph.Graph{}, domain.Error(domain.ErrUpstream, "down")
		}

		assertUpstreamFailure(t, f)
	})

	t.Run("changes error fails the build", func(t *testing.T) {
		f := newFixture(t)
		f.pipe.ListChangesFunc = func(_ context.Context, _ client.ListChangesParams) ([]changes.Change, error) {
			return nil, domain.Error(domain.ErrUpstream, "down")
		}

		assertUpstreamFailure(t, f)
	})

	t.Run("absent clone gives an empty store with the rest intact", func(t *testing.T) {
		f := emptyStoreFixture(t)
		f.workDir = filepath.Join(f.workDir, "none")

		assertEmptyStore(t, buildWith(t, f))
		assert.Empty(t, f.graph.ViewCalls())
		assert.NoDirExists(t, f.workDir)
	})

	t.Run("clone of a canonical repo without commits gives an empty store", func(t *testing.T) {
		f := emptyStoreFixture(t)
		gittest.InitBareRepo(t, filepath.Join(f.reposDir, "canonical.git"))
		f.workDir = filepath.Join(t.TempDir(), "work")
		require.NoError(t, workrepo.EnsureWork(t.Context(), f.reposDir, f.workDir))
		service := f.service()
		service.Graph = knowgraph.NewStore(f.workDir, filepath.Join(t.TempDir(), "graph.json"), nil)

		got, err := service.Build(t.Context(), testNow)

		require.NoError(t, err)
		assertEmptyStore(t, got)
	})

	t.Run("corrupted HEAD fails the build", func(t *testing.T) {
		f := newFixture(t)
		require.NoError(t, os.WriteFile(filepath.Join(f.workDir, ".git", "HEAD"), []byte("broken\n"), 0o600))

		_, err := f.service().Build(t.Context(), testNow)

		assert.Error(t, err)
	})

	t.Run("graph not found with a clone present fails the build", func(t *testing.T) {
		f := newFixture(t)
		f.graph.ViewFunc = func(_ context.Context, _ knowgraph.Filter) (knowgraph.Graph, error) {
			return knowgraph.Graph{}, domain.Error(domain.ErrNotFound, "git object not readable")
		}

		_, err := f.service().Build(t.Context(), testNow)

		require.NotErrorIs(t, err, domain.ErrNotFound)
		require.ErrorIs(t, err, domain.ErrInternal)
		assert.Contains(t, domain.ErrorAttrs(err), slog.String("cause", "git object not readable: not found"))
	})

	t.Run("broken held list fails the build", func(t *testing.T) {
		f := newFixture(t)
		require.NoError(t, os.MkdirAll(filepath.Join(f.reposDir, "clients", "alpha-pc.git"), 0o750))

		_, err := f.service().Build(t.Context(), testNow)

		assert.Error(t, err)
	})
}
