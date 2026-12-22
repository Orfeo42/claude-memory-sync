package synthapi

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/flows"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/llm"
	"claude-memory-sync/internal/ops"
	"claude-memory-sync/internal/pipeline"
	"claude-memory-sync/internal/pipeline/client"
	"claude-memory-sync/internal/runs"
	"claude-memory-sync/internal/synthsettings"

	"github.com/danielgtaylor/huma/v2"
)

const (
	listLimit       = 200
	chatPromptName  = "proposal-chat"
	chatMaxBodySize = 4 * 1024 * 1024
)

const (
	fileNew       = "new"
	fileChanged   = "changed"
	fileUnchanged = "unchanged"
	fileDeleted   = "deleted"
)

type listProposalsInput struct {
	Status string `query:"status" enum:"pending,approved,applying,applied,rejected,expired,failed"`
}

type proposalIDInput struct {
	ID string `path:"id" minLength:"1"`
}

type decisionInput struct {
	ID   string `path:"id" minLength:"1"`
	Body struct {
		Decision string `json:"decision" enum:"approve,reject"`
		Reason   string `json:"reason,omitempty" maxLength:"2000"`
	}
}

type chatTurn struct {
	Role    string `json:"role" enum:"user,assistant"`
	Content string `json:"content" maxLength:"20000"`
}

type chatInput struct {
	ID   string `path:"id" minLength:"1"`
	Body struct {
		Message string     `json:"message" minLength:"1" maxLength:"20000"`
		Model   string     `json:"model" enum:"sonnet,opus,haiku"`
		History []chatTurn `json:"history" maxItems:"50"`
	}
}

type revisionInput struct {
	ID   string `path:"id" minLength:"1"`
	Body struct {
		Reply string `json:"reply" minLength:"1" maxLength:"200000"`
	}
}

type listedProposal struct {
	pipeline.Proposal
	FileCount    int `json:"file_count"`
	DeletedCount int `json:"deleted_count"`
}

type proposalsOutput struct {
	Body struct {
		Proposals []listedProposal `json:"proposals"`
	}
}

type reviewFile struct {
	pipeline.File
	Change string `json:"change"`
	Diff   string `json:"diff"`
}

type reviewProposal struct {
	pipeline.Proposal
	Files []reviewFile `json:"files"`
}

type reviewDetail struct {
	Proposal reviewProposal   `json:"proposal"`
	Events   []pipeline.Event `json:"events"`
}

type proposalDetailOutput struct {
	Body reviewDetail
}

type decisionOutput struct {
	Body struct {
		Proposal     pipeline.Proposal `json:"proposal"`
		ApplyStarted bool              `json:"apply_started"`
	}
}

type chatOutput struct {
	Body struct {
		Reply string `json:"reply"`
	}
}

type revisionOutput struct {
	Body struct {
		Applied  []string          `json:"applied"`
		Proposal pipeline.Proposal `json:"proposal"`
	}
}

func (s *server) registerProposals(api huma.API) {
	huma.Register(api, huma.Operation{OperationID: "list-proposals", Method: http.MethodGet, Path: "/api/proposals"}, s.listProposals)
	huma.Register(api, huma.Operation{OperationID: "get-proposal", Method: http.MethodGet, Path: "/api/proposals/{id}"}, s.getProposal)
	huma.Register(api, huma.Operation{OperationID: "decide-proposal", Method: http.MethodPost, Path: "/api/proposals/{id}/decision"}, s.decideProposal)
	huma.Register(api, huma.Operation{OperationID: "retry-proposal", Method: http.MethodPost, Path: "/api/proposals/{id}/retry"}, s.retryProposal)
	huma.Register(api, huma.Operation{OperationID: "chat-proposal", Method: http.MethodPost, Path: "/api/proposals/{id}/chat", MaxBodyBytes: chatMaxBodySize}, s.chatProposal)
	huma.Register(api, huma.Operation{OperationID: "revise-proposal", Method: http.MethodPost, Path: "/api/proposals/{id}/revision"}, s.reviseProposal)
}

func (s *server) listProposals(ctx context.Context, in *listProposalsInput) (*proposalsOutput, error) {
	statuses := openStatuses()
	if in.Status != "" {
		statuses = []pipeline.Status{pipeline.Status(in.Status)}
	}

	merged := []pipeline.Proposal{}
	for _, status := range statuses {
		found, err := s.Pipeline.List(ctx, client.ListParams{Status: &status, Limit: listLimit})
		if err != nil {
			return nil, toHumaError(ctx, err)
		}
		merged = append(merged, found...)
	}
	slices.SortFunc(merged, func(a, b pipeline.Proposal) int { return b.CreatedAt.Compare(a.CreatedAt) })

	out := &proposalsOutput{}
	out.Body.Proposals = make([]listedProposal, 0, len(merged))
	for _, proposal := range merged {
		listed := listedProposal{Proposal: proposal, FileCount: len(proposal.Files)}
		for _, file := range proposal.Files {
			if file.Delete {
				listed.DeletedCount++
			}
		}
		out.Body.Proposals = append(out.Body.Proposals, listed)
	}
	return out, nil
}

func openStatuses() []pipeline.Status {
	return []pipeline.Status{pipeline.StatusPending, pipeline.StatusFailed, pipeline.StatusApproved, pipeline.StatusApplying}
}

func (s *server) getProposal(ctx context.Context, in *proposalIDInput) (*proposalDetailOutput, error) {
	detail, err := s.Pipeline.Get(ctx, in.ID)
	if err != nil {
		return nil, toHumaError(ctx, err)
	}
	if detail.Events == nil {
		detail.Events = []pipeline.Event{}
	}

	var files []reviewFile
	if detail.Proposal.Files != nil {
		files = make([]reviewFile, 0, len(detail.Proposal.Files))
	}
	open := slices.Contains(openStatuses(), detail.Proposal.Status)
	for _, file := range detail.Proposal.Files {
		reviewed := reviewFile{File: file}
		if open {
			reviewed, err = s.compareWithStore(ctx, file)
			if err != nil {
				return nil, toHumaError(ctx, err)
			}
		}
		files = append(files, reviewed)
	}

	return &proposalDetailOutput{Body: reviewDetail{
		Proposal: reviewProposal{Proposal: detail.Proposal, Files: files},
		Events:   detail.Events,
	}}, nil
}

func (s *server) compareWithStore(ctx context.Context, file pipeline.File) (reviewFile, error) {
	reviewed := reviewFile{File: file}
	content := file.Content
	stored, err := s.Library.Read(ctx, file.TargetPath)
	switch {
	case errors.Is(err, domain.ErrValidation):
		return reviewed, nil
	case errors.Is(err, domain.ErrNotFound) && file.Delete:
		reviewed.Change = fileDeleted
		return reviewed, nil
	case errors.Is(err, domain.ErrNotFound):
		reviewed.Change = fileNew
		return reviewed, nil
	case err != nil:
		return reviewFile{}, err
	case file.Delete:
		reviewed.Change = fileDeleted
		content = ""
	case stored.Content == content:
		reviewed.Change = fileUnchanged
		return reviewed, nil
	default:
		reviewed.Change = fileChanged
	}

	reviewed.Diff, err = s.Library.Diff(ctx, file.TargetPath, stored.Content, content)
	if err != nil {
		return reviewFile{}, err
	}
	return reviewed, nil
}

func (s *server) startApply(ctx context.Context) bool {
	if s.Flows.Running(flows.ProposalApply) {
		return false
	}
	s.launch(ctx, flows.ProposalApply, runs.TriggerEvent)
	return true
}

func (s *server) decideProposal(ctx context.Context, in *decisionInput) (*decisionOutput, error) {
	req := client.DecideRequest{Decision: in.Body.Decision, Actor: synthsettings.Actor, Reason: in.Body.Reason}
	proposal, err := s.Pipeline.Decide(ctx, in.ID, req)
	if err != nil {
		return nil, toHumaError(ctx, err)
	}

	out := &decisionOutput{}
	out.Body.Proposal = proposal
	out.Body.ApplyStarted = in.Body.Decision == "approve" && s.startApply(ctx)
	return out, nil
}

func (s *server) retryProposal(ctx context.Context, in *proposalIDInput) (*decisionOutput, error) {
	proposal, err := s.Pipeline.Retry(ctx, in.ID, synthsettings.Actor)
	if err != nil {
		return nil, toHumaError(ctx, err)
	}

	out := &decisionOutput{}
	out.Body.Proposal = proposal
	out.Body.ApplyStarted = s.startApply(ctx)
	return out, nil
}

func (s *server) chatProposal(ctx context.Context, in *chatInput) (*chatOutput, error) {
	detail, err := s.Pipeline.Get(ctx, in.ID)
	if err != nil {
		return nil, toHumaError(ctx, err)
	}
	if len(detail.Proposal.Files) == 0 {
		return nil, toHumaError(ctx, domain.Error(domain.ErrValidation, "proposal has no files"))
	}
	system, err := s.Settings.Prompt(ctx, chatPromptName)
	if err != nil {
		return nil, toHumaError(ctx, err)
	}

	parts := []string{system, "\n=== staged files ==="}
	for _, file := range detail.Proposal.Files {
		if file.Delete {
			parts = append(parts, "--- "+file.TargetPath+" (deleted by this proposal) ---")
			continue
		}
		parts = append(parts, "--- "+file.TargetPath+" ---", file.Content)
	}
	parts = append(parts, conversation(in.Body.History)...)
	parts = append(parts, "[user]\n"+in.Body.Message, assistantTurn)

	reply, err := s.LLM.Run(ctx, llm.Request{Model: in.Body.Model, Prompt: strings.Join(parts, "\n")})
	if err != nil {
		return nil, toHumaError(ctx, err)
	}

	out := &chatOutput{}
	out.Body.Reply = reply
	return out, nil
}

func (s *server) reviseProposal(ctx context.Context, in *revisionInput) (*revisionOutput, error) {
	parsed, err := ops.Parse(strings.NewReader(in.Body.Reply))
	if err != nil {
		return nil, toHumaError(ctx, domain.Error(domain.ErrValidation, "reply holds malformed file blocks"))
	}
	detail, err := s.Pipeline.Get(ctx, in.ID)
	if err != nil {
		return nil, toHumaError(ctx, err)
	}

	files, applied := mergeRevision(detail.Proposal.Files, parsed.Files)
	if len(applied) == 0 {
		return nil, toHumaError(ctx, domain.Error(domain.ErrValidation, "no applicable file blocks found in the reply"))
	}

	proposal, err := s.Pipeline.Revise(ctx, in.ID, client.ReviseRequest{Actor: synthsettings.Actor, Files: files})
	if err != nil {
		return nil, toHumaError(ctx, err)
	}

	out := &revisionOutput{}
	out.Body.Applied = applied
	out.Body.Proposal = proposal
	return out, nil
}

func mergeRevision(files []pipeline.File, blocks []ops.FileOp) ([]pipeline.File, []string) {
	groups := make([]string, 0, len(files))
	for _, f := range files {
		groups = append(groups, pipeline.GroupOf(f.TargetPath))
	}
	applied := make([]string, 0, len(blocks))
	for _, op := range blocks {
		idx := slices.IndexFunc(files, func(f pipeline.File) bool { return f.TargetPath == op.Name })
		switch {
		case idx >= 0 && files[idx].Delete:
			continue
		case idx >= 0:
			files[idx].Content = string(op.Content)
		case layout.Within(op.Name, layout.SkillsDir()) && slices.Contains(groups, pipeline.GroupOf(op.Name)):
			files = append(files, pipeline.File{TargetPath: op.Name, Content: string(op.Content)})
		default:
			continue
		}
		applied = append(applied, op.Name)
	}
	return files, applied
}
