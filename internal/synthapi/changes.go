package synthapi

import (
	"context"
	"net/http"
	"time"

	"claude-memory-sync/internal/changes"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/pipeline/client"
	"claude-memory-sync/internal/workrepo"

	"github.com/danielgtaylor/huma/v2"
)

type changesListInput struct {
	RunID  string    `query:"run_id" format:"uuid"`
	Flow   string    `query:"flow" maxLength:"64"`
	Undone string    `query:"undone" enum:"true,false"`
	Before time.Time `query:"before" format:"date-time"`
	Limit  int       `query:"limit" minimum:"1" maximum:"500" default:"100"`
}

type changesListOutput struct {
	Body struct {
		Changes []changes.Change `json:"changes"`
	}
}

type changeIDInput struct {
	ID string `path:"id" minLength:"1"`
}

type changeOutput struct {
	Body changes.Change
}

type changeDetailOutput struct {
	Body struct {
		changes.Change
		Diff string `json:"diff"`
	}
}

func (s *server) registerChanges(api huma.API) {
	huma.Register(api, huma.Operation{OperationID: "list-changes", Method: http.MethodGet, Path: "/api/changes"}, s.listChanges)
	huma.Register(api, huma.Operation{OperationID: "get-change", Method: http.MethodGet, Path: "/api/changes/{id}"}, s.getChange)
	huma.Register(api, huma.Operation{OperationID: "undo-change", Method: http.MethodPost, Path: "/api/changes/{id}/undo"}, s.undoChange)
}

func (s *server) listChanges(ctx context.Context, in *changesListInput) (*changesListOutput, error) {
	params := client.ListChangesParams{RunID: in.RunID, Flow: in.Flow, Limit: in.Limit}
	if in.Undone != "" {
		undone := in.Undone == "true"
		params.Undone = &undone
	}
	if !in.Before.IsZero() {
		params.Before = &in.Before
	}

	list, err := s.Changes.ListChanges(ctx, params)
	if err != nil {
		return nil, toHumaError(ctx, err)
	}
	out := &changesListOutput{}
	out.Body.Changes = list
	if out.Body.Changes == nil {
		out.Body.Changes = []changes.Change{}
	}
	return out, nil
}

func (s *server) getChange(ctx context.Context, in *changeIDInput) (*changeDetailOutput, error) {
	change, err := s.Changes.GetChange(ctx, in.ID)
	if err != nil {
		return nil, toHumaError(ctx, err)
	}

	out := &changeDetailOutput{}
	out.Body.Change = change
	out.Body.Diff, err = workrepo.ShowPaths(ctx, s.WorkDir, change.CommitSHA, change.Paths)
	if err != nil {
		domain.LogWarn(ctx, "change diff unavailable", err)
		out.Body.Diff = ""
	}
	return out, nil
}

func (s *server) undoChange(ctx context.Context, in *changeIDInput) (*changeOutput, error) {
	change, err := s.ChangeUndo.Undo(ctx, in.ID)
	if err != nil {
		return nil, toHumaError(ctx, err)
	}
	return &changeOutput{Body: change}, nil
}
