package synthapi

import (
	"context"
	"net/http"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/extractstore"
	"claude-memory-sync/internal/habits"
	"claude-memory-sync/internal/sessionextract"

	"github.com/danielgtaylor/huma/v2"
)

type Extracts interface {
	List(ctx context.Context, query extractstore.Query) (extractstore.Listing, error)
	Get(ctx context.Context, id string) (extractstore.SessionDetail, error)
	Entries(ctx context.Context, id, log string, offset, limit int) (extractstore.EntryPage, error)
	Delete(ctx context.Context, id string) error
	DeleteProject(ctx context.Context, project string) (int, error)
}

type listExtractsInput struct {
	Machine string `query:"machine"`
	Project string `query:"project"`
	Offset  int    `query:"offset" minimum:"0" default:"0"`
	Limit   int    `query:"limit" minimum:"1" maximum:"200" default:"50"`
}

type listExtractsOutput struct {
	Body extractstore.Listing
}

type extractInput struct {
	ID string `path:"id" pattern:"^[0-9a-f]{32}$"`
}

type getExtractOutput struct {
	Body extractstore.SessionDetail
}

type extractEntriesInput struct {
	ID     string `path:"id" pattern:"^[0-9a-f]{32}$"`
	Log    string `query:"log" default:"main"`
	Offset int    `query:"offset" minimum:"0" default:"0"`
	Limit  int    `query:"limit" minimum:"1" maximum:"500" default:"100"`
}

type extractEntriesOutput struct {
	Body extractstore.EntryPage
}

type deleteProjectExtractsInput struct {
	Body struct {
		Project string `json:"project" minLength:"1"`
	}
}

type deleteProjectExtractsOutput struct {
	Body struct {
		Deleted int `json:"deleted"`
	}
}

func (s *server) registerExtracts(api huma.API) {
	huma.Register(api, huma.Operation{OperationID: "list-extracts", Method: http.MethodGet, Path: "/api/extracts"}, s.listExtracts)
	huma.Register(api, huma.Operation{OperationID: "get-extract", Method: http.MethodGet, Path: "/api/extracts/{id}"}, s.getExtract)
	huma.Register(api, huma.Operation{OperationID: "get-extract-entries", Method: http.MethodGet, Path: "/api/extracts/{id}/entries"}, s.getExtractEntries)
	huma.Register(api, huma.Operation{OperationID: "delete-extract", Method: http.MethodDelete, Path: "/api/extracts/{id}", DefaultStatus: http.StatusNoContent}, s.deleteExtract)
	huma.Register(api, huma.Operation{OperationID: "delete-project-extracts", Method: http.MethodPost, Path: "/api/extracts/delete-project"}, s.deleteProjectExtracts)
}

func (s *server) listExtracts(ctx context.Context, in *listExtractsInput) (*listExtractsOutput, error) {
	listing, err := s.Extracts.List(ctx, extractstore.Query{Machine: in.Machine, Project: in.Project, Offset: in.Offset, Limit: in.Limit})
	if err != nil {
		return nil, toHumaError(ctx, err)
	}
	if listing.Sessions == nil {
		listing.Sessions = []extractstore.Session{}
	}
	if listing.Projects == nil {
		listing.Projects = []extractstore.ProjectTotal{}
	}
	if listing.Machines == nil {
		listing.Machines = []string{}
	}
	return &listExtractsOutput{Body: listing}, nil
}

func (s *server) getExtract(ctx context.Context, in *extractInput) (*getExtractOutput, error) {
	detail, err := s.Extracts.Get(ctx, in.ID)
	if err != nil {
		return nil, toHumaError(ctx, err)
	}
	if detail.Logs == nil {
		detail.Logs = []extractstore.LogSummary{}
	}
	return &getExtractOutput{Body: detail}, nil
}

func (s *server) getExtractEntries(ctx context.Context, in *extractEntriesInput) (*extractEntriesOutput, error) {
	page, err := s.Extracts.Entries(ctx, in.ID, in.Log, in.Offset, in.Limit)
	if err != nil {
		return nil, toHumaError(ctx, err)
	}
	if page.Entries == nil {
		page.Entries = []sessionextract.Entry{}
	}
	return &extractEntriesOutput{Body: page}, nil
}

func (s *server) deleteExtract(ctx context.Context, in *extractInput) (*noContentOutput, error) {
	detail, err := s.Extracts.Get(ctx, in.ID)
	if err != nil {
		return nil, toHumaError(ctx, err)
	}
	scope := habits.SessionScope{Machine: detail.Machine, Project: detail.Project, Session: detail.Session.Session}
	err = s.deleteWithHabitData(ctx, scope, func() error {
		return s.Extracts.Delete(ctx, in.ID)
	})
	if err != nil {
		return nil, toHumaError(ctx, err)
	}
	return &noContentOutput{}, nil
}

func (s *server) deleteProjectExtracts(ctx context.Context, in *deleteProjectExtractsInput) (*deleteProjectExtractsOutput, error) {
	out := &deleteProjectExtractsOutput{}
	err := s.deleteWithHabitData(ctx, habits.SessionScope{Project: in.Body.Project}, func() error {
		deleted, err := s.Extracts.DeleteProject(ctx, in.Body.Project)
		out.Body.Deleted = deleted
		return err
	})
	if err != nil {
		return nil, toHumaError(ctx, err)
	}
	return out, nil
}

func (s *server) deleteWithHabitData(ctx context.Context, scope habits.SessionScope, remove func() error) error {
	if _, err := s.Habits.DeleteSessionData(ctx, scope); err != nil {
		return domain.WrapError(err)
	}
	if err := remove(); err != nil {
		return domain.WrapError(err)
	}
	if _, err := s.Habits.DeleteSessionData(ctx, scope); err != nil {
		return domain.WrapError(err)
	}
	return nil
}
