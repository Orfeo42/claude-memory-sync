package flowcheck

import (
	"context"
	"encoding/json"
	"log/slog"
	"strconv"

	"claude-memory-sync/internal/changes"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/extractstore"
	"claude-memory-sync/internal/flows"
	"claude-memory-sync/internal/llm"
	"claude-memory-sync/internal/notify"
	"claude-memory-sync/internal/pipeline"
	"claude-memory-sync/internal/pipeline/client"
	"claude-memory-sync/internal/runs"
	"claude-memory-sync/internal/sessionextract"
	"claude-memory-sync/internal/settings"
)

const (
	machineName = "flowcheck"
	runIDPrefix = "flowcheck-"
)

type settingsStore struct {
	values map[string]string
}

func (s *settingsStore) ListSettings(context.Context) ([]settings.Setting, error) {
	return nil, domain.Error(domain.ErrInternal, "flowcheck has no settings list")
}

func (s *settingsStore) GetSetting(_ context.Context, key string) (settings.Setting, error) {
	value, ok := s.values[key]
	if !ok {
		return settings.Setting{}, domain.Error(domain.ErrNotFound, "setting not found", slog.String("key", key))
	}
	return settings.Setting{Key: key, Value: &value, Set: true}, nil
}

func (s *settingsStore) PutSetting(_ context.Context, key string, req client.PutSettingRequest) (settings.Setting, error) {
	s.values[key] = req.Value
	return settings.Setting{Key: key, Value: &req.Value, Set: true}, nil
}

func (s *settingsStore) DeleteSetting(context.Context, string, string) error {
	return domain.Error(domain.ErrInternal, "flowcheck does not delete settings")
}

func (s *settingsStore) SettingHistory(context.Context, string, int) ([]settings.Version, error) {
	return nil, domain.Error(domain.ErrInternal, "flowcheck has no settings history")
}

type memoryPipeline struct {
	proposals []pipeline.Proposal
}

func (p *memoryPipeline) Create(_ context.Context, req client.CreateRequest) (pipeline.Proposal, error) {
	proposal := pipeline.Proposal{
		Reason: req.Reason,
		Status: pipeline.StatusPending,
		Files:  req.Files,
	}
	p.proposals = append(p.proposals, proposal)
	return proposal, nil
}

func (p *memoryPipeline) created() []Proposal {
	created := make([]Proposal, 0, len(p.proposals))
	for _, proposal := range p.proposals {
		targets := make([]string, 0, len(proposal.Files))
		for _, file := range proposal.Files {
			targets = append(targets, file.TargetPath)
		}
		created = append(created, Proposal{Reason: proposal.Reason, Targets: targets})
	}
	return created
}

func (p *memoryPipeline) List(_ context.Context, params client.ListParams) ([]pipeline.Proposal, error) {
	found := []pipeline.Proposal{}
	for _, proposal := range p.proposals {
		if params.Status == nil || proposal.Status == *params.Status {
			found = append(found, proposal)
		}
	}
	return found, nil
}

func (p *memoryPipeline) CreateChange(context.Context, client.CreateChangeRequest) (changes.Change, error) {
	return changes.Change{}, nil
}

func (p *memoryPipeline) Claim(context.Context, string, int) (pipeline.Proposal, error) {
	return pipeline.Proposal{}, domain.Error(domain.ErrInternal, "flowcheck does not claim proposals")
}

func (p *memoryPipeline) MarkApplied(context.Context, string, string, string) (pipeline.Proposal, error) {
	return pipeline.Proposal{}, domain.Error(domain.ErrInternal, "flowcheck does not apply proposals")
}

func (p *memoryPipeline) MarkFailed(context.Context, string, string, string) (pipeline.Proposal, error) {
	return pipeline.Proposal{}, domain.Error(domain.ErrInternal, "flowcheck does not fail proposals")
}

func (p *memoryPipeline) Expire(context.Context, string, int) (int, error) {
	return 0, domain.Error(domain.ErrInternal, "flowcheck does not expire proposals")
}

func (p *memoryPipeline) AddRejection(context.Context, client.AddRejectionRequest) error {
	return domain.Error(domain.ErrInternal, "flowcheck does not reject proposals")
}

type memoryRecorder struct {
	flow   flows.Name
	status runs.Status
	failed []FailedStep
}

func (r *memoryRecorder) Start(_ context.Context, flow flows.Name, _ runs.Trigger) (string, error) {
	r.flow = flow
	return runIDPrefix + string(flow), nil
}

func (r *memoryRecorder) Step(_ context.Context, _ string, step flows.StepResult) error {
	if step.Status != runs.StepFailed {
		return nil
	}
	failed := FailedStep{Flow: r.flow, Step: step.Step}
	if step.Error != nil {
		failed.Error = *step.Error
	}
	r.failed = append(r.failed, failed)
	return nil
}

func (r *memoryRecorder) Finish(_ context.Context, _ string, status runs.Status, _ *string, _ json.RawMessage) error {
	r.status = status
	return nil
}

type silentNotifier struct{}

func (silentNotifier) Send(context.Context, string, notify.Event) error {
	return nil
}

type memorySessions struct {
	refs    []extractstore.LogRef
	entries map[extractstore.Key][]sessionextract.Entry
}

func newMemorySessions(sessions []Session) memorySessions {
	memory := memorySessions{entries: map[extractstore.Key][]sessionextract.Entry{}}
	for i, session := range sessions {
		key := extractstore.Key{Machine: machineName, Project: session.Project, Session: "session-" + strconv.Itoa(i+1)}
		entries := make([]sessionextract.Entry, 0, len(session.Entries))
		for _, entry := range session.Entries {
			entries = append(entries, sessionextract.Entry{Time: entry.At, Kind: entry.Kind, Text: entry.Text})
		}
		memory.refs = append(memory.refs, extractstore.LogRef{Key: key, Log: extractstore.MainLog})
		memory.entries[key] = entries
	}
	return memory
}

func (s memorySessions) Logs(context.Context) ([]extractstore.LogRef, error) {
	return s.refs, nil
}

func (s memorySessions) Deleted(extractstore.Key) (bool, error) {
	return false, nil
}

func (s memorySessions) DeletedKeys(context.Context) ([]extractstore.Key, error) {
	return nil, nil
}

func (s memorySessions) ReadLog(_ context.Context, ref extractstore.LogRef) ([]sessionextract.Entry, error) {
	entries, ok := s.entries[ref.Key]
	if !ok || ref.Log != extractstore.MainLog {
		return nil, domain.Error(domain.ErrNotFound, "session log not found", slog.String("session", ref.Key.Session))
	}
	return entries, nil
}

type countingModel struct {
	model flows.LLM
	calls int
	err   error
}

func (m *countingModel) Run(ctx context.Context, req llm.Request) (string, error) {
	m.calls++
	answer, err := m.model.Run(ctx, req)
	if m.err == nil {
		m.err = err
	}
	return answer, err
}
