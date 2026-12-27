package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"claude-memory-sync/internal/changes"
	pipelineapi "claude-memory-sync/internal/pipeline/httpapi"
)

type controller struct {
	svc *changes.Service
}

type changeOutput struct {
	Body changes.Change
}

type createInput struct {
	Body struct {
		RunID     string   `json:"run_id" format:"uuid"`
		Flow      string   `json:"flow" minLength:"1" maxLength:"64" pattern:"^[a-z][a-z0-9-]*$"`
		Kind      string   `json:"kind" enum:"merged,moved,lifted,archived,rewritten,topics,facts,learned"`
		Reason    string   `json:"reason" maxLength:"2000"`
		Summary   string   `json:"summary" minLength:"1" maxLength:"2000"`
		Paths     []string `json:"paths" minItems:"1" maxItems:"500"`
		CommitSHA string   `json:"commit_sha" pattern:"^([0-9a-f]{40}|[0-9a-f]{64})$"`
	}
}

type listInput struct {
	RunID  string    `query:"run_id" format:"uuid"`
	Flow   string    `query:"flow" maxLength:"64"`
	Undone string    `query:"undone" enum:"true,false"`
	Before time.Time `query:"before" format:"date-time"`
	Limit  int       `query:"limit" minimum:"1" maximum:"500" default:"100"`
}

type listOutput struct {
	Body struct {
		Changes []changes.Change `json:"changes"`
	}
}

type getInput struct {
	ID string `path:"id" minLength:"1"`
}

type undoneInput struct {
	ID   string `path:"id" minLength:"1"`
	Body struct {
		UndoSHA string `json:"undo_sha" pattern:"^([0-9a-f]{40}|[0-9a-f]{64})$"`
	}
}

func Register(svc *changes.Service) pipelineapi.Registrar {
	c := &controller{svc: svc}
	return func(api huma.API) {
		huma.Register(api, pipelineapi.Operation("create-change", http.MethodPost, "/v1/changes", pipelineapi.RoleWriter, http.StatusCreated), c.create)
		huma.Register(api, pipelineapi.Operation("list-changes", http.MethodGet, "/v1/changes", pipelineapi.RoleWriter, http.StatusOK), c.list)
		huma.Register(api, pipelineapi.Operation("get-change", http.MethodGet, "/v1/changes/{id}", pipelineapi.RoleWriter, http.StatusOK), c.get)
		huma.Register(api, pipelineapi.Operation("undo-change", http.MethodPost, "/v1/changes/{id}/undone", pipelineapi.RoleWriter, http.StatusOK), c.undone)
	}
}

func (c *controller) create(ctx context.Context, in *createInput) (*changeOutput, error) {
	change, err := c.svc.Create(ctx, changes.NewChange{
		RunID:     in.Body.RunID,
		Flow:      in.Body.Flow,
		Kind:      changes.Kind(in.Body.Kind),
		Reason:    in.Body.Reason,
		Summary:   in.Body.Summary,
		Paths:     in.Body.Paths,
		CommitSHA: in.Body.CommitSHA,
	})
	if err != nil {
		return nil, pipelineapi.ToHumaError(ctx, err)
	}
	return &changeOutput{Body: change}, nil
}

func (c *controller) list(ctx context.Context, in *listInput) (*listOutput, error) {
	filter := changes.ListFilter{Limit: in.Limit}
	if in.Undone != "" {
		undone := in.Undone == "true"
		filter.Undone = &undone
	}
	if in.RunID != "" {
		filter.RunID = &in.RunID
	}
	if in.Flow != "" {
		filter.Flow = &in.Flow
	}
	if !in.Before.IsZero() {
		filter.Before = &in.Before
	}

	list, err := c.svc.List(ctx, filter)
	if err != nil {
		return nil, pipelineapi.ToHumaError(ctx, err)
	}
	out := &listOutput{}
	out.Body.Changes = list
	if out.Body.Changes == nil {
		out.Body.Changes = []changes.Change{}
	}
	return out, nil
}

func (c *controller) get(ctx context.Context, in *getInput) (*changeOutput, error) {
	change, err := c.svc.Get(ctx, in.ID)
	if err != nil {
		return nil, pipelineapi.ToHumaError(ctx, err)
	}
	return &changeOutput{Body: change}, nil
}

func (c *controller) undone(ctx context.Context, in *undoneInput) (*changeOutput, error) {
	change, err := c.svc.MarkUndone(ctx, changes.Undo{ID: in.ID, UndoSHA: in.Body.UndoSHA})
	if err != nil {
		return nil, pipelineapi.ToHumaError(ctx, err)
	}
	return &changeOutput{Body: change}, nil
}
