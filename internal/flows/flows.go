package flows

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
	"time"

	"claude-memory-sync/internal/changes"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/extractstore"
	"claude-memory-sync/internal/habits"
	"claude-memory-sync/internal/knowgraph"
	"claude-memory-sync/internal/lessons"
	"claude-memory-sync/internal/llm"
	"claude-memory-sync/internal/machinestore"
	"claude-memory-sync/internal/notify"
	"claude-memory-sync/internal/pipeline"
	"claude-memory-sync/internal/pipeline/client"
	"claude-memory-sync/internal/proposalapply"
	"claude-memory-sync/internal/runs"
	"claude-memory-sync/internal/storelinks"
	"claude-memory-sync/internal/workrepo"
)

type Name string

const (
	Intake        Name = "intake"
	ProposalApply Name = "proposal-apply"
	Dream         Name = "dream"
	Lessons       Name = "lessons"
	Habits        Name = "habits"
	HabitsReview  Name = "habits-review"
)

const (
	ParamSynthModel    = "synth_model"
	ParamFidelityModel = "fidelity_model"
	ParamNotifyURL     = "notify_url"

	ParamDreamArchiveMaxPercent = "dream_archive_max_percent"
	ParamSkillReviewDays        = "skill_review_days"
	ParamSyncInclude            = "sync_include"
	ParamSyncExclude            = "sync_exclude"
	ParamLessonsModel           = "lessons_model"
	ParamLessonsMaxCalls        = "lessons_max_calls"
	ParamHabitsMarkModel        = "habits_mark_model"
	ParamHabitsSortModel        = "habits_sort_model"
	ParamHabitsMaxCalls         = "habits_max_calls"
	ParamHabitsReviewModel      = "habits_review_model"

	SkillReviewDaysTitle = "Days between skill reviews"

	maxOutputTail = 8000
)

func Names() []Name {
	return []Name{Intake, Lessons, Habits, HabitsReview, Dream, ProposalApply}
}

func ParseName(raw string) (Name, error) {
	for _, n := range Names() {
		if string(n) == raw {
			return n, nil
		}
	}
	return "", domain.Error(domain.ErrValidation, "unknown flow", slog.String("flow", raw))
}

//go:generate go tool moq -out flows_mock.go . LLM:MockLLM Recorder:MockRecorder Settings:MockSettings Pipeline:MockPipeline Notifier:MockNotifier Graph:MockGraph Sessions:MockSessions LessonsProgress:MockLessonsProgress HabitStore:MockHabitStore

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

type Sessions interface {
	lessons.Source
	Deleted(key extractstore.Key) (bool, error)
	DeletedKeys(ctx context.Context) ([]extractstore.Key, error)
}

type LessonsProgress interface {
	Load() (map[string]time.Time, error)
	Advance(read map[string]time.Time) error
}

type HabitStore interface {
	ListHabits(ctx context.Context) ([]habits.Habit, error)
	AddCases(ctx context.Context, cases []habits.NewCase) (int, error)
	StoreSessionDays(ctx context.Context, days []habits.SessionDay) (int, error)
	DeleteSessionData(ctx context.Context, scopes []habits.SessionScope) (int, error)
	HabitReviewState(ctx context.Context) (habits.ReviewState, error)
	AddHabitReview(ctx context.Context, review habits.Review) ([]habits.Suggestion, error)
	ListHabitSuggestions(ctx context.Context, status habits.SuggestionStatus) ([]habits.Suggestion, error)
	ListCases(ctx context.Context, filter habits.CaseFilter) ([]habits.Case, error)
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
	Sessions Sessions
	Progress LessonsProgress

	Habits         HabitStore
	HabitsProgress LessonsProgress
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
	counter := &workrepo.CommitCounter{}
	flowErr := body(workrepo.WithCommitCounter(ctx, counter), x)
	if commits := counter.Count(); commits > 0 {
		x.count("commits", commits)
	}
	if err := r.finish(ctx, x, flowErr); err != nil {
		return runID, err
	}
	return runID, domain.WrapError(flowErr, slog.String("flow", string(flow)), slog.String("run_id", runID))
}

func (r *Runner) body(flow Name) (func(context.Context, *run) error, error) {
	switch flow {
	case Intake:
		return r.intake, nil
	case ProposalApply:
		return r.proposalApply, nil
	case Dream:
		return r.dream, nil
	case Lessons:
		return r.lessons, nil
	case Habits:
		return r.habits, nil
	case HabitsReview:
		return r.habitsReview, nil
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

	if status != runs.StatusSucceeded || x.flow == Dream || len(x.suggestions) > 0 {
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

	proposals   []notify.Proposal
	suggestions []notify.Suggestion
	replaced    []storelinks.Replacement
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
		report := "#/activity/" + x.id
		if len(x.suggestions) > 0 {
			report = "#/inbox"
		}
		err = x.runner.deps.Notifier.Send(ctx, target, notify.Event{
			Event:       "run_finished",
			Flow:        string(x.flow),
			RunID:       x.id,
			Status:      string(status),
			Error:       errText,
			Summary:     x.summary,
			ReportPath:  report,
			Proposals:   x.proposals,
			Suggestions: x.suggestions,
		})
	}

	result := StepResult{Step: stepNotify, Status: runs.StepSucceeded, StartedAt: started, FinishedAt: time.Now()}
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
	return x.askSchema(ctx, promptName, modelParam, input, "")
}

func (x *run) askSchema(ctx context.Context, promptName, modelParam, input, schema string) (string, error) {
	prompt, err := x.runner.deps.Settings.Prompt(ctx, promptName)
	if err != nil {
		return "", domain.WrapError(err, slog.String("prompt", promptName))
	}
	model, err := x.runner.deps.Settings.Param(ctx, modelParam)
	if err != nil {
		return "", domain.WrapError(err, slog.String("param", modelParam))
	}
	return x.runner.deps.LLM.Run(ctx, llm.Request{Model: model, Prompt: prompt + "\n\n" + input, Schema: schema})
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
