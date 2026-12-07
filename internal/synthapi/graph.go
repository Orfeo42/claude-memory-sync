package synthapi

import (
	"context"
	"net/http"

	"claude-memory-sync/internal/knowgraph"

	"github.com/danielgtaylor/huma/v2"
)

type graphInput struct {
	Project  string `query:"project" maxLength:"200"`
	Kind     string `query:"kind" enum:"memory,index,rule,skill,agent,claude-md,topic,project"`
	Type     string `query:"type" maxLength:"100"`
	Orphans  bool   `query:"orphans"`
	Broken   bool   `query:"broken"`
	Index    bool   `query:"index"`
	Projects bool   `query:"projects"`
}

type graphOutput struct {
	Body knowgraph.Graph
}

type graphReportOutput struct {
	Body knowgraph.Overview
}

type graphNodeInput struct {
	ID string `query:"id" required:"true" minLength:"1" maxLength:"512"`
}

type graphNodeOutput struct {
	Body knowgraph.NodeDetail
}

func (s *server) registerGraph(api huma.API) {
	huma.Register(api, huma.Operation{OperationID: "get-graph", Method: http.MethodGet, Path: "/api/graph"}, s.getGraph)
	huma.Register(api, huma.Operation{OperationID: "get-graph-report", Method: http.MethodGet, Path: "/api/graph/report"}, s.getGraphReport)
	huma.Register(api, huma.Operation{OperationID: "get-graph-node", Method: http.MethodGet, Path: "/api/graph/node"}, s.getGraphNode)
}

func (s *server) getGraph(ctx context.Context, in *graphInput) (*graphOutput, error) {
	filter := knowgraph.Filter{
		Project:  in.Project,
		Kind:     knowgraph.NodeKind(in.Kind),
		Type:     in.Type,
		Orphans:  in.Orphans,
		Broken:   in.Broken,
		Index:    in.Index,
		Projects: in.Projects,
	}
	graph, err := s.Graph.View(ctx, filter)
	if err != nil {
		return nil, toHumaError(ctx, err)
	}
	return &graphOutput{Body: graph}, nil
}

func (s *server) getGraphReport(ctx context.Context, _ *emptyInput) (*graphReportOutput, error) {
	report, err := s.Graph.Report(ctx)
	if err != nil {
		return nil, toHumaError(ctx, err)
	}
	return &graphReportOutput{Body: report}, nil
}

func (s *server) getGraphNode(ctx context.Context, in *graphNodeInput) (*graphNodeOutput, error) {
	detail, err := s.Graph.Node(ctx, in.ID)
	if err != nil {
		return nil, toHumaError(ctx, err)
	}
	return &graphNodeOutput{Body: detail}, nil
}
