package synthapi

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/repeats"
	"claude-memory-sync/internal/synthsettings"

	"github.com/danielgtaylor/huma/v2"
)

type Repeats interface {
	List(ctx context.Context, query repeats.Query) (repeats.Listing, error)
	Get(ctx context.Context, id string, minSessions int) (repeats.Detail, error)
	Dismiss(ctx context.Context, id string) error
	Restore(ctx context.Context, id string) error
}

type listRepeatsInput struct {
	Kind      string `query:"kind" enum:"error,sequence"`
	Project   string `query:"project"`
	Dismissed bool   `query:"dismissed" default:"false"`
	Offset    int    `query:"offset" minimum:"0" default:"0"`
	Limit     int    `query:"limit" minimum:"1" maximum:"200" default:"50"`
}

type listRepeatsOutput struct {
	Body repeats.Listing
}

type repeatInput struct {
	ID string `path:"id" pattern:"^[0-9a-f]{32}$"`
}

type getRepeatOutput struct {
	Body repeats.Detail
}

func (s *server) registerRepeats(api huma.API) {
	huma.Register(api, huma.Operation{OperationID: "list-repeats", Method: http.MethodGet, Path: "/api/repeats"}, s.listRepeats)
	huma.Register(api, huma.Operation{OperationID: "get-repeat", Method: http.MethodGet, Path: "/api/repeats/{id}"}, s.getRepeat)
	huma.Register(api, huma.Operation{OperationID: "dismiss-repeat", Method: http.MethodPost, Path: "/api/repeats/{id}/dismiss", DefaultStatus: http.StatusNoContent}, s.dismissRepeat)
	huma.Register(api, huma.Operation{OperationID: "restore-repeat", Method: http.MethodPost, Path: "/api/repeats/{id}/restore", DefaultStatus: http.StatusNoContent}, s.restoreRepeat)
}

func (s *server) repeatMinSessions(ctx context.Context) (int, error) {
	params, err := s.Settings.Params(ctx)
	if err != nil {
		return 0, err
	}
	value := ""
	for _, param := range params {
		if param.Key == synthsettings.ParamRepeatMinSessions {
			value = param.Value
		}
	}
	minSessions, err := strconv.Atoi(value)
	if err != nil {
		return 0, domain.Error(err, "invalid param value", slog.String("key", synthsettings.ParamRepeatMinSessions))
	}
	return minSessions, nil
}

func (s *server) listRepeats(ctx context.Context, in *listRepeatsInput) (*listRepeatsOutput, error) {
	minSessions, err := s.repeatMinSessions(ctx)
	if err != nil {
		return nil, toHumaError(ctx, err)
	}
	listing, err := s.Repeats.List(ctx, repeats.Query{Kind: repeats.Kind(in.Kind), Project: in.Project, Dismissed: in.Dismissed, MinSessions: minSessions, Offset: in.Offset, Limit: in.Limit})
	if err != nil {
		return nil, toHumaError(ctx, err)
	}
	if listing.Candidates == nil {
		listing.Candidates = []repeats.Candidate{}
	}
	if listing.Projects == nil {
		listing.Projects = []string{}
	}
	for i := range listing.Candidates {
		if listing.Candidates[i].Projects == nil {
			listing.Candidates[i].Projects = []string{}
		}
		if listing.Candidates[i].Machines == nil {
			listing.Candidates[i].Machines = []string{}
		}
	}
	return &listRepeatsOutput{Body: listing}, nil
}

func (s *server) getRepeat(ctx context.Context, in *repeatInput) (*getRepeatOutput, error) {
	minSessions, err := s.repeatMinSessions(ctx)
	if err != nil {
		return nil, toHumaError(ctx, err)
	}
	detail, err := s.Repeats.Get(ctx, in.ID, minSessions)
	if err != nil {
		return nil, toHumaError(ctx, err)
	}
	if detail.Projects == nil {
		detail.Projects = []string{}
	}
	if detail.Machines == nil {
		detail.Machines = []string{}
	}
	if detail.Places == nil {
		detail.Places = []repeats.Place{}
	}
	return &getRepeatOutput{Body: detail}, nil
}

func (s *server) dismissRepeat(ctx context.Context, in *repeatInput) (*noContentOutput, error) {
	if err := s.Repeats.Dismiss(ctx, in.ID); err != nil {
		return nil, toHumaError(ctx, err)
	}
	return &noContentOutput{}, nil
}

func (s *server) restoreRepeat(ctx context.Context, in *repeatInput) (*noContentOutput, error) {
	if err := s.Repeats.Restore(ctx, in.ID); err != nil {
		return nil, toHumaError(ctx, err)
	}
	return &noContentOutput{}, nil
}
