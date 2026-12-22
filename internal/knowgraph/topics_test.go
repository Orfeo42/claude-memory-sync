package knowgraph

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/layout"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	topicApp          = layout.Note("HOME-dev-app", "keycloak-init-timeout.md")
	topicLib          = layout.Note("HOME-dev-lib", "m2m-audience-mapper.md")
	topicLoose        = layout.Note("HOME-dev-app", "loose.md")
	topicKeycloakFile = layout.Topic("keycloak")
	topicIdentityFile = layout.Topic("identity")
)

func topicFixture() map[string]string {
	return map[string]string{
		topicApp:   "---\nname: init\n---\nlinks [[m2m-audience-mapper]]\n",
		topicLib:   "---\nname: mapper\n---\nbody\n",
		topicLoose: "loose\n",
		topicKeycloakFile: "---\nname: keycloak\ndescription: Keycloak realms\ntype: topic\n---\n\nParent: [[identity]]\n\n## Entries\n\n" +
			"- " + topicApp + "\n- " + topicLib + "\n- " + layout.Note("HOME-dev-app", "gone.md") + "\n",
		topicIdentityFile:      "---\nname: identity\ndescription: Identity\ntype: topic\n---\n\n## Entries\n\n- " + topicApp + "\n",
		layout.Topic("orphan"): "---\nname: orphan\ndescription: x\ntype: topic\n---\n\nParent: [[missing]]\n\n## Entries\n\n- " + topicLib + "\n",
		layout.Topic("bad"):    "no frontmatter [[keycloak]]\n",
	}
}

func topicView(t *testing.T, filter Filter) (Graph, *Store) {
	t.Helper()
	ctx := t.Context()
	dir := newRepo(ctx, t)
	commit(ctx, t, dir, topicFixture())
	store := newStoreFor(t, dir)
	graph, err := store.View(ctx, filter)
	require.NoError(t, err)
	return graph, store
}

func TestClassifyTopic(t *testing.T) {
	t.Run("topic file", func(t *testing.T) {
		loc, ok := classify(topicKeycloakFile)
		require.True(t, ok)
		assert.Equal(t, location{id: topicKeycloakFile, kind: KindTopic}, loc)
	})

	t.Run("nested and non markdown ignored", func(t *testing.T) {
		_, ok := classify(layout.TopicsDir() + "/a/b.md")
		assert.False(t, ok)
		_, ok = classify(layout.TopicsDir() + "/a.txt")
		assert.False(t, ok)
	})
}

func TestExtractTopic(t *testing.T) {
	t.Run("parsed topic keeps members and parent", func(t *testing.T) {
		facts := extract(location{id: topicKeycloakFile, kind: KindTopic}, []byte(topicFixture()[topicKeycloakFile]), 0)
		assert.Equal(t, "keycloak", facts.Name)
		assert.Equal(t, "Keycloak realms", facts.Description)
		assert.Equal(t, "identity", facts.Parent)
		assert.Len(t, facts.Members, 3)
		assert.Empty(t, facts.Links)
	})

	t.Run("unparsable topic yields name only", func(t *testing.T) {
		facts := extract(location{id: layout.Topic("bad"), kind: KindTopic}, []byte("no frontmatter [[x]]\n"), 0)
		assert.Equal(t, "bad", facts.Name)
		assert.Empty(t, facts.Members)
		assert.Empty(t, facts.Links)
	})
}

func TestStoreViewTopics(t *testing.T) {
	graph, _ := topicView(t, Filter{})

	t.Run("topic node", func(t *testing.T) {
		node := nodeByID(t, graph, topicKeycloakFile)
		assert.Equal(t, KindTopic, node.Kind)
		assert.Equal(t, "keycloak", node.Name)
		assert.Equal(t, "Keycloak realms", node.Description)
		assert.Equal(t, "topic", node.Type)
		assert.Empty(t, node.Project)
		assert.Equal(t, 2, node.Members)
		assert.Equal(t, "identity", node.Parent)
	})

	t.Run("member edges", func(t *testing.T) {
		for _, member := range []string{topicApp, topicLib} {
			edges := edgesBetween(graph, topicKeycloakFile, member)
			require.Len(t, edges, 1)
			assert.Equal(t, EdgeTopic, edges[0].Kind)
			assert.Equal(t, ProvenanceExtracted, edges[0].Provenance)
			assert.False(t, edges[0].CrossProject)
		}
	})

	t.Run("parent edge", func(t *testing.T) {
		edges := edgesBetween(graph, topicKeycloakFile, topicIdentityFile)
		require.Len(t, edges, 1)
		assert.Equal(t, EdgeParent, edges[0].Kind)
		assert.Equal(t, ProvenanceExtracted, edges[0].Provenance)
	})

	t.Run("topics on member nodes sorted and non nil everywhere", func(t *testing.T) {
		assert.Equal(t, []string{"identity", "keycloak"}, nodeByID(t, graph, topicApp).Topics)
		assert.Equal(t, []string{"keycloak", "orphan"}, nodeByID(t, graph, topicLib).Topics)
		assert.Equal(t, []string{}, nodeByID(t, graph, topicLoose).Topics)
		assert.Equal(t, []string{}, nodeByID(t, graph, topicKeycloakFile).Topics)
		raw, err := json.Marshal(graph.Nodes)
		require.NoError(t, err)
		assert.NotContains(t, string(raw), `"topics":null`)
	})

	t.Run("topic ids parallel the topic slugs", func(t *testing.T) {
		assert.Equal(t, []string{topicIdentityFile, topicKeycloakFile}, nodeByID(t, graph, topicApp).TopicIDs)
		assert.Equal(t, []string{topicKeycloakFile, layout.Topic("orphan")}, nodeByID(t, graph, topicLib).TopicIDs)
		assert.Equal(t, []string{}, nodeByID(t, graph, topicLoose).TopicIDs)
		raw, err := json.Marshal(graph.Nodes)
		require.NoError(t, err)
		assert.NotContains(t, string(raw), `"topic_ids":null`)
	})

	t.Run("parent id only for an existing parent", func(t *testing.T) {
		assert.Equal(t, topicIdentityFile, nodeByID(t, graph, topicKeycloakFile).ParentID)
		assert.Empty(t, nodeByID(t, graph, layout.Topic("orphan")).ParentID)
		assert.Empty(t, nodeByID(t, graph, topicIdentityFile).ParentID)
	})

	t.Run("broken member and parent reported", func(t *testing.T) {
		assert.Contains(t, graph.BrokenLinks, BrokenLink{Source: topicKeycloakFile, Target: layout.Note("HOME-dev-app", "gone.md")})
		assert.Contains(t, graph.BrokenLinks, BrokenLink{Source: layout.Topic("orphan"), Target: layout.Topic("missing")})
		assert.Empty(t, edgesBetween(graph, layout.Topic("orphan"), layout.Topic("missing")))
		assert.Equal(t, 1, nodeByID(t, graph, topicKeycloakFile).BrokenLinks)
	})

	t.Run("unparsable topic has no members and no link edges", func(t *testing.T) {
		node := nodeByID(t, graph, layout.Topic("bad"))
		assert.Equal(t, "bad", node.Name)
		assert.Equal(t, 0, node.Members)
		for _, edge := range graph.Edges {
			assert.NotEqual(t, layout.Topic("bad"), edge.Source)
		}
	})

	t.Run("topic bodies yield no link edges", func(t *testing.T) {
		for _, edge := range graph.Edges {
			if edge.Kind == EdgeLink {
				assert.NotContains(t, edge.Source, layout.TopicsDir()+"/")
				assert.NotContains(t, edge.Target, layout.TopicsDir()+"/")
			}
		}
	})

	t.Run("degrees ignore topic edges", func(t *testing.T) {
		app := nodeByID(t, graph, topicApp)
		assert.Equal(t, 0, app.InDegree)
		assert.Equal(t, 1, app.OutDegree)
		lib := nodeByID(t, graph, topicLib)
		assert.Equal(t, 1, lib.InDegree)
		assert.True(t, nodeByID(t, graph, topicLoose).Orphan)
	})
}

func TestStoreViewTopicKinds(t *testing.T) {
	t.Run("kind topic filter", func(t *testing.T) {
		graph, _ := topicView(t, Filter{Kinds: []NodeKind{KindTopic}})
		assert.Len(t, graph.Nodes, 4)
		assert.Len(t, edgesBetween(graph, topicKeycloakFile, topicIdentityFile), 1)
	})
}

func TestStoreReportTopics(t *testing.T) {
	_, store := topicView(t, Filter{})
	report, err := store.Report(t.Context())
	require.NoError(t, err)

	t.Run("topics in hierarchy pre-order", func(t *testing.T) {
		assert.Equal(t, []TopicSummary{
			{ID: topicIdentityFile, Slug: "identity", Description: "Identity", Members: 1, Total: 2, Children: 1},
			{ID: topicKeycloakFile, Slug: "keycloak", Description: "Keycloak realms", Parent: "identity", Members: 2, Depth: 1, Total: 2},
			{ID: layout.Topic("orphan"), Slug: "orphan", Description: "x", Parent: "missing", Members: 1, Total: 1},
			{ID: layout.Topic("bad"), Slug: "bad"},
		}, report.Topics)
	})

	t.Run("untopiced per project", func(t *testing.T) {
		assert.Equal(t, []UntopicedCount{{Project: "HOME-dev-app", Count: 1}}, report.Untopiced)
		assert.Equal(t, 4, report.Counts.Topics)
		assert.Equal(t, 1, report.Counts.Untopiced)
	})

	t.Run("broken topic links in report", func(t *testing.T) {
		assert.Contains(t, report.BrokenLinks, BrokenLink{Source: topicKeycloakFile, Target: layout.Note("HOME-dev-app", "gone.md")})
	})
}

func TestStoreNodeTopic(t *testing.T) {
	_, store := topicView(t, Filter{})
	detail, err := store.Node(t.Context(), topicKeycloakFile)
	require.NoError(t, err)

	t.Run("links out are members and parent", func(t *testing.T) {
		got := map[string]EdgeKind{}
		for _, link := range detail.LinksOut {
			got[link.ID] = link.EdgeKind
		}
		assert.Equal(t, map[string]EdgeKind{topicApp: EdgeTopic, topicLib: EdgeTopic, topicIdentityFile: EdgeParent}, got)
		assert.Equal(t, topicFixture()[topicKeycloakFile], detail.Content)
		assert.Equal(t, []string{layout.Note("HOME-dev-app", "gone.md")}, detail.Broken)
	})
}

func TestStoreSnapshotTopicUpdate(t *testing.T) {
	ctx := t.Context()
	dir := newRepo(ctx, t)
	commit(ctx, t, dir, topicFixture())
	store := newStoreFor(t, dir)
	_, err := store.View(ctx, Filter{})
	require.NoError(t, err)

	t.Run("changed topic file picked up incrementally", func(t *testing.T) {
		commit(ctx, t, dir, map[string]string{topicIdentityFile: "---\nname: identity\ndescription: Identity\ntype: topic\n---\n\n## Entries\n\n- " + topicLoose + "\n"})
		graph, err := store.View(ctx, Filter{})
		require.NoError(t, err)
		assert.Equal(t, []string{"identity"}, nodeByID(t, graph, topicLoose).Topics)
		assert.Equal(t, []string{"keycloak"}, nodeByID(t, graph, topicApp).Topics)
	})

	t.Run("removed topic file drops node and membership", func(t *testing.T) {
		commit(ctx, t, dir, nil, topicKeycloakFile)
		graph, err := store.View(ctx, Filter{})
		require.NoError(t, err)
		for _, node := range graph.Nodes {
			assert.NotEqual(t, topicKeycloakFile, node.ID)
		}
		assert.Equal(t, []string{}, nodeByID(t, graph, topicApp).Topics)
	})
}

func TestStoreViewProjects(t *testing.T) {
	appProject := layout.ProjectDir("HOME-dev-app")
	libProject := layout.ProjectDir("HOME-dev-lib")

	t.Run("off by default", func(t *testing.T) {
		graph, _ := topicView(t, Filter{})
		for _, node := range graph.Nodes {
			assert.NotEqual(t, KindProject, node.Kind)
		}
		for _, edge := range graph.Edges {
			assert.NotEqual(t, EdgeProject, edge.Kind)
		}
	})

	t.Run("on adds nodes with members and edges", func(t *testing.T) {
		graph, _ := topicView(t, Filter{Projects: true})
		app := nodeByID(t, graph, appProject)
		assert.Equal(t, KindProject, app.Kind)
		assert.Equal(t, "HOME-dev-app", app.Name)
		assert.Equal(t, "HOME-dev-app", app.Project)
		assert.Empty(t, app.Type)
		assert.Equal(t, []string{}, app.Topics)
		assert.Equal(t, 2, app.Members)
		assert.Equal(t, 1, nodeByID(t, graph, libProject).Members)
		edges := edgesBetween(graph, appProject, topicApp)
		require.Len(t, edges, 1)
		assert.Equal(t, Edge{Source: appProject, Target: topicApp, Kind: EdgeProject, Provenance: ProvenanceExtracted}, edges[0])
		assert.Len(t, edgesBetween(graph, appProject, topicLoose), 1)
		assert.Len(t, edgesBetween(graph, libProject, topicLib), 1)
	})

	t.Run("nodes and edges stay sorted", func(t *testing.T) {
		graph, _ := topicView(t, Filter{Projects: true})
		assert.True(t, slices.IsSortedFunc(graph.Nodes, func(x, y Node) int { return strings.Compare(x.ID, y.ID) }))
		assert.True(t, slices.IsSortedFunc(graph.Edges, compareEdges))
	})

	t.Run("project filter keeps only that project", func(t *testing.T) {
		graph, _ := topicView(t, Filter{Projects: true, Project: "HOME-dev-lib"})
		nodeByID(t, graph, libProject)
		for _, node := range graph.Nodes {
			assert.NotEqual(t, appProject, node.ID)
		}
	})

	t.Run("kind filter without memory nodes adds no projects", func(t *testing.T) {
		graph, _ := topicView(t, Filter{Projects: true, Kinds: []NodeKind{KindTopic}})
		for _, node := range graph.Nodes {
			assert.NotEqual(t, KindProject, node.Kind)
		}
	})

	t.Run("kind project filter yields nothing", func(t *testing.T) {
		graph, _ := topicView(t, Filter{Projects: true, Kinds: []NodeKind{KindProject}})
		assert.Empty(t, graph.Nodes)
	})

	t.Run("report counts unchanged", func(t *testing.T) {
		_, store := topicView(t, Filter{Projects: true})
		report, err := store.Report(t.Context())
		require.NoError(t, err)
		plain, _ := topicView(t, Filter{})
		assert.Equal(t, len(plain.Nodes), report.Counts.Nodes)
		assert.Equal(t, len(plain.Edges), report.Counts.Edges)
	})
}

func TestStoreNodeProject(t *testing.T) {
	_, store := topicView(t, Filter{})

	t.Run("project detail lists its entries", func(t *testing.T) {
		detail, err := store.Node(t.Context(), layout.ProjectDir("HOME-dev-app"))
		require.NoError(t, err)
		assert.Equal(t, KindProject, detail.Node.Kind)
		assert.Equal(t, 2, detail.Node.Members)
		assert.Empty(t, detail.Content)
		assert.Equal(t, []Neighbour{}, detail.LinksIn)
		assert.Equal(t, []string{}, detail.Broken)
		require.Len(t, detail.LinksOut, 2)
		assert.Equal(t, topicApp, detail.LinksOut[0].ID)
		assert.Equal(t, topicLoose, detail.LinksOut[1].ID)
		assert.Equal(t, EdgeProject, detail.LinksOut[0].EdgeKind)
		assert.Equal(t, KindMemory, detail.LinksOut[0].Kind)
	})

	t.Run("unknown project is not found", func(t *testing.T) {
		_, err := store.Node(t.Context(), layout.ProjectDir("nope"))
		require.ErrorIs(t, err, domain.ErrNotFound)
	})
}
