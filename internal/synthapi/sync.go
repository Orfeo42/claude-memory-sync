package synthapi

import (
	"context"
	"net/http"
	"time"

	"claude-memory-sync/internal/flows"
	"claude-memory-sync/internal/machines"
	"claude-memory-sync/internal/synclist"
	"claude-memory-sync/internal/syncstatus"

	"github.com/danielgtaylor/huma/v2"
)

type SyncStatus interface {
	Machines(ctx context.Context, rules synclist.Rules) ([]syncstatus.Machine, error)
}

type MachineRegistry interface {
	Issue(ctx context.Context, name string, now time.Time) (machines.Issued, error)
	Revoke(ctx context.Context, id string, now time.Time) error
}

type issueTokenInput struct {
	Body struct {
		Name string `json:"name" minLength:"1" maxLength:"100"`
	}
}

type issueTokenOutput struct {
	Body struct {
		Access syncstatus.Access `json:"access"`
		Token  string            `json:"token"`
	}
}

type revokeAccessInput struct {
	ID string `path:"id" minLength:"1" maxLength:"100"`
}

type noContentOutput struct{}

type syncMachinesOutput struct {
	Body struct {
		Server   syncstatus.Patterns  `json:"server"`
		Machines []syncstatus.Machine `json:"machines"`
	}
}

func (s *server) registerSync(api huma.API) {
	huma.Register(api, huma.Operation{OperationID: "get-sync-machines", Method: http.MethodGet, Path: "/api/sync/machines"}, s.getSyncMachines)
	huma.Register(api, huma.Operation{OperationID: "issue-machine-token", Method: http.MethodPost, Path: "/api/sync/machines/token"}, s.issueMachineToken)
	huma.Register(api, huma.Operation{OperationID: "revoke-machine-access", Method: http.MethodDelete, Path: "/api/sync/machines/access/{id}", DefaultStatus: http.StatusNoContent}, s.revokeMachineAccess)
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

func (s *server) issueMachineToken(ctx context.Context, in *issueTokenInput) (*issueTokenOutput, error) {
	issued, err := s.Registry.Issue(ctx, in.Body.Name, time.Now())
	if err != nil {
		return nil, toHumaError(ctx, err)
	}

	out := &issueTokenOutput{}
	out.Body.Access = syncstatus.AccessOf(issued.Machine)
	out.Body.Token = issued.Token
	return out, nil
}

func (s *server) revokeMachineAccess(ctx context.Context, in *revokeAccessInput) (*noContentOutput, error) {
	if err := s.Registry.Revoke(ctx, in.ID, time.Now()); err != nil {
		return nil, toHumaError(ctx, err)
	}
	return &noContentOutput{}, nil
}
