package synthapi

import (
	"context"
	"net/http"

	"claude-memory-sync/internal/knowgraph"

	"github.com/danielgtaylor/huma/v2"
)

type graphInput struct {
	Project  string `query:"project" maxLength:"200"`
	Kind     string `query:"kind" enum:"memory,rule,skill,agent,instructions,topic,project"`
	Type     string `query:"type" maxLength:"100"`
	Orphans  bool   `query:"orphans"`
	Broken   bool   `query:"broken"`
	Projects bool   `query:"projects"`

	EdgeKinds []knowgraph.EdgeKind `query:"edge_kinds" enum:"link,topic,parent,related"`
}

type graphSearchInput struct {
	Body struct {
		Text    string               `json:"text,omitempty" maxLength:"200"`
		Project string               `json:"project,omitempty" maxLength:"200"`
		Kinds   []knowgraph.NodeKind `json:"kinds,omitempty" enum:"memory,rule,skill,agent,instructions,topic"`
		Orphans bool                 `json:"orphans,omitempty"`
		Broken  bool                 `json:"broken,omitempty"`
		Sort    knowgraph.SearchSort `json:"sort,omitempty" enum:"name,size,uses,connections,updated" default:"name"`
		Limit   int                  `json:"limit,omitempty" minimum:"1" maximum:"200" default:"50"`
		Offset  int                  `json:"offset,omitempty" minimum:"0" default:"0"`
	}
}

type graphSearchOutput struct {
	Body knowgraph.SearchResult
}

type graphNeighbourhoodInput struct {
	ID    string `query:"id" required:"true" minLength:"1" maxLength:"512"`
	Depth int    `query:"depth" minimum:"1" maximum:"3" default:"1"`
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
	huma.Register(api, huma.Operation{OperationID: "search-graph", Method: http.MethodPost, Path: "/api/graph/search"}, s.searchGraph)
	huma.Register(api, huma.Operation{OperationID: "get-graph-neighbourhood", Method: http.MethodGet, Path: "/api/graph/neighbourhood"}, s.getGraphNeighbourhood)
}

func (s *server) getGraph(ctx context.Context, in *graphInput) (*graphOutput, error) {
	filter := knowgraph.Filter{
		Project:  in.Project,
		Kind:     knowgraph.NodeKind(in.Kind),
		Type:     in.Type,
		Orphans:  in.Orphans,
		Broken:   in.Broken,
		Projects: in.Projects,

		EdgeKinds: in.EdgeKinds,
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

func (s *server) searchGraph(ctx context.Context, in *graphSearchInput) (*graphSearchOutput, error) {
	result, err := s.Graph.Search(ctx, knowgraph.SearchQuery{
		Text:    in.Body.Text,
		Project: in.Body.Project,
		Kinds:   in.Body.Kinds,
		Orphans: in.Body.Orphans,
		Broken:  in.Body.Broken,
		Sort:    in.Body.Sort,
		Limit:   in.Body.Limit,
		Offset:  in.Body.Offset,
	})
	if err != nil {
		return nil, toHumaError(ctx, err)
	}
	return &graphSearchOutput{Body: result}, nil
}

func (s *server) getGraphNeighbourhood(ctx context.Context, in *graphNeighbourhoodInput) (*graphOutput, error) {
	graph, err := s.Graph.Neighbourhood(ctx, in.ID, in.Depth)
	if err != nil {
		return nil, toHumaError(ctx, err)
	}
	return &graphOutput{Body: graph}, nil
}
