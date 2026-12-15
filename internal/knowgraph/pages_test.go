package knowgraph

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/topics"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	pageApp       = layout.Note("HOME-dev-app", "keycloak-init-timeout.md")
	pageLib       = layout.Note("HOME-dev-lib", "m2m-audience-mapper.md")
	pageArchived  = layout.ArchivedNote("HOME-dev-app", "old-note.md")
	pageIdentity  = layout.Topic("identity")
	pageKeycloak  = layout.Topic("keycloak")
	pageTerraform = layout.Topic("terraform")
	pageLegacy    = layout.Topic("legacy")
	pageEmpty     = layout.Topic("empty")
	pageOneSided  = layout.Topic("one-sided")
	pageIndex     = layout.TopicsIndex()
)

func pageFixture() map[string]string {
	view := topics.View{}
	return map[string]string{
		pageApp:      "---\nname: init timeout\ndescription: the init timeout\n---\nbody\n",
		pageLib:      "---\nname: mapper\ndescription: audience mapper\n---\nbody\n",
		pageIdentity: string(topics.Topic{Slug: "identity", Description: "Identity"}.Render(view)),
		pageKeycloak: string(topics.Topic{
			Slug:        "keycloak",
			Description: "Keycloak realms",
			Parent:      "identity",
			Related:     []topics.Relation{{Slug: "terraform", Reason: "realms are resources"}, {Slug: "ghost", Reason: "gone"}},
			Facts: []topics.Fact{
				{Text: "A client needs a role and a mapper.", Sources: []string{pageApp, pageLib}},
				{Text: "Old fact.", Sources: []string{pageArchived}},
			},
		}.Render(topics.View{Notes: []topics.Ref{{Target: pageLib}, {Target: pageApp}, {Target: layout.Note("HOME-dev-app", "gone.md")}}})),
		pageTerraform: string(topics.Topic{
			Slug:        "terraform",
			Description: "Terraform",
			Related:     []topics.Relation{{Slug: "keycloak", Reason: "realms are resources"}},
		}.Render(view)),
		layout.Topic("keycloak-orgs"): string(topics.Topic{Slug: "keycloak-orgs", Description: "Organizations", Parent: "keycloak"}.Render(view)),
		layout.Topic("keycloak-a"):    string(topics.Topic{Slug: "keycloak-a", Description: "A", Parent: "keycloak"}.Render(view)),
		pageOneSided: string(topics.Topic{
			Slug:        "one-sided",
			Description: "One sided",
			Related:     []topics.Relation{{Slug: "identity", Reason: "only here"}},
		}.Render(view)),
		pageEmpty: string(topics.Topic{Slug: "empty", Description: "Empty"}.Render(view)),
		pageLegacy: "---\nname: legacy\ndescription: Legacy\ntype: topic\n---\n\nParent: [[identity]]\n\n## Entries\n\n- " +
			pageApp + "\n- " + pageLib + "\n",
		pageIndex: "# Topics\n\n- [[nowhere]]\n- [[keycloak]]\n",
	}
}

func pageStore(t *testing.T) *Store {
	t.Helper()
	ctx := t.Context()
	dir := newRepo(ctx, t)
	commit(ctx, t, dir, pageFixture())
	return newStoreFor(t, dir)
}

func TestClassifyIndexFile(t *testing.T) {
	t.Run("generated index is not a topic", func(t *testing.T) {
		_, ok := classify(pageIndex)
		assert.False(t, ok)
	})
}

func TestStoreViewIndexFileIgnored(t *testing.T) {
	graph, err := pageStore(t).View(t.Context(), Filter{})
	require.NoError(t, err)

	t.Run("no node", func(t *testing.T) {
		for _, node := range graph.Nodes {
			assert.NotEqual(t, pageIndex, node.ID)
		}
	})

	t.Run("no edge or broken link", func(t *testing.T) {
		for _, edge := range graph.Edges {
			assert.NotEqual(t, pageIndex, edge.Source)
			assert.NotEqual(t, pageIndex, edge.Target)
		}
		for _, link := range graph.BrokenLinks {
			assert.NotEqual(t, pageIndex, link.Source)
			assert.NotEqual(t, "nowhere", link.Target)
		}
	})

	t.Run("no orphan", func(t *testing.T) {
		for _, node := range graph.Nodes {
			assert.False(t, node.Orphan && node.Kind == KindTopic)
		}
	})
}

func TestBuildGraphRelated(t *testing.T) {
	graph, err := pageStore(t).View(t.Context(), Filter{})
	require.NoError(t, err)

	t.Run("symmetric relation emitted once with reason from the smaller id", func(t *testing.T) {
		edges := edgesBetween(graph, pageKeycloak, pageTerraform)
		require.Len(t, edges, 1)
		assert.Equal(t, EdgeRelated, edges[0].Kind)
		assert.Equal(t, "realms are resources", edges[0].Reason)
		assert.Empty(t, edgesBetween(graph, pageTerraform, pageKeycloak))
	})

	t.Run("relation stored on one side only is emitted", func(t *testing.T) {
		edges := edgesBetween(graph, pageIdentity, pageOneSided)
		require.Len(t, edges, 1)
		assert.Equal(t, "only here", edges[0].Reason)
	})

	t.Run("relation to a missing topic is a broken link and no edge", func(t *testing.T) {
		assert.Contains(t, graph.BrokenLinks, BrokenLink{Source: pageKeycloak, Target: layout.Topic("ghost")})
		assert.Empty(t, edgesBetween(graph, pageKeycloak, layout.Topic("ghost")))
	})

	t.Run("other edge kinds carry no reason", func(t *testing.T) {
		for _, edge := range graph.Edges {
			if edge.Kind != EdgeRelated {
				assert.Empty(t, edge.Reason)
			}
		}
	})

	t.Run("degrees flags depth and total are unchanged", func(t *testing.T) {
		terraform := nodeByID(t, graph, pageTerraform)
		assert.Equal(t, 0, terraform.InDegree)
		assert.Equal(t, 0, terraform.OutDegree)
		assert.Equal(t, 0, terraform.Depth)
		assert.Equal(t, 0, terraform.Total)
		assert.Equal(t, 0, terraform.Children)
		keycloak := nodeByID(t, graph, pageKeycloak)
		assert.Equal(t, 1, keycloak.Depth)
		assert.Equal(t, 2, keycloak.Total)
		assert.Equal(t, 2, keycloak.Children)
		assert.False(t, keycloak.Orphan)
		assert.False(t, keycloak.PromotionCandidate)
	})

	t.Run("report hubs ignore related edges", func(t *testing.T) {
		report, err := pageStore(t).Report(t.Context())
		require.NoError(t, err)
		assert.Empty(t, report.Hubs)
		for _, orphan := range report.Orphans {
			assert.NotEqual(t, KindTopic, orphan.Kind)
		}
	})

	t.Run("reason is omitted from json when empty", func(t *testing.T) {
		raw, err := json.Marshal(Edge{Kind: EdgeLink})
		require.NoError(t, err)
		assert.NotContains(t, string(raw), "reason")
	})
}

func TestLoadSnapshotVersion(t *testing.T) {
	t.Run("snapshot of the previous format is rebuilt", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "graph.json")
		old := `{"version":2,"built_from":"abc","files":{layout.TopicsIndex():{"kind":"topic","name":"INDEX"}}}`
		require.NoError(t, os.WriteFile(file, []byte(old), 0o600))

		_, ok := loadSnapshot(file)
		assert.False(t, ok)
	})
}

func TestStoreNodePage(t *testing.T) {
	store := pageStore(t)
	detail, err := store.Node(t.Context(), pageKeycloak)
	require.NoError(t, err)
	require.NotNil(t, detail.Page)
	page := *detail.Page

	t.Run("parent", func(t *testing.T) {
		require.NotNil(t, page.Parent)
		assert.Equal(t, PageRef{ID: pageIdentity, Name: "identity", Description: "Identity"}, *page.Parent)
	})

	t.Run("related with reasons and a missing target", func(t *testing.T) {
		assert.Equal(t, []PageRelation{
			{PageRef: PageRef{ID: layout.Topic("ghost"), Name: "ghost"}, Reason: "gone"},
			{PageRef: PageRef{ID: pageTerraform, Name: "terraform", Description: "Terraform"}, Reason: "realms are resources"},
		}, page.Related)
	})

	t.Run("facts with sources including a missing one", func(t *testing.T) {
		require.Len(t, page.Facts, 2)
		assert.Equal(t, "A client needs a role and a mapper.", page.Facts[0].Text)
		assert.Equal(t, []PageRef{
			{ID: pageApp, Name: "init timeout", Project: "HOME-dev-app", Description: "the init timeout"},
			{ID: pageLib, Name: "mapper", Project: "HOME-dev-lib", Description: "audience mapper"},
		}, page.Facts[0].Sources)
		assert.Equal(t, []PageRef{{ID: pageArchived, Name: "old-note"}}, page.Facts[1].Sources)
	})

	t.Run("children from parent edges sorted by slug", func(t *testing.T) {
		assert.Equal(t, []PageRef{
			{ID: layout.Topic("keycloak-a"), Name: "keycloak-a", Description: "A"},
			{ID: layout.Topic("keycloak-orgs"), Name: "keycloak-orgs", Description: "Organizations"},
		}, page.Children)
	})

	t.Run("notes sorted by id including a missing one", func(t *testing.T) {
		assert.Equal(t, []PageRef{
			{ID: layout.Note("HOME-dev-app", "gone.md"), Name: "gone"},
			{ID: pageApp, Name: "init timeout", Project: "HOME-dev-app", Description: "the init timeout"},
			{ID: pageLib, Name: "mapper", Project: "HOME-dev-lib", Description: "audience mapper"},
		}, page.Notes)
	})
}

func TestStoreNodePageShapes(t *testing.T) {
	store := pageStore(t)

	t.Run("empty page has empty arrays and no parent", func(t *testing.T) {
		detail, err := store.Node(t.Context(), pageEmpty)
		require.NoError(t, err)
		require.NotNil(t, detail.Page)
		assert.Nil(t, detail.Page.Parent)
		raw, err := json.Marshal(detail.Page)
		require.NoError(t, err)
		assert.JSONEq(t, `{"related":[],"facts":[],"children":[],"notes":[]}`, string(raw))
	})

	t.Run("old format topic still yields notes and a page", func(t *testing.T) {
		detail, err := store.Node(t.Context(), pageLegacy)
		require.NoError(t, err)
		require.NotNil(t, detail.Page)
		require.NotNil(t, detail.Page.Parent)
		assert.Equal(t, "identity", detail.Page.Parent.Name)
		assert.Equal(t, 2, detail.Node.Members)
		assert.Len(t, detail.Page.Notes, 2)
		assert.Empty(t, detail.Page.Facts)
	})

	t.Run("non topic node has no page", func(t *testing.T) {
		detail, err := store.Node(t.Context(), pageApp)
		require.NoError(t, err)
		assert.Nil(t, detail.Page)
		raw, err := json.Marshal(detail)
		require.NoError(t, err)
		assert.NotContains(t, string(raw), `"page"`)
	})

	t.Run("unparsable topic gets an empty page", func(t *testing.T) {
		ctx := t.Context()
		dir := newRepo(ctx, t)
		commit(ctx, t, dir, map[string]string{layout.Topic("bad"): "no frontmatter\n"})
		detail, err := newStoreFor(t, dir).Node(ctx, layout.Topic("bad"))
		require.NoError(t, err)
		require.NotNil(t, detail.Page)
		assert.Empty(t, detail.Page.Notes)
		assert.NotNil(t, detail.Page.Facts)
	})
}
