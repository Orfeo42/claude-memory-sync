package flows

import (
	"context"
	"encoding/json"
	"log/slog"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"claude-memory-sync/internal/changes"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitutil"
	"claude-memory-sync/internal/knowgraph"
	"claude-memory-sync/internal/llm"
	"claude-memory-sync/internal/machinestore"
	"claude-memory-sync/internal/notify"
	"claude-memory-sync/internal/pipeline"
	"claude-memory-sync/internal/pipeline/client"
	"claude-memory-sync/internal/proposalapply"
	"claude-memory-sync/internal/runs"
)

type Name string

const (
	Intake        Name = "intake"
	ProposalApply Name = "proposal-apply"
	Dream         Name = "dream"
)

const (
	ParamSynthModel    = "synth_model"
	ParamFidelityModel = "fidelity_model"
	ParamNotifyURL     = "notify_url"

	ParamDreamArchiveMaxPercent = "dream_archive_max_percent"
	ParamSkillReviewDays        = "skill_review_days"
	ParamKnowledgePages         = "knowledge_pages"
	ParamSyncInclude            = "sync_include"
	ParamSyncExclude            = "sync_exclude"

	maxOutputTail = 8000

	storeRepoName = "canonical.git"
	storeMainRef  = "refs/heads/main"
)

func Names() []Name {
	return []Name{Intake, Dream, ProposalApply}
}

func ParseName(raw string) (Name, error) {
	for _, n := range Names() {
		if string(n) == raw {
			return n, nil
		}
	}
	return "", domain.Error(domain.ErrValidation, "unknown flow", slog.String("flow", raw))
}

//go:generate go tool moq -out flows_mock.go . LLM:MockLLM Recorder:MockRecorder Settings:MockSettings Pipeline:MockPipeline Notifier:MockNotifier Graph:MockGraph

type LLM interface {
	Run(ctx context.Context, req llm.Request) (string, error)
}

type StepResult struct {
	Step       string
	Status     runs.StepStatus
	StartedAt  time.Time
	FinishedAt time.Time
	Error      *string
	OutputTail *string
}

type Recorder interface {
	Start(ctx context.Context, flow Name, trigger runs.Trigger) (string, error)
	Step(ctx context.Context, runID string, step StepResult) error
	Finish(ctx context.Context, runID string, status runs.Status, errText *string, summary json.RawMessage) error
}

type Settings interface {
	Prompt(ctx context.Context, name string) (string, error)
	Param(ctx context.Context, key string) (string, error)
}

type Pipeline interface {
	proposalapply.Pipeline
	CreateChange(ctx context.Context, req client.CreateChangeRequest) (changes.Change, error)
	List(ctx context.Context, params client.ListParams) ([]pipeline.Proposal, error)
}

type Graph interface {
	View(ctx context.Context, filter knowgraph.Filter) (knowgraph.Graph, error)
	ForgetCandidates(ctx context.Context) ([]knowgraph.Node, error)
}

type Notifier interface {
	Send(ctx context.Context, url string, ev notify.Event) error
}

type Config struct {
	ReposDir  string
	WorkDir   string
	Lock      string
	Worker    string
	Converter machinestore.Converter
}

type Deps struct {
	LLM      LLM
	Recorder Recorder
	Settings Settings
	Pipeline Pipeline
	Notifier Notifier
	Graph    Graph
}

type Runner struct {
	cfg     Config
	deps    Deps
	mu      sync.Mutex
	running map[Name]bool
}

func New(cfg Config, deps Deps) *Runner {
	return &Runner{cfg: cfg, deps: deps, running: make(map[Name]bool)}
}

func (r *Runner) Running(flow Name) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running[flow]
}

func (r *Runner) Run(ctx context.Context, flow Name, trigger runs.Trigger) (string, error) {
	body, err := r.body(flow)
	if err != nil {
		return "", err
	}
	if !r.acquire(flow) {
		return "", domain.Error(domain.ErrConflict, "flow already running", slog.String("flow", string(flow)))
	}
	defer r.release(flow)

	runID, err := r.deps.Recorder.Start(ctx, flow, trigger)
	if err != nil {
		return "", domain.WrapError(err, slog.String("flow", string(flow)))
	}

	x := &run{runner: r, flow: flow, id: runID, summary: map[string]int{}}
	measureCtx := context.WithoutCancel(ctx)
	before, measureErr := r.storeHead(measureCtx)
	flowErr := body(ctx, x)
	if measureErr == nil {
		measureErr = r.countStoreCommits(measureCtx, x, before)
	}
	if measureErr != nil {
		domain.LogWarn(ctx, "count store commits failed", domain.WrapError(measureErr, slog.String("flow", string(flow)), slog.String("run_id", runID)))
	}
	if err := r.finish(ctx, x, flowErr); err != nil {
		return runID, err
	}
	return runID, domain.WrapError(flowErr, slog.String("flow", string(flow)), slog.String("run_id", runID))
}

func (r *Runner) storeHead(ctx context.Context) (string, error) {
	return gitutil.RunOutput(ctx, filepath.Join(r.cfg.ReposDir, storeRepoName), "for-each-ref", "--format=%(objectname)", storeMainRef)
}

func (r *Runner) countStoreCommits(ctx context.Context, x *run, before string) error {
	after, err := r.storeHead(ctx)
	if err != nil || after == before {
		return err
	}
	added := after
	if before != "" {
		added = before + ".." + after
	}
	counted, err := gitutil.RunOutput(ctx, filepath.Join(r.cfg.ReposDir, storeRepoName), "rev-list", "--count", added)
	if err != nil {
		return domain.Error(err, "count new store commits failed")
	}
	commits, err := strconv.Atoi(counted)
	if err != nil {
		return domain.Error(err, "parse new store commit count failed", slog.String("count", counted))
	}
	if commits > 0 {
		x.count("commits", commits)
	}
	return nil
}

func (r *Runner) body(flow Name) (func(context.Context, *run) error, error) {
	switch flow {
	case Intake:
		return r.intake, nil
	case ProposalApply:
		return r.proposalApply, nil
	case Dream:
		return r.dream, nil
	}
	return nil, domain.Error(domain.ErrValidation, "unknown flow", slog.String("flow", string(flow)))
}

func (r *Runner) acquire(flow Name) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.running[flow] {
		return false
	}
	r.running[flow] = true
	return true
}

func (r *Runner) release(flow Name) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.running, flow)
}

func (r *Runner) finish(ctx context.Context, x *run, flowErr error) error {
	status := runs.StatusSucceeded
	var errText *string
	switch {
	case flowErr != nil:
		status = runs.StatusFailed
		msg := domain.UserMessage(flowErr)
		errText = &msg
	case x.failed > 0:
		status = runs.StatusPartial
	}

	if status != runs.StatusSucceeded || x.flow == Dream {
		x.notifyFinished(ctx, status, errText)
	}

	summary, err := json.Marshal(x.summary)
	if err != nil {
		return domain.Error(err, "encode run summary failed")
	}

	if err := r.deps.Recorder.Finish(ctx, x.id, status, errText, summary); err != nil {
		return domain.WrapError(err, slog.String("run_id", x.id))
	}
	return nil
}

type run struct {
	runner  *Runner
	flow    Name
	id      string
	failed  int
	summary map[string]int

	proposals []notify.Proposal
}

func (x *run) count(key string, n int) {
	x.summary[key] += n
}

func (x *run) step(ctx context.Context, name string, fn func(context.Context) (string, error)) error {
	started := time.Now()
	output, err := fn(ctx)
	result := StepResult{Step: name, Status: runs.StepSucceeded, StartedAt: started, FinishedAt: time.Now(), OutputTail: tail(output)}
	if err != nil {
		x.failed++
		result.Status = runs.StepFailed
		msg := domain.UserMessage(err)
		result.Error = &msg
	}
	if recErr := x.runner.deps.Recorder.Step(ctx, x.id, result); recErr != nil {
		return domain.WrapError(recErr, slog.String("step", name))
	}
	return err
}

func (x *run) mark(ctx context.Context, name, reason string) error {
	now := time.Now()
	result := StepResult{Step: name, Status: runs.StepSkipped, StartedAt: now, FinishedAt: now, OutputTail: tail(reason)}
	if err := x.runner.deps.Recorder.Step(ctx, x.id, result); err != nil {
		return domain.WrapError(err, slog.String("step", name))
	}
	return nil
}

func (x *run) notifyFinished(ctx context.Context, status runs.Status, errText *string) {
	ctx = context.WithoutCancel(ctx)
	started := time.Now()
	target, err := x.runner.deps.Settings.Param(ctx, ParamNotifyURL)
	if err == nil && target == "" {
		return
	}
	if err == nil {
		err = x.runner.deps.Notifier.Send(ctx, target, notify.Event{
			Event:      "run_finished",
			Flow:       string(x.flow),
			RunID:      x.id,
			Status:     string(status),
			Error:      errText,
			Summary:    x.summary,
			ReportPath: "#/activity/" + x.id,
			Proposals:  x.proposals,
		})
	}

	result := StepResult{Step: "notify", Status: runs.StepSucceeded, StartedAt: started, FinishedAt: time.Now()}
	if err != nil {
		x.count("notify_failed", 1)
		result.Status = runs.StepFailed
		msg := domain.UserMessage(err)
		result.Error = &msg
	}
	if recErr := x.runner.deps.Recorder.Step(ctx, x.id, result); recErr != nil {
		domain.LogWarn(ctx, "record notify step failed", domain.WrapError(recErr, slog.String("run_id", x.id)))
	}
}

func (x *run) ask(ctx context.Context, promptName, modelParam, input string) (string, error) {
	prompt, err := x.runner.deps.Settings.Prompt(ctx, promptName)
	if err != nil {
		return "", domain.WrapError(err, slog.String("prompt", promptName))
	}
	model, err := x.runner.deps.Settings.Param(ctx, modelParam)
	if err != nil {
		return "", domain.WrapError(err, slog.String("param", modelParam))
	}
	return x.runner.deps.LLM.Run(ctx, llm.Request{Model: model, Prompt: prompt + "\n\n" + input})
}

func tail(output string) *string {
	output = strings.TrimSpace(output)
	if output == "" {
		return nil
	}
	if len(output) > maxOutputTail {
		output = strings.ToValidUTF8(output[len(output)-maxOutputTail:], "")
	}
	return &output
}
