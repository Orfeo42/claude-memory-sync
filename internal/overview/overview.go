package overview

import (
	"cmp"
	"context"
	"errors"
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
	"claude-memory-sync/internal/habits"
	"claude-memory-sync/internal/intake"
	"claude-memory-sync/internal/knowgraph"
	"claude-memory-sync/internal/pipeline"
	"claude-memory-sync/internal/pipeline/client"
	"claude-memory-sync/internal/runs"
	"claude-memory-sync/internal/synclist"
	"claude-memory-sync/internal/syncstatus"
	"claude-memory-sync/internal/synthsettings"
	"claude-memory-sync/internal/workrepo"
)

const (
	runHistoryLimit  = 2
	pendingLimit     = 500
	latestChangesMax = 10
)

type HeldFile struct {
	Machine string `json:"machine"`
	Path    string `json:"path"`
	Reason  string `json:"reason"`
}

type Attention struct {
	PendingProposals        int        `json:"pending_proposals"`
	PendingHabitSuggestions int        `json:"pending_habit_suggestions"`
	FailedRuns              []runs.Run `json:"failed_runs"`
	HeldFiles               []HeldFile `json:"held_files"`
	MachinesWithoutToken    []string   `json:"machines_without_token"`
	BrokenLinks             int        `json:"broken_links"`
	Total                   int        `json:"total"`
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
	ListHabitSuggestions(ctx context.Context, status habits.SuggestionStatus) ([]habits.Suggestion, error)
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

type flowSummary struct {
	views  []Flow
	failed []runs.Run
}

type machineSummary struct {
	views        []MachineState
	held         []HeldFile
	withoutToken []string
}

type storeSummary struct {
	totals      Store
	brokenLinks int
}

func (s Service) Build(ctx context.Context, now time.Time) (Overview, error) {
	status := pipeline.StatusPending
	pending, err := s.Pipeline.List(ctx, client.ListParams{Status: &status, Limit: pendingLimit})
	if err != nil {
		return Overview{}, domain.WrapError(err, slog.String("section", "proposals"))
	}
	suggestions, err := s.Pipeline.ListHabitSuggestions(ctx, habits.SuggestionPending)
	if err != nil {
		return Overview{}, domain.WrapError(err, slog.String("section", "habit_suggestions"))
	}
	flowState, err := s.flowSummary(ctx, now)
	if err != nil {
		return Overview{}, domain.WrapError(err, slog.String("section", "flows"))
	}
	machineState, err := s.machineSummary(ctx)
	if err != nil {
		return Overview{}, domain.WrapError(err, slog.String("section", "machines"))
	}
	store, err := s.storeSummary(ctx, now)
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

	attention := Attention{
		PendingProposals:        len(pending),
		PendingHabitSuggestions: len(suggestions),
		FailedRuns:              flowState.failed,
		HeldFiles:               machineState.held,
		MachinesWithoutToken:    machineState.withoutToken,
		BrokenLinks:             store.brokenLinks,
	}
	attention.Total = attention.PendingProposals + attention.PendingHabitSuggestions + len(attention.FailedRuns) +
		len(attention.HeldFiles) + len(attention.MachinesWithoutToken) + attention.BrokenLinks

	return Overview{
		GeneratedAt:   now,
		Attention:     attention,
		Flows:         flowState.views,
		Machines:      machineState.views,
		Store:         store.totals,
		LatestChanges: latest,
	}, nil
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

func (s Service) flowSummary(ctx context.Context, now time.Time) (flowSummary, error) {
	summary := flowSummary{views: []Flow{}, failed: []runs.Run{}}
	for _, name := range flows.Names() {
		flowAttr := slog.String("flow", string(name))
		spec, err := s.Settings.Schedule(ctx, name)
		if err != nil {
			return flowSummary{}, domain.WrapError(err, flowAttr)
		}
		next, err := synthsettings.NextRun(spec, now)
		if err != nil {
			return flowSummary{}, domain.WrapError(err, flowAttr)
		}
		recent, err := s.Pipeline.ListRuns(ctx, client.ListRunsParams{Flow: string(name), Limit: runHistoryLimit})
		if err != nil {
			return flowSummary{}, domain.WrapError(err, flowAttr)
		}

		view := Flow{Name: string(name), Running: s.Flows.Running(name)}
		if len(recent) > 0 {
			view.LastRun = &recent[0]
		}
		if !next.IsZero() {
			view.NextRun = &next
		}
		summary.views = append(summary.views, view)

		finished := slices.IndexFunc(recent, func(run runs.Run) bool { return run.Status != runs.StatusRunning })
		if finished >= 0 && recent[finished].Status != runs.StatusSucceeded {
			summary.failed = append(summary.failed, recent[finished])
		}
	}
	slices.SortStableFunc(summary.failed, func(a, b runs.Run) int { return b.StartedAt.Compare(a.StartedAt) })
	return summary, nil
}

func (s Service) machineSummary(ctx context.Context) (machineSummary, error) {
	params, err := s.Settings.Params(ctx)
	if err != nil {
		return machineSummary{}, domain.WrapError(err)
	}
	listed, err := s.Sync.Machines(ctx, synthsettings.SyncRules(params))
	if err != nil {
		return machineSummary{}, domain.WrapError(err)
	}
	held, err := s.heldFiles(ctx)
	if err != nil {
		return machineSummary{}, domain.WrapError(err)
	}

	heldCount := map[string]int{}
	for _, file := range held {
		heldCount[file.Machine]++
	}
	summary := machineSummary{views: make([]MachineState, 0, len(listed)), held: held, withoutToken: []string{}}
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
		summary.views = append(summary.views, view)
		if machine.Access == nil {
			summary.withoutToken = append(summary.withoutToken, machine.ID)
		}
	}
	slices.SortFunc(summary.views, func(a, b MachineState) int { return strings.Compare(a.Name, b.Name) })
	slices.Sort(summary.withoutToken)
	return summary, nil
}

func (s Service) hasStore(ctx context.Context) (bool, error) {
	cloned, err := workrepo.HasClone(s.WorkDir)
	if err != nil || !cloned {
		return false, err
	}
	commit, err := gitutil.RunOutput(ctx, s.WorkDir, "rev-list", "--max-count=1", "--all")
	if err != nil {
		return false, domain.Error(err, "read work clone commits failed", slog.String("work_dir", s.WorkDir))
	}
	return commit != "", nil
}

func (s Service) storeSummary(ctx context.Context, now time.Time) (storeSummary, error) {
	filled, err := s.hasStore(ctx)
	if err != nil {
		return storeSummary{}, domain.WrapError(err)
	}
	if !filled {
		return storeSummary{}, nil
	}
	graph, err := s.Graph.View(ctx, knowgraph.Filter{})
	if errors.Is(err, domain.ErrNotFound) {
		attrs := append(domain.ErrorAttrs(err), slog.String("work_dir", s.WorkDir), slog.String("cause", err.Error()))
		return storeSummary{}, domain.Error(domain.ErrInternal, "read knowledge graph of the work clone failed", attrs...)
	}
	if err != nil {
		return storeSummary{}, domain.WrapError(err)
	}
	report, err := footprint.Build(s.WorkDir, now)
	if err != nil {
		return storeSummary{}, domain.WrapError(err)
	}

	totals := Store{AlwaysLoadedBytes: report.Global.InstructionsBytes + report.Global.RulesUnconditionalBytes}
	projects := map[string]bool{}
	for _, node := range graph.Nodes {
		if node.Kind == knowgraph.KindTopic {
			totals.Topics++
			continue
		}
		if node.Kind == knowgraph.KindProject {
			continue
		}
		totals.Files++
		totals.Bytes += node.Bytes
		if node.Project != "" {
			projects[node.Project] = true
		}
	}
	totals.Projects = len(projects)
	return storeSummary{totals: totals, brokenLinks: len(graph.BrokenLinks)}, nil
}
