package synthapi

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/knowgraph"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetGraph(t *testing.T) {
	t.Run("maps every query param to the filter", func(t *testing.T) {
		var got knowgraph.Filter
		g := &MockGraph{ViewFunc: func(_ context.Context, f knowgraph.Filter) (knowgraph.Graph, error) {
			got = f
			return knowgraph.Graph{BuiltFrom: "abc", Nodes: []knowgraph.Node{}}, nil
		}}
		rec := do(t, New(Deps{Graph: g}), http.MethodGet, "/api/graph?project=p&kind=rule&type=feedback&orphans=true&broken=true&index=true", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, knowgraph.Filter{Project: "p", Kind: knowgraph.KindRule, Type: "feedback", Orphans: true, Broken: true, Index: true}, got)
		assert.Contains(t, rec.Body.String(), `"built_from":"abc"`)
		assert.Contains(t, rec.Body.String(), `"nodes":[]`)
	})

	t.Run("projects param and project kind accepted", func(t *testing.T) {
		var got knowgraph.Filter
		g := &MockGraph{ViewFunc: func(_ context.Context, f knowgraph.Filter) (knowgraph.Graph, error) {
			got = f
			return knowgraph.Graph{}, nil
		}}
		rec := do(t, New(Deps{Graph: g}), http.MethodGet, "/api/graph?projects=true&kind=project", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.True(t, got.Projects)
		assert.Equal(t, knowgraph.KindProject, got.Kind)
	})

	t.Run("no params gives zero filter", func(t *testing.T) {
		var got knowgraph.Filter
		g := &MockGraph{ViewFunc: func(_ context.Context, f knowgraph.Filter) (knowgraph.Graph, error) {
			got = f
			return knowgraph.Graph{}, nil
		}}
		rec := do(t, New(Deps{Graph: g}), http.MethodGet, "/api/graph", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, knowgraph.Filter{}, got)
	})

	t.Run("kind topic accepted", func(t *testing.T) {
		var got knowgraph.Filter
		g := &MockGraph{ViewFunc: func(_ context.Context, f knowgraph.Filter) (knowgraph.Graph, error) {
			got = f
			return knowgraph.Graph{}, nil
		}}
		rec := do(t, New(Deps{Graph: g}), http.MethodGet, "/api/graph?kind=topic", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, knowgraph.KindTopic, got.Kind)
		assert.False(t, got.Index)
	})

	t.Run("invalid kind is 422 and view not called", func(t *testing.T) {
		g := &MockGraph{}
		rec := do(t, New(Deps{Graph: g}), http.MethodGet, "/api/graph?kind=bogus", "")

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Empty(t, g.ViewCalls())
	})

	t.Run("upstream error is 502", func(t *testing.T) {
		g := &MockGraph{ViewFunc: func(_ context.Context, _ knowgraph.Filter) (knowgraph.Graph, error) {
			return knowgraph.Graph{}, domain.Error(domain.ErrUpstream, "down")
		}}
		rec := do(t, New(Deps{Graph: g}), http.MethodGet, "/api/graph", "")

		assert.Equal(t, http.StatusBadGateway, rec.Code)
	})

	t.Run("own error is 500", func(t *testing.T) {
		g := &MockGraph{ViewFunc: func(_ context.Context, _ knowgraph.Filter) (knowgraph.Graph, error) {
			return knowgraph.Graph{}, assert.AnError
		}}
		rec := do(t, New(Deps{Graph: g}), http.MethodGet, "/api/graph", "")

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
	})
}

func TestGetGraphReport(t *testing.T) {
	t.Run("returns report body", func(t *testing.T) {
		g := &MockGraph{ReportFunc: func(_ context.Context) (knowgraph.Overview, error) {
			return knowgraph.Overview{BuiltFrom: "abc", Counts: knowgraph.Counts{Nodes: 3}}, nil
		}}
		rec := do(t, New(Deps{Graph: g}), http.MethodGet, "/api/graph/report", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"built_from":"abc"`)
		assert.Contains(t, rec.Body.String(), `"counts":{"nodes":3`)
	})

	t.Run("serialises usage fields", func(t *testing.T) {
		g := &MockGraph{ReportFunc: func(_ context.Context) (knowgraph.Overview, error) {
			return knowgraph.Overview{
				UsageSince:       "2026-01-01",
				Counts:           knowgraph.Counts{ForgetCandidates: 1},
				ForgetCandidates: []knowgraph.NodeRef{{ID: "projects/a/memory/x.md", Name: "x", Project: "a", Kind: knowgraph.KindMemory}},
			}, nil
		}}
		rec := do(t, New(Deps{Graph: g}), http.MethodGet, "/api/graph/report", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"usage_since":"2026-01-01"`)
		assert.Contains(t, rec.Body.String(), `"forget_candidates":[{"id":"projects/a/memory/x.md"`)
		assert.Contains(t, rec.Body.String(), `"forget_candidates":1`)
	})

	t.Run("upstream error is 502", func(t *testing.T) {
		g := &MockGraph{ReportFunc: func(_ context.Context) (knowgraph.Overview, error) {
			return knowgraph.Overview{}, domain.Error(domain.ErrUpstream, "down")
		}}
		rec := do(t, New(Deps{Graph: g}), http.MethodGet, "/api/graph/report", "")

		assert.Equal(t, http.StatusBadGateway, rec.Code)
	})

	t.Run("own error is 500", func(t *testing.T) {
		g := &MockGraph{ReportFunc: func(_ context.Context) (knowgraph.Overview, error) {
			return knowgraph.Overview{}, assert.AnError
		}}
		rec := do(t, New(Deps{Graph: g}), http.MethodGet, "/api/graph/report", "")

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
	})
}

func TestGetGraphNode(t *testing.T) {
	t.Run("passes id and returns detail", func(t *testing.T) {
		var gotID string
		g := &MockGraph{NodeFunc: func(_ context.Context, id string) (knowgraph.NodeDetail, error) {
			gotID = id
			return knowgraph.NodeDetail{LinksOut: []knowgraph.Neighbour{}}, nil
		}}
		rec := do(t, New(Deps{Graph: g}), http.MethodGet, "/api/graph/node?id=projects/a/memory/x.md", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "projects/a/memory/x.md", gotID)
		assert.Contains(t, rec.Body.String(), `"links_out":[]`)
	})

	t.Run("missing id is 422", func(t *testing.T) {
		g := &MockGraph{}
		rec := do(t, New(Deps{Graph: g}), http.MethodGet, "/api/graph/node", "")

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Empty(t, g.NodeCalls())
	})

	t.Run("not found is 404", func(t *testing.T) {
		g := &MockGraph{NodeFunc: func(_ context.Context, _ string) (knowgraph.NodeDetail, error) {
			return knowgraph.NodeDetail{}, domain.Error(domain.ErrNotFound, "no node")
		}}
		rec := do(t, New(Deps{Graph: g}), http.MethodGet, "/api/graph/node?id=x", "")

		assert.Equal(t, http.StatusNotFound, rec.Code)
	})

	t.Run("upstream error is 502", func(t *testing.T) {
		g := &MockGraph{NodeFunc: func(_ context.Context, _ string) (knowgraph.NodeDetail, error) {
			return knowgraph.NodeDetail{}, domain.Error(domain.ErrUpstream, "down")
		}}
		rec := do(t, New(Deps{Graph: g}), http.MethodGet, "/api/graph/node?id=x", "")

		assert.Equal(t, http.StatusBadGateway, rec.Code)
	})

	t.Run("own error is 500", func(t *testing.T) {
		g := &MockGraph{NodeFunc: func(_ context.Context, _ string) (knowgraph.NodeDetail, error) {
			return knowgraph.NodeDetail{}, assert.AnError
		}}
		rec := do(t, New(Deps{Graph: g}), http.MethodGet, "/api/graph/node?id=x", "")

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
	})
}

func TestGetGraphNodePage(t *testing.T) {
	t.Run("topic node returns the page json", func(t *testing.T) {
		parent := knowgraph.PageRef{ID: "topics/identity.md", Name: "identity", Description: "Identity"}
		g := &MockGraph{NodeFunc: func(_ context.Context, _ string) (knowgraph.NodeDetail, error) {
			return knowgraph.NodeDetail{
				LinksOut: []knowgraph.Neighbour{},
				Page: &knowgraph.TopicPage{
					Parent:   &parent,
					Related:  []knowgraph.PageRelation{{PageRef: knowgraph.PageRef{ID: "topics/terraform.md", Name: "terraform"}, Reason: "why"}},
					Facts:    []knowgraph.PageFact{{Text: "fact", Sources: []knowgraph.PageRef{{ID: "projects/HOME-dev-app/memory/x.md", Name: "x", Project: "HOME-dev-app"}}}},
					Children: []knowgraph.PageRef{},
					Notes:    []knowgraph.PageRef{},
				},
			}, nil
		}}
		rec := do(t, New(Deps{Graph: g}), http.MethodGet, "/api/graph/node?id=topics/keycloak.md", "")

		require.Equal(t, http.StatusOK, rec.Code)
		var body struct {
			Page json.RawMessage `json:"page"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.JSONEq(t, `{
			"parent":{"id":"topics/identity.md","name":"identity","project":"","description":"Identity"},
			"related":[{"id":"topics/terraform.md","name":"terraform","project":"","description":"","reason":"why"}],
			"facts":[{"text":"fact","sources":[{"id":"projects/HOME-dev-app/memory/x.md","name":"x","project":"HOME-dev-app","description":""}]}],
			"children":[],
			"notes":[]
		}`, string(body.Page))
	})

	t.Run("non topic node has no page key", func(t *testing.T) {
		g := &MockGraph{NodeFunc: func(_ context.Context, _ string) (knowgraph.NodeDetail, error) {
			return knowgraph.NodeDetail{LinksOut: []knowgraph.Neighbour{}}, nil
		}}
		rec := do(t, New(Deps{Graph: g}), http.MethodGet, "/api/graph/node?id=projects/a/memory/x.md", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.NotContains(t, rec.Body.String(), `"page"`)
	})
}
