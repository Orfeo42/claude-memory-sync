package overview

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"claude-memory-sync/internal/changes"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/flows"
	"claude-memory-sync/internal/gitutil/gittest"
	"claude-memory-sync/internal/intake"
	"claude-memory-sync/internal/knowgraph"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/pipeline"
	"claude-memory-sync/internal/pipeline/client"
	"claude-memory-sync/internal/runs"
	"claude-memory-sync/internal/synclist"
	"claude-memory-sync/internal/syncstatus"
	"claude-memory-sync/internal/synthsettings"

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

func newFixture(t *testing.T) *fixture {
	t.Helper()
	return &fixture{
		pipe: &MockPipeline{
			ListFunc:     func(_ context.Context, _ client.ListParams) ([]pipeline.Proposal, error) { return nil, nil },
			ListRunsFunc: func(_ context.Context, _ client.ListRunsParams) ([]runs.Run, error) { return nil, nil },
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
			ViewFunc:   func(_ context.Context, _ knowgraph.Filter) (knowgraph.Graph, error) { return knowgraph.Graph{}, nil },
			ReportFunc: func(_ context.Context) (knowgraph.Overview, error) { return knowgraph.Overview{}, nil },
		},
		sync:     &MockSyncStatus{MachinesFunc: func(_ context.Context, _ synclist.Rules) ([]syncstatus.Machine, error) { return nil, nil }},
		workDir:  t.TempDir(),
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

func failedRun(id string, status runs.Status, age time.Duration) runs.Run {
	return runs.Run{ID: id, Status: status, StartedAt: testNow.Add(-age)}
}

func TestBuild(t *testing.T) {
	t.Run("empty sources give empty arrays and the three flows", func(t *testing.T) {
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
			{Name: "dream", NextRun: &next},
			{Name: "proposal-apply", NextRun: &next},
		}, got.Flows)
	})

	t.Run("collects attention and totals it", func(t *testing.T) {
		f := newFixture(t)
		f.pipe.ListFunc = func(_ context.Context, _ client.ListParams) ([]pipeline.Proposal, error) {
			return []pipeline.Proposal{{ID: "p1"}, {ID: "p2"}}, nil
		}
		f.pipe.ListRunsFunc = func(_ context.Context, params client.ListRunsParams) ([]runs.Run, error) {
			if params.Status == nil {
				return nil, nil
			}
			byStatus := map[runs.Status][]runs.Run{
				runs.StatusFailed:      {failedRun("old-failed", runs.StatusFailed, failedRunWindow+time.Minute)},
				runs.StatusPartial:     {failedRun("partial", runs.StatusPartial, 2*time.Hour)},
				runs.StatusInterrupted: {failedRun("interrupted", runs.StatusInterrupted, time.Hour)},
			}
			return byStatus[*params.Status], nil
		}
		f.graph.ReportFunc = func(_ context.Context) (knowgraph.Overview, error) {
			return knowgraph.Overview{Counts: knowgraph.Counts{BrokenLinks: 3}}, nil
		}
		seedHeld(t, f.reposDir, "beta-laptop", []intake.HeldFile{{Path: "global/a.md", Reason: "r3"}})
		seedHeld(t, f.reposDir, "alpha-pc", []intake.HeldFile{{Path: "global/b.md", Reason: "r2"}, {Path: "global/a.md", Reason: "r1"}})
		revoked := testNow.Add(-time.Hour)
		f.sync.MachinesFunc = func(_ context.Context, _ synclist.Rules) ([]syncstatus.Machine, error) {
			return []syncstatus.Machine{
				{ID: "gamma-pc", Access: &syncstatus.Access{ID: "1", RevokedAt: &revoked}},
				{ID: "beta-laptop"},
				{ID: "alpha-pc", LastPush: &revoked, Lists: &syncstatus.Lists{Conflict: "local"}, Access: &syncstatus.Access{ID: "2"}},
			}, nil
		}

		got, err := f.service().Build(t.Context(), testNow)

		require.NoError(t, err)
		assert.Equal(t, 2, got.Attention.PendingProposals)
		require.Len(t, got.Attention.FailedRuns, 2)
		assert.Equal(t, "interrupted", got.Attention.FailedRuns[0].ID)
		assert.Equal(t, "partial", got.Attention.FailedRuns[1].ID)
		assert.Equal(t, []HeldFile{
			{Machine: "alpha-pc", Path: "global/a.md", Reason: "r1"},
			{Machine: "alpha-pc", Path: "global/b.md", Reason: "r2"},
			{Machine: "beta-laptop", Path: "global/a.md", Reason: "r3"},
		}, got.Attention.HeldFiles)
		assert.Equal(t, []string{"beta-laptop", "gamma-pc"}, got.Attention.MachinesWithoutToken)
		assert.Equal(t, 3, got.Attention.BrokenLinks)
		assert.Equal(t, 2+2+3+2+3, got.Attention.Total)
		assert.Equal(t, []MachineState{
			{Name: "alpha-pc", LastPush: &revoked, Conflict: "local", ActiveToken: true, HeldFiles: 2},
			{Name: "beta-laptop", HeldFiles: 1},
			{Name: "gamma-pc"},
		}, got.Machines)
		require.Len(t, f.pipe.ListCalls(), 1)
		require.NotNil(t, f.pipe.ListCalls()[0].Params.Status)
		assert.Equal(t, pipeline.StatusPending, *f.pipe.ListCalls()[0].Params.Status)
		assert.Equal(t, pendingLimit, f.pipe.ListCalls()[0].Params.Limit)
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

	failures := []struct {
		name     string
		sabotage func(f *fixture)
	}{
		{"proposals", func(f *fixture) {
			f.pipe.ListFunc = func(_ context.Context, _ client.ListParams) ([]pipeline.Proposal, error) {
				return nil, domain.Error(domain.ErrUpstream, "down")
			}
		}},
		{"runs", func(f *fixture) {
			f.pipe.ListRunsFunc = func(_ context.Context, _ client.ListRunsParams) ([]runs.Run, error) {
				return nil, domain.Error(domain.ErrUpstream, "down")
			}
		}},
		{"graph report", func(f *fixture) {
			f.graph.ReportFunc = func(_ context.Context) (knowgraph.Overview, error) {
				return knowgraph.Overview{}, domain.Error(domain.ErrUpstream, "down")
			}
		}},
		{"schedule", func(f *fixture) {
			f.settings.ScheduleFunc = func(_ context.Context, _ flows.Name) (string, error) {
				return "", domain.Error(domain.ErrUpstream, "down")
			}
		}},
		{"params", func(f *fixture) {
			f.settings.ParamsFunc = func(_ context.Context) ([]synthsettings.Param, error) {
				return nil, domain.Error(domain.ErrUpstream, "down")
			}
		}},
		{"sync status", func(f *fixture) {
			f.sync.MachinesFunc = func(_ context.Context, _ synclist.Rules) ([]syncstatus.Machine, error) {
				return nil, domain.Error(domain.ErrUpstream, "down")
			}
		}},
		{"graph view", func(f *fixture) {
			f.graph.ViewFunc = func(_ context.Context, _ knowgraph.Filter) (knowgraph.Graph, error) {
				return knowgraph.Graph{}, domain.Error(domain.ErrUpstream, "down")
			}
		}},
		{"changes", func(f *fixture) {
			f.pipe.ListChangesFunc = func(_ context.Context, _ client.ListChangesParams) ([]changes.Change, error) {
				return nil, domain.Error(domain.ErrUpstream, "down")
			}
		}},
	}
	for _, tc := range failures {
		t.Run(tc.name+" error fails the build", func(t *testing.T) {
			f := newFixture(t)
			tc.sabotage(f)

			_, err := f.service().Build(t.Context(), testNow)

			assert.ErrorIs(t, err, domain.ErrUpstream)
		})
	}

	t.Run("missing work dir is not found", func(t *testing.T) {
		f := newFixture(t)
		f.workDir = filepath.Join(f.workDir, "none")

		_, err := f.service().Build(t.Context(), testNow)

		assert.ErrorIs(t, err, domain.ErrNotFound)
	})

	t.Run("broken held list fails the build", func(t *testing.T) {
		f := newFixture(t)
		require.NoError(t, os.MkdirAll(filepath.Join(f.reposDir, "clients", "alpha-pc.git"), 0o750))

		_, err := f.service().Build(t.Context(), testNow)

		assert.Error(t, err)
	})
}
