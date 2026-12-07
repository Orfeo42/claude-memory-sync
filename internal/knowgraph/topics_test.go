package knowgraph

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"claude-memory-sync/internal/domain"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	topicApp          = "projects/HOME-dev-app/memory/keycloak-init-timeout.md"
	topicLib          = "projects/HOME-dev-lib/memory/m2m-audience-mapper.md"
	topicLoose        = "projects/HOME-dev-app/memory/loose.md"
	topicIndex        = "projects/HOME-dev-app/memory/MEMORY.md"
	topicKeycloakFile = "topics/keycloak.md"
	topicIdentityFile = "topics/identity.md"
)

func topicFixture() map[string]string {
	return map[string]string{
		topicApp:   "---\nname: init\n---\nlinks [[m2m-audience-mapper]]\n",
		topicLib:   "---\nname: mapper\n---\nbody\n",
		topicLoose: "loose\n",
		topicIndex: "# Index\n- [a](keycloak-init-timeout.md) x\n",
		topicKeycloakFile: "---\nname: keycloak\ndescription: Keycloak realms\nmetadata:\n  type: topic\n---\n\nParent: [[identity]]\n\n## Entries\n\n" +
			"- " + topicApp + "\n- " + topicLib + "\n- projects/HOME-dev-app/memory/gone.md\n",
		topicIdentityFile:  "---\nname: identity\ndescription: Identity\nmetadata:\n  type: topic\n---\n\n## Entries\n\n- " + topicApp + "\n",
		"topics/orphan.md": "---\nname: orphan\ndescription: x\nmetadata:\n  type: topic\n---\n\nParent: [[missing]]\n\n## Entries\n\n- " + topicLib + "\n",
		"topics/bad.md":    "no frontmatter [[keycloak]]\n",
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
		_, ok := classify("topics/a/b.md")
		assert.False(t, ok)
		_, ok = classify("topics/a.txt")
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
		facts := extract(location{id: "topics/bad.md", kind: KindTopic}, []byte("no frontmatter [[x]]\n"), 0)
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

	t.Run("broken member and parent reported", func(t *testing.T) {
		assert.Contains(t, graph.BrokenLinks, BrokenLink{Source: topicKeycloakFile, Target: "projects/HOME-dev-app/memory/gone.md"})
		assert.Contains(t, graph.BrokenLinks, BrokenLink{Source: "topics/orphan.md", Target: "topics/missing.md"})
		assert.Empty(t, edgesBetween(graph, "topics/orphan.md", "topics/missing.md"))
		assert.Equal(t, 1, nodeByID(t, graph, topicKeycloakFile).BrokenLinks)
	})

	t.Run("unparsable topic has no members and no link edges", func(t *testing.T) {
		node := nodeByID(t, graph, "topics/bad.md")
		assert.Equal(t, "bad", node.Name)
		assert.Equal(t, 0, node.Members)
		for _, edge := range graph.Edges {
			assert.NotEqual(t, "topics/bad.md", edge.Source)
		}
	})

	t.Run("topic bodies yield no link edges", func(t *testing.T) {
		for _, edge := range graph.Edges {
			if edge.Kind == EdgeLink {
				assert.NotContains(t, edge.Source, "topics/")
				assert.NotContains(t, edge.Target, "topics/")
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

func TestStoreViewIndexVisibility(t *testing.T) {
	t.Run("hidden by default with its edges", func(t *testing.T) {
		graph, _ := topicView(t, Filter{})
		for _, node := range graph.Nodes {
			assert.NotEqual(t, KindIndex, node.Kind)
		}
		for _, edge := range graph.Edges {
			assert.NotEqual(t, EdgeIndex, edge.Kind)
		}
	})

	t.Run("shown with index flag", func(t *testing.T) {
		graph, _ := topicView(t, Filter{Index: true})
		assert.Equal(t, KindIndex, nodeByID(t, graph, topicIndex).Kind)
		assert.Len(t, edgesBetween(graph, topicIndex, topicApp), 1)
	})

	t.Run("kind index implies shown", func(t *testing.T) {
		graph, _ := topicView(t, Filter{Kind: KindIndex})
		require.Len(t, graph.Nodes, 1)
		assert.Equal(t, topicIndex, graph.Nodes[0].ID)
	})

	t.Run("kind topic filter", func(t *testing.T) {
		graph, _ := topicView(t, Filter{Kind: KindTopic})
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
			{Slug: "identity", Description: "Identity", Members: 1, Total: 2, Children: 1},
			{Slug: "keycloak", Description: "Keycloak realms", Parent: "identity", Members: 2, Depth: 1, Total: 2},
			{Slug: "orphan", Description: "x", Parent: "missing", Members: 1, Total: 1},
			{Slug: "bad"},
		}, report.Topics)
	})

	t.Run("untopiced per project", func(t *testing.T) {
		assert.Equal(t, []UntopicedCount{{Project: "HOME-dev-app", Count: 1}}, report.Untopiced)
		assert.Equal(t, 4, report.Counts.Topics)
		assert.Equal(t, 1, report.Counts.Untopiced)
	})

	t.Run("broken topic links in report", func(t *testing.T) {
		assert.Contains(t, report.BrokenLinks, BrokenLink{Source: topicKeycloakFile, Target: "projects/HOME-dev-app/memory/gone.md"})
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
		assert.Equal(t, []string{"projects/HOME-dev-app/memory/gone.md"}, detail.Broken)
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
		commit(ctx, t, dir, map[string]string{topicIdentityFile: "---\nname: identity\ndescription: Identity\nmetadata:\n  type: topic\n---\n\n## Entries\n\n- " + topicLoose + "\n"})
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
	const appProject = "projects/HOME-dev-app"
	const libProject = "projects/HOME-dev-lib"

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
		graph, _ := topicView(t, Filter{Projects: true, Kind: KindTopic})
		for _, node := range graph.Nodes {
			assert.NotEqual(t, KindProject, node.Kind)
		}
	})

	t.Run("kind project filter yields nothing", func(t *testing.T) {
		graph, _ := topicView(t, Filter{Projects: true, Kind: KindProject})
		assert.Empty(t, graph.Nodes)
	})

	t.Run("report counts unchanged", func(t *testing.T) {
		_, store := topicView(t, Filter{Projects: true})
		report, err := store.Report(t.Context())
		require.NoError(t, err)
		plain, _ := topicView(t, Filter{Index: true})
		assert.Equal(t, len(plain.Nodes), report.Counts.Nodes)
		assert.Equal(t, len(plain.Edges), report.Counts.Edges)
	})
}

func TestStoreNodeProject(t *testing.T) {
	_, store := topicView(t, Filter{})

	t.Run("project detail lists its entries", func(t *testing.T) {
		detail, err := store.Node(t.Context(), "projects/HOME-dev-app")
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
		_, err := store.Node(t.Context(), "projects/nope")
		require.ErrorIs(t, err, domain.ErrNotFound)
	})
}
