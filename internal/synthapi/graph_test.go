package synthapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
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
		rec := do(t, New(Deps{Graph: g}), http.MethodGet, "/api/graph?project=p&kind=rule&type=feedback&orphans=true&broken=true", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, knowgraph.Filter{Project: "p", Kinds: []knowgraph.NodeKind{knowgraph.KindRule}, Type: "feedback", Orphans: true, Broken: true}, got)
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
		assert.Equal(t, []knowgraph.NodeKind{knowgraph.KindProject}, got.Kinds)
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
		assert.Equal(t, []knowgraph.NodeKind{knowgraph.KindTopic}, got.Kinds)
	})

	t.Run("comma separated kinds and the global project reach the filter", func(t *testing.T) {
		var got knowgraph.Filter
		g := &MockGraph{ViewFunc: func(_ context.Context, f knowgraph.Filter) (knowgraph.Graph, error) {
			got = f
			return knowgraph.Graph{}, nil
		}}
		rec := do(t, New(Deps{Graph: g}), http.MethodGet, "/api/graph?kind=memory,rule&project=%2Fglobal", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, knowgraph.Filter{Project: knowgraph.GlobalProject, Kinds: []knowgraph.NodeKind{knowgraph.KindMemory, knowgraph.KindRule}}, got)
	})

	t.Run("one unknown kind in a list is 422", func(t *testing.T) {
		g := &MockGraph{}
		rec := do(t, New(Deps{Graph: g}), http.MethodGet, "/api/graph?kind=rule,bogus", "")

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Empty(t, g.ViewCalls())
	})

	t.Run("comma separated edge kinds reach the filter", func(t *testing.T) {
		var got knowgraph.Filter
		g := &MockGraph{ViewFunc: func(_ context.Context, f knowgraph.Filter) (knowgraph.Graph, error) {
			got = f
			return knowgraph.Graph{}, nil
		}}
		rec := do(t, New(Deps{Graph: g}), http.MethodGet, "/api/graph?edge_kinds=link,topic,parent,related", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, []knowgraph.EdgeKind{knowgraph.EdgeLink, knowgraph.EdgeTopic, knowgraph.EdgeParent, knowgraph.EdgeRelated}, got.EdgeKinds)
	})

	t.Run("invalid edge kind is 422 and view not called", func(t *testing.T) {
		g := &MockGraph{}
		rec := do(t, New(Deps{Graph: g}), http.MethodGet, "/api/graph?edge_kinds=link,project", "")

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Empty(t, g.ViewCalls())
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

	t.Run("serialises promotion candidates", func(t *testing.T) {
		g := &MockGraph{ReportFunc: func(_ context.Context) (knowgraph.Overview, error) {
			return knowgraph.Overview{PromotionCandidates: []knowgraph.Hub{{NodeRef: knowgraph.NodeRef{ID: noteXPath, Name: "x", Project: "a", Kind: knowgraph.KindMemory}, InDegree: 3, LinkingProjects: 2, PromotionCandidate: true}}}, nil
		}}
		rec := do(t, New(Deps{Graph: g}), http.MethodGet, "/api/graph/report", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"promotion_candidates":[{"id":"`+noteXPath+`","name":"x","project":"a","kind":"memory","in_degree":3,"linking_projects":2,"promotion_candidate":true}]`)
	})

	t.Run("serialises usage fields", func(t *testing.T) {
		g := &MockGraph{ReportFunc: func(_ context.Context) (knowgraph.Overview, error) {
			return knowgraph.Overview{
				UsageSince:       "2026-01-01",
				Counts:           knowgraph.Counts{ForgetCandidates: 1},
				ForgetCandidates: []knowgraph.NodeRef{{ID: noteXPath, Name: "x", Project: "a", Kind: knowgraph.KindMemory}},
			}, nil
		}}
		rec := do(t, New(Deps{Graph: g}), http.MethodGet, "/api/graph/report", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"usage_since":"2026-01-01"`)
		assert.Contains(t, rec.Body.String(), `"forget_candidates":[{"id":"`+noteXPath+`"`)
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
		rec := do(t, New(Deps{Graph: g}), http.MethodGet, "/api/graph/node?id="+noteXPath, "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, noteXPath, gotID)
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
		parent := knowgraph.PageRef{ID: topicIdentityPath, Name: "identity", Description: "Identity"}
		g := &MockGraph{NodeFunc: func(_ context.Context, _ string) (knowgraph.NodeDetail, error) {
			return knowgraph.NodeDetail{
				LinksOut: []knowgraph.Neighbour{},
				Page: &knowgraph.TopicPage{
					Parent:   &parent,
					Related:  []knowgraph.PageRelation{{PageRef: knowgraph.PageRef{ID: topicTerraformPath, Name: "terraform"}, Reason: "why"}},
					Facts:    []knowgraph.PageFact{{Text: "fact", Sources: []knowgraph.PageRef{{ID: appNoteXPath, Name: "x", Project: "HOME-dev-app"}}}},
					Children: []knowgraph.PageRef{},
					Notes:    []knowgraph.PageRef{},
				},
			}, nil
		}}
		rec := do(t, New(Deps{Graph: g}), http.MethodGet, "/api/graph/node?id="+topicKeycloakPath, "")

		require.Equal(t, http.StatusOK, rec.Code)
		var body struct {
			Page json.RawMessage `json:"page"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.JSONEq(t, `{
			"parent":{"id":"`+topicIdentityPath+`","name":"identity","project":"","description":"Identity"},
			"related":[{"id":"`+topicTerraformPath+`","name":"terraform","project":"","description":"","reason":"why"}],
			"facts":[{"text":"fact","sources":[{"id":"`+appNoteXPath+`","name":"x","project":"HOME-dev-app","description":""}]}],
			"children":[],
			"notes":[]
		}`, string(body.Page))
	})

	t.Run("non topic node has no page key", func(t *testing.T) {
		g := &MockGraph{NodeFunc: func(_ context.Context, _ string) (knowgraph.NodeDetail, error) {
			return knowgraph.NodeDetail{LinksOut: []knowgraph.Neighbour{}}, nil
		}}
		rec := do(t, New(Deps{Graph: g}), http.MethodGet, "/api/graph/node?id="+noteXPath, "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.NotContains(t, rec.Body.String(), `"page"`)
	})
}

func TestSearchGraph(t *testing.T) {
	capture := func(got *knowgraph.SearchQuery) *MockGraph {
		return &MockGraph{SearchFunc: func(_ context.Context, q knowgraph.SearchQuery) (knowgraph.SearchResult, error) {
			*got = q
			return knowgraph.SearchResult{Total: 1, Projects: []string{"a"}, Nodes: []knowgraph.Node{}}, nil
		}}
	}

	t.Run("maps every body field and returns the result", func(t *testing.T) {
		var got knowgraph.SearchQuery
		body := `{"text":"git push","project":"a","kinds":["memory","topic"],"orphans":true,"broken":true,"sort":"uses","limit":10,"offset":20}`
		rec := do(t, New(Deps{Graph: capture(&got)}), http.MethodPost, "/api/graph/search", body)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, knowgraph.SearchQuery{
			Text: "git push", Project: "a", Kinds: []knowgraph.NodeKind{knowgraph.KindMemory, knowgraph.KindTopic},
			Orphans: true, Broken: true, Sort: knowgraph.SortUses, Limit: 10, Offset: 20,
		}, got)
		assert.Contains(t, rec.Body.String(), `"total":1,"projects":["a"],"nodes":[]`)
	})

	t.Run("empty body object gets the defaults", func(t *testing.T) {
		var got knowgraph.SearchQuery
		rec := do(t, New(Deps{Graph: capture(&got)}), http.MethodPost, "/api/graph/search", `{}`)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, knowgraph.SearchQuery{Sort: knowgraph.SortName, Limit: 50}, got)
	})

	invalid := map[string]string{
		"text too long":    `{"text":"` + strings.Repeat("a", 201) + `"}`,
		"project too long": `{"project":"` + strings.Repeat("a", 201) + `"}`,
		"project kind":     `{"kinds":["project"]}`,
		"unknown sort":     `{"sort":"bogus"}`,
		"limit zero":       `{"limit":0}`,
		"limit too high":   `{"limit":201}`,
		"negative offset":  `{"offset":-1}`,
	}
	for name, body := range invalid {
		t.Run(name+" is 422", func(t *testing.T) {
			g := &MockGraph{}
			rec := do(t, New(Deps{Graph: g}), http.MethodPost, "/api/graph/search", body)

			assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
			assert.Empty(t, g.SearchCalls())
		})
	}

	t.Run("own error is 500", func(t *testing.T) {
		g := &MockGraph{SearchFunc: func(_ context.Context, _ knowgraph.SearchQuery) (knowgraph.SearchResult, error) {
			return knowgraph.SearchResult{}, assert.AnError
		}}
		rec := do(t, New(Deps{Graph: g}), http.MethodPost, "/api/graph/search", `{}`)

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
	})
}

func TestGetGraphNeighbourhood(t *testing.T) {
	capture := func(gotID *string, gotDepth *int) *MockGraph {
		return &MockGraph{NeighbourhoodFunc: func(_ context.Context, id string, depth int) (knowgraph.Graph, error) {
			*gotID, *gotDepth = id, depth
			return knowgraph.Graph{BuiltFrom: "abc", Nodes: []knowgraph.Node{}}, nil
		}}
	}

	t.Run("passes id and depth and returns the graph", func(t *testing.T) {
		var id string
		var depth int
		rec := do(t, New(Deps{Graph: capture(&id, &depth)}), http.MethodGet, "/api/graph/neighbourhood?id="+noteXPath+"&depth=3", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, noteXPath, id)
		assert.Equal(t, 3, depth)
		assert.Contains(t, rec.Body.String(), `"built_from":"abc"`)
	})

	t.Run("depth defaults to one", func(t *testing.T) {
		var id string
		var depth int
		rec := do(t, New(Deps{Graph: capture(&id, &depth)}), http.MethodGet, "/api/graph/neighbourhood?id=x", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, 1, depth)
	})

	for _, query := range []string{"", "?id=x&depth=0", "?id=x&depth=4", "?id=x&depth=a"} {
		t.Run("invalid query "+query+" is 422", func(t *testing.T) {
			g := &MockGraph{}
			rec := do(t, New(Deps{Graph: g}), http.MethodGet, "/api/graph/neighbourhood"+query, "")

			assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
			assert.Empty(t, g.NeighbourhoodCalls())
		})
	}

	t.Run("not found is 404", func(t *testing.T) {
		g := &MockGraph{NeighbourhoodFunc: func(_ context.Context, _ string, _ int) (knowgraph.Graph, error) {
			return knowgraph.Graph{}, domain.Error(domain.ErrNotFound, "no node")
		}}
		rec := do(t, New(Deps{Graph: g}), http.MethodGet, "/api/graph/neighbourhood?id=x", "")

		assert.Equal(t, http.StatusNotFound, rec.Code)
	})
}
