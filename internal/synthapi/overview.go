package synthapi

import (
	"context"
	"net/http"
	"time"

	"claude-memory-sync/internal/overview"

	"github.com/danielgtaylor/huma/v2"
)

type overviewBody overview.Overview

type overviewOutput struct {
	Body overviewBody
}

func (s *server) registerOverview(api huma.API) {
	huma.Register(api, huma.Operation{OperationID: "get-overview", Method: http.MethodGet, Path: "/api/overview"}, s.getOverview)
}

func (s *server) getOverview(ctx context.Context, _ *emptyInput) (*overviewOutput, error) {
	view, err := s.Overview.Build(ctx, time.Now())
	if err != nil {
		return nil, toHumaError(ctx, err)
	}
	return &overviewOutput{Body: overviewBody(view)}, nil
}
