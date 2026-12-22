package overview

import (
	"cmp"
	"context"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"claude-memory-sync/internal/changes"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/flows"
	"claude-memory-sync/internal/footprint"
	"claude-memory-sync/internal/gitutil"
	"claude-memory-sync/internal/intake"
	"claude-memory-sync/internal/knowgraph"
	"claude-memory-sync/internal/pipeline"
	"claude-memory-sync/internal/pipeline/client"
	"claude-memory-sync/internal/runs"
	"claude-memory-sync/internal/synclist"
	"claude-memory-sync/internal/syncstatus"
	"claude-memory-sync/internal/synthsettings"
)

const (
	failedRunWindow  = 24 * time.Hour
	failedRunLimit   = 200
	pendingLimit     = 500
	latestChangesMax = 10
)

type HeldFile struct {
	Machine string `json:"machine"`
	Path    string `json:"path"`
	Reason  string `json:"reason"`
}

type Attention struct {
	PendingProposals     int        `json:"pending_proposals"`
	FailedRuns           []runs.Run `json:"failed_runs"`
	HeldFiles            []HeldFile `json:"held_files"`
	MachinesWithoutToken []string   `json:"machines_without_token"`
	BrokenLinks          int        `json:"broken_links"`
	Total                int        `json:"total"`
}

type Flow struct {
	Name    string     `json:"name"`
	Running bool       `json:"running"`
	LastRun *runs.Run  `json:"last_run"`
	NextRun *time.Time `json:"next_run"`
}

type MachineState struct {
	Name        string     `json:"name"`
	LastPush    *time.Time `json:"last_push"`
	Conflict    string     `json:"conflict"`
	ActiveToken bool       `json:"active_token"`
	HeldFiles   int        `json:"held_files"`
}

type Store struct {
	Files             int `json:"files"`
	Topics            int `json:"topics"`
	Projects          int `json:"projects"`
	Bytes             int `json:"bytes"`
	AlwaysLoadedBytes int `json:"always_loaded_bytes"`
}

type Overview struct {
	GeneratedAt   time.Time        `json:"generated_at"`
	Attention     Attention        `json:"attention"`
	Flows         []Flow           `json:"flows"`
	Machines      []MachineState   `json:"machines"`
	Store         Store            `json:"store"`
	LatestChanges []changes.Change `json:"latest_changes"`
}

//go:generate go tool moq -out overview_mock.go . Pipeline:MockPipeline Settings:MockSettings FlowState:MockFlowState Graph:MockGraph SyncStatus:MockSyncStatus

type Pipeline interface {
	List(ctx context.Context, params client.ListParams) ([]pipeline.Proposal, error)
	ListRuns(ctx context.Context, params client.ListRunsParams) ([]runs.Run, error)
	ListChanges(ctx context.Context, params client.ListChangesParams) ([]changes.Change, error)
}

type Settings interface {
	Params(ctx context.Context) ([]synthsettings.Param, error)
	Schedule(ctx context.Context, flow flows.Name) (string, error)
}

type FlowState interface {
	Running(flow flows.Name) bool
}

type Graph interface {
	View(ctx context.Context, filter knowgraph.Filter) (knowgraph.Graph, error)
	Report(ctx context.Context) (knowgraph.Overview, error)
}

type SyncStatus interface {
	Machines(ctx context.Context, rules synclist.Rules) ([]syncstatus.Machine, error)
}

type Service struct {
	Pipeline Pipeline
	Settings Settings
	Flows    FlowState
	Graph    Graph
	Sync     SyncStatus
	WorkDir  string
	ReposDir string
}

func (s Service) Build(ctx context.Context, now time.Time) (Overview, error) {
	attention, err := s.attention(ctx, now)
	if err != nil {
		return Overview{}, domain.WrapError(err, slog.String("section", "attention"))
	}
	flowViews, err := s.flowViews(ctx, now)
	if err != nil {
		return Overview{}, domain.WrapError(err, slog.String("section", "flows"))
	}
	machines, err := s.machines(ctx, attention.HeldFiles)
	if err != nil {
		return Overview{}, domain.WrapError(err, slog.String("section", "machines"))
	}
	for _, machine := range machines {
		if !machine.ActiveToken {
			attention.MachinesWithoutToken = append(attention.MachinesWithoutToken, machine.Name)
		}
	}
	attention.Total = attention.PendingProposals + len(attention.FailedRuns) + len(attention.HeldFiles) +
		len(attention.MachinesWithoutToken) + attention.BrokenLinks

	store, err := s.store(ctx, now)
	if err != nil {
		return Overview{}, domain.WrapError(err, slog.String("section", "store"))
	}
	latest, err := s.Pipeline.ListChanges(ctx, client.ListChangesParams{Limit: latestChangesMax})
	if err != nil {
		return Overview{}, domain.WrapError(err, slog.String("section", "latest_changes"))
	}
	if latest == nil {
		latest = []changes.Change{}
	}

	return Overview{
		GeneratedAt:   now,
		Attention:     attention,
		Flows:         flowViews,
		Machines:      machines,
		Store:         store,
		LatestChanges: latest,
	}, nil
}

func (s Service) attention(ctx context.Context, now time.Time) (Attention, error) {
	status := pipeline.StatusPending
	pending, err := s.Pipeline.List(ctx, client.ListParams{Status: &status, Limit: pendingLimit})
	if err != nil {
		return Attention{}, domain.WrapError(err)
	}
	failed, err := s.failedRuns(ctx, now)
	if err != nil {
		return Attention{}, domain.WrapError(err)
	}
	held, err := s.heldFiles(ctx)
	if err != nil {
		return Attention{}, domain.WrapError(err)
	}
	report, err := s.Graph.Report(ctx)
	if err != nil {
		return Attention{}, domain.WrapError(err)
	}
	return Attention{
		PendingProposals:     len(pending),
		FailedRuns:           failed,
		HeldFiles:            held,
		MachinesWithoutToken: []string{},
		BrokenLinks:          report.Counts.BrokenLinks,
	}, nil
}

func (s Service) failedRuns(ctx context.Context, now time.Time) ([]runs.Run, error) {
	since := now.Add(-failedRunWindow)
	failed := []runs.Run{}
	for _, status := range []runs.Status{runs.StatusFailed, runs.StatusPartial, runs.StatusInterrupted} {
		listed, err := s.Pipeline.ListRuns(ctx, client.ListRunsParams{Status: &status, Limit: failedRunLimit})
		if err != nil {
			return nil, domain.WrapError(err, slog.String("status", string(status)))
		}
		for _, run := range listed {
			if !run.StartedAt.Before(since) {
				failed = append(failed, run)
			}
		}
	}
	slices.SortStableFunc(failed, func(a, b runs.Run) int { return b.StartedAt.Compare(a.StartedAt) })
	return failed, nil
}

func (s Service) heldFiles(ctx context.Context) ([]HeldFile, error) {
	dirs, err := gitutil.ClientRepoDirs(s.ReposDir)
	if err != nil {
		return nil, domain.WrapError(err)
	}
	held := []HeldFile{}
	for _, dir := range dirs {
		machine := strings.TrimSuffix(dir, ".git")
		list, err := intake.ReadHeld(ctx, filepath.Join(s.ReposDir, "clients", dir))
		if err != nil {
			return nil, domain.WrapError(err, slog.String("client", machine))
		}
		for _, file := range list.Files {
			held = append(held, HeldFile{Machine: machine, Path: file.Path, Reason: file.Reason})
		}
	}
	slices.SortFunc(held, func(a, b HeldFile) int {
		return cmp.Or(strings.Compare(a.Machine, b.Machine), strings.Compare(a.Path, b.Path))
	})
	return held, nil
}

func (s Service) flowViews(ctx context.Context, now time.Time) ([]Flow, error) {
	views := []Flow{}
	for _, name := range flows.Names() {
		flowAttr := slog.String("flow", string(name))
		spec, err := s.Settings.Schedule(ctx, name)
		if err != nil {
			return nil, domain.WrapError(err, flowAttr)
		}
		next, err := synthsettings.NextRun(spec, now)
		if err != nil {
			return nil, domain.WrapError(err, flowAttr)
		}
		last, err := s.Pipeline.ListRuns(ctx, client.ListRunsParams{Flow: string(name), Limit: 1})
		if err != nil {
			return nil, domain.WrapError(err, flowAttr)
		}

		view := Flow{Name: string(name), Running: s.Flows.Running(name)}
		if len(last) > 0 {
			view.LastRun = &last[0]
		}
		if !next.IsZero() {
			view.NextRun = &next
		}
		views = append(views, view)
	}
	return views, nil
}

func (s Service) machines(ctx context.Context, held []HeldFile) ([]MachineState, error) {
	params, err := s.Settings.Params(ctx)
	if err != nil {
		return nil, domain.WrapError(err)
	}
	listed, err := s.Sync.Machines(ctx, synthsettings.SyncRules(params))
	if err != nil {
		return nil, domain.WrapError(err)
	}

	heldCount := map[string]int{}
	for _, file := range held {
		heldCount[file.Machine]++
	}
	views := make([]MachineState, 0, len(listed))
	for _, machine := range listed {
		view := MachineState{
			Name:        machine.ID,
			LastPush:    machine.LastPush,
			ActiveToken: machine.Access != nil && machine.Access.RevokedAt == nil,
			HeldFiles:   heldCount[machine.ID],
		}
		if machine.Lists != nil {
			view.Conflict = machine.Lists.Conflict
		}
		views = append(views, view)
	}
	slices.SortFunc(views, func(a, b MachineState) int { return strings.Compare(a.Name, b.Name) })
	return views, nil
}

func (s Service) store(ctx context.Context, now time.Time) (Store, error) {
	graph, err := s.Graph.View(ctx, knowgraph.Filter{})
	if err != nil {
		return Store{}, domain.WrapError(err)
	}
	report, err := footprint.Build(s.WorkDir, now)
	if err != nil {
		return Store{}, domain.WrapError(err)
	}

	store := Store{AlwaysLoadedBytes: report.Global.InstructionsBytes + report.Global.RulesUnconditionalBytes}
	projects := map[string]bool{}
	for _, node := range graph.Nodes {
		if node.Kind == knowgraph.KindTopic {
			store.Topics++
			continue
		}
		if node.Kind == knowgraph.KindProject {
			continue
		}
		store.Files++
		store.Bytes += node.Bytes
		if node.Project != "" {
			projects[node.Project] = true
		}
	}
	store.Projects = len(projects)
	return store, nil
}
