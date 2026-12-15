package synthapi

import (
	"context"
	"net/http"

	"claude-memory-sync/internal/flows"
	"claude-memory-sync/internal/synclist"
	"claude-memory-sync/internal/syncstatus"

	"github.com/danielgtaylor/huma/v2"
)

type SyncStatus interface {
	Machines(ctx context.Context, rules synclist.Rules) ([]syncstatus.Machine, error)
}

type syncMachinesOutput struct {
	Body struct {
		Server   syncstatus.Patterns  `json:"server"`
		Machines []syncstatus.Machine `json:"machines"`
	}
}

func (s *server) registerSync(api huma.API) {
	huma.Register(api, huma.Operation{OperationID: "get-sync-machines", Method: http.MethodGet, Path: "/api/sync/machines"}, s.getSyncMachines)
}

func (s *server) getSyncMachines(ctx context.Context, _ *emptyInput) (*syncMachinesOutput, error) {
	params, err := s.Settings.Params(ctx)
	if err != nil {
		return nil, toHumaError(ctx, err)
	}
	rules := synclist.Rules{Include: []string{}, Exclude: []string{}}
	for _, param := range params {
		switch param.Key {
		case flows.ParamSyncInclude:
			rules.Include = synclist.ParseLines(param.Value)
		case flows.ParamSyncExclude:
			rules.Exclude = synclist.ParseLines(param.Value)
		}
	}

	machines, err := s.Sync.Machines(ctx, rules)
	if err != nil {
		return nil, toHumaError(ctx, err)
	}
	if machines == nil {
		machines = []syncstatus.Machine{}
	}

	out := &syncMachinesOutput{}
	out.Body.Server = syncstatus.Patterns{Include: rules.Include, Exclude: rules.Exclude}
	out.Body.Machines = machines
	return out, nil
}
