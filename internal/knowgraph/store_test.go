package knowgraph

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitutil"
	"claude-memory-sync/internal/layout"
)

func TestStoreView(t *testing.T) {
	ctx := t.Context()
	dir := writeFixture(ctx, t)
	store := newStoreFor(t, dir)
	fixedNow := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	store.now = func() time.Time { return fixedNow }

	full, err := store.View(ctx, Filter{})
	require.NoError(t, err)

	t.Run("built from head and generated at from clock", func(t *testing.T) {
		head, err := gitutil.RunOutput(ctx, dir, "rev-parse", "HEAD")
		require.NoError(t, err)
		assert.Equal(t, head, full.BuiltFrom)
		assert.Equal(t, fixedNow, full.GeneratedAt)
	})

	t.Run("save creates parent dir", func(t *testing.T) {
		assert.FileExists(t, store.file)
	})

	t.Run("nodes sorted by id and ignored files absent", func(t *testing.T) {
		ids := make([]string, 0, len(full.Nodes))
		for _, node := range full.Nodes {
			ids = append(ids, node.ID)
		}
		expected := []string{
			layout.Instructions(), fixtureHelper, fixtureBetaRule, fixturePlainRule, fixtureSkill,
			fixtureA, fixtureB, fixtureC, fixtureD, fixtureBetaOnly, fixtureBetaDup, fixtureGammaDup,
		}
		slices.Sort(expected)
		assert.Equal(t, expected, ids)
	})

	t.Run("step 1 name match in own project", func(t *testing.T) {
		edges := edgesBetween(full, fixtureA, fixtureC)
		require.Len(t, edges, 1)
		assert.Equal(t, EdgeLink, edges[0].Kind)
		assert.Equal(t, ProvenanceExtracted, edges[0].Provenance)
		assert.False(t, edges[0].CrossProject)
		assert.False(t, edges[0].Ambiguous)
	})

	t.Run("step 2 stem match in own project incl heading form", func(t *testing.T) {
		edges := edgesBetween(full, fixtureA, fixtureB)
		require.Len(t, edges, 1)
		assert.False(t, edges[0].CrossProject)
	})

	t.Run("step 3 global name match", func(t *testing.T) {
		edges := edgesBetween(full, fixtureA, fixtureBetaRule)
		require.Len(t, edges, 1)
		assert.False(t, edges[0].CrossProject)
		assert.Len(t, edgesBetween(full, fixtureA, fixturePlainRule), 1)
	})

	t.Run("step 4 global stem match", func(t *testing.T) {
		edges := edgesBetween(full, fixtureA, fixtureHelper)
		require.Len(t, edges, 1)
		assert.False(t, edges[0].CrossProject)
	})

	t.Run("step 5 cross project match", func(t *testing.T) {
		edges := edgesBetween(full, fixtureA, fixtureBetaOnly)
		require.Len(t, edges, 1)
		assert.True(t, edges[0].CrossProject)
		assert.False(t, edges[0].Ambiguous)
	})

	t.Run("cross project by name from another project", func(t *testing.T) {
		edges := edgesBetween(full, fixtureBetaOnly, fixtureA)
		require.Len(t, edges, 1)
		assert.True(t, edges[0].CrossProject)
	})

	t.Run("global source resolves into projects as cross project", func(t *testing.T) {
		edges := edgesBetween(full, layout.Instructions(), fixtureA)
		require.Len(t, edges, 1)
		assert.True(t, edges[0].CrossProject)
	})

	t.Run("ambiguous match yields one edge per match", func(t *testing.T) {
		beta := edgesBetween(full, fixtureA, fixtureBetaDup)
		gamma := edgesBetween(full, fixtureA, fixtureGammaDup)
		require.Len(t, beta, 1)
		require.Len(t, gamma, 1)
		assert.True(t, beta[0].Ambiguous)
		assert.True(t, gamma[0].Ambiguous)
		assert.True(t, beta[0].CrossProject)
	})

	t.Run("self link ignored", func(t *testing.T) {
		assert.Empty(t, edgesBetween(full, fixtureA, fixtureA))
	})

	t.Run("fenced and inline code links ignored", func(t *testing.T) {
		for _, link := range full.BrokenLinks {
			assert.NotContains(t, []string{"fenced", "inline"}, link.Target)
		}
	})

	t.Run("broken links sorted by source and target", func(t *testing.T) {
		assert.Equal(t, []BrokenLink{
			{Source: fixtureA, Target: "nope"},
			{Source: fixturePlainRule, Target: "alpha-only"},
		}, full.BrokenLinks)
		assert.Equal(t, 1, nodeByID(t, full, fixtureA).BrokenLinks)
	})

	t.Run("orphan only memory without link edges", func(t *testing.T) {
		assert.True(t, nodeByID(t, full, fixtureD).Orphan)
		assert.False(t, nodeByID(t, full, fixtureA).Orphan)
		assert.False(t, nodeByID(t, full, fixturePlainRule).Orphan)
	})

	t.Run("degrees count link edges only", func(t *testing.T) {
		a := nodeByID(t, full, fixtureA)
		assert.Equal(t, 4, a.InDegree)
		assert.Equal(t, 8, a.OutDegree)
	})

	t.Run("promotion candidate needs two other projects", func(t *testing.T) {
		assert.True(t, nodeByID(t, full, fixtureA).PromotionCandidate)
		assert.False(t, nodeByID(t, full, fixtureB).PromotionCandidate)
		assert.False(t, nodeByID(t, full, fixtureBetaDup).PromotionCandidate)
	})

	t.Run("skill bytes sum all files and lines from the skill file", func(t *testing.T) {
		skill := nodeByID(t, full, fixtureSkill)
		assert.Equal(t, len(skillBody)+len(skillExtra), skill.Bytes)
		assert.Equal(t, 4, skill.Lines)
		assert.Equal(t, "Deploy Skill", skill.Name)
	})

	t.Run("rule scoped and fallback name", func(t *testing.T) {
		assert.True(t, nodeByID(t, full, fixtureBetaRule).Scoped)
		plain := nodeByID(t, full, fixturePlainRule)
		assert.False(t, plain.Scoped)
		assert.Equal(t, "plain", plain.Name)
		assert.Positive(t, plain.LastCommit)
	})

	t.Run("filter project", func(t *testing.T) {
		got, err := store.View(ctx, Filter{Project: "beta"})
		require.NoError(t, err)
		assert.Len(t, got.Nodes, 2)
		assert.Empty(t, got.Edges)
	})

	t.Run("filter kind rule", func(t *testing.T) {
		got, err := store.View(ctx, Filter{Kinds: []NodeKind{KindRule}})
		require.NoError(t, err)
		assert.Len(t, got.Nodes, 2)
		assert.Empty(t, got.Edges)
	})

	t.Run("filter kind memory in project keeps internal edges", func(t *testing.T) {
		got, err := store.View(ctx, Filter{Kinds: []NodeKind{KindMemory}, Project: "alpha"})
		require.NoError(t, err)
		assert.Len(t, got.Nodes, 4)
		assert.Len(t, got.Edges, 3)
		assert.Len(t, got.BrokenLinks, 1)
	})

	t.Run("filter type", func(t *testing.T) {
		got, err := store.View(ctx, Filter{Type: "feedback"})
		require.NoError(t, err)
		require.Len(t, got.Nodes, 1)
		assert.Equal(t, fixtureA, got.Nodes[0].ID)
		assert.Len(t, got.BrokenLinks, 1)
	})

	t.Run("filter orphans", func(t *testing.T) {
		got, err := store.View(ctx, Filter{Orphans: true})
		require.NoError(t, err)
		require.Len(t, got.Nodes, 1)
		assert.Equal(t, fixtureD, got.Nodes[0].ID)
		assert.Empty(t, got.BrokenLinks)
	})

	t.Run("filter broken", func(t *testing.T) {
		got, err := store.View(ctx, Filter{Broken: true})
		require.NoError(t, err)
		assert.Len(t, got.Nodes, 2)
		assert.Len(t, got.BrokenLinks, 2)
	})

	t.Run("filters combine", func(t *testing.T) {
		got, err := store.View(ctx, Filter{Project: "alpha", Orphans: true})
		require.NoError(t, err)
		assert.Len(t, got.Nodes, 1)
	})

	t.Run("edge kinds keep only those edges and every node", func(t *testing.T) {
		got, err := store.View(ctx, Filter{EdgeKinds: []EdgeKind{EdgeTopic}})
		require.NoError(t, err)
		assert.Len(t, got.Nodes, len(full.Nodes))
		assert.Empty(t, got.Edges)
		assert.NotNil(t, got.Edges)

		links, err := store.View(ctx, Filter{EdgeKinds: []EdgeKind{EdgeLink, EdgeParent}})
		require.NoError(t, err)
		assert.Equal(t, full.Edges, links.Edges)
	})

	t.Run("edge kinds also apply to project edges", func(t *testing.T) {
		got, err := store.View(ctx, Filter{Projects: true, EdgeKinds: []EdgeKind{EdgeLink}})
		require.NoError(t, err)
		assert.Equal(t, full.Edges, got.Edges)
		assert.Greater(t, len(got.Nodes), len(full.Nodes))
	})

	t.Run("connections count the whole graph whatever the filter", func(t *testing.T) {
		assert.Equal(t, 12, nodeByID(t, full, fixtureA).Connections)
		assert.Zero(t, nodeByID(t, full, fixtureD).Connections)

		got, err := store.View(ctx, Filter{Type: "feedback"})
		require.NoError(t, err)
		assert.Equal(t, 12, nodeByID(t, got, fixtureA).Connections)
	})

	t.Run("project node connections are its member count", func(t *testing.T) {
		got, err := store.View(ctx, Filter{Projects: true})
		require.NoError(t, err)
		assert.Equal(t, 4, nodeByID(t, got, layout.ProjectDir("alpha")).Connections)
	})
}

func TestStoreViewProjectFilter(t *testing.T) {
	ctx := t.Context()
	noteAlpha := layout.Note("alpha", "a.md")
	noteBeta := layout.Note("beta", "b.md")
	rule := layout.Rule("g.md")
	leaf := layout.Topic("leaf")
	mid := layout.Topic("mid")
	top := layout.Topic("top")
	other := layout.Topic("other")
	topicFile := func(name, parent string, members ...string) string {
		body := "---\nname: " + name + "\ndescription: x\ntype: topic\n---\n\n"
		if parent != "" {
			body += "Parent: [[" + parent + "]]\n\n"
		}
		body += "## Entries\n\n"
		entries := make([]string, 0, len(members))
		for _, member := range members {
			entries = append(entries, "- "+member+"\n")
		}
		return body + strings.Join(entries, "")
	}

	dir := newRepo(ctx, t)
	commit(ctx, t, dir, map[string]string{
		noteAlpha: "a\n",
		noteBeta:  "b\n",
		rule:      "---\nname: Global Rule\n---\nrule\n",
		leaf:      topicFile("leaf", "mid", noteAlpha),
		mid:       topicFile("mid", "top"),
		top:       topicFile("top", "", noteBeta),
		other:     topicFile("other", "", noteBeta),
	})
	store := newStoreFor(t, dir)
	view := func(t *testing.T, filter Filter) Graph {
		t.Helper()
		graph, err := store.View(ctx, filter)
		require.NoError(t, err)
		return graph
	}
	ids := func(graph Graph) []string {
		got := make([]string, 0, len(graph.Nodes))
		for _, node := range graph.Nodes {
			got = append(got, node.ID)
		}
		return got
	}

	t.Run("keeps direct topics, their parents and the edges between them", func(t *testing.T) {
		got := view(t, Filter{Project: "alpha"})
		assert.ElementsMatch(t, []string{noteAlpha, leaf, mid, top}, ids(got))
		assert.Len(t, edgesBetween(got, leaf, noteAlpha), 1)
		assert.Len(t, edgesBetween(got, leaf, mid), 1)
		assert.Len(t, edgesBetween(got, mid, top), 1)
		assert.Len(t, got.Edges, 3)
	})

	t.Run("kind filter without topic drops the topics", func(t *testing.T) {
		got := view(t, Filter{Project: "alpha", Kinds: []NodeKind{KindMemory}})
		assert.Equal(t, []string{noteAlpha}, ids(got))
	})

	t.Run("topic kind alone keeps the topics of the project files", func(t *testing.T) {
		got := view(t, Filter{Project: "alpha", Kinds: []NodeKind{KindTopic}})
		assert.ElementsMatch(t, []string{leaf, mid, top}, ids(got))
		assert.Len(t, got.Edges, 2)
	})

	t.Run("topic kind with a kind the project lacks still keeps the topics", func(t *testing.T) {
		got := view(t, Filter{Project: "alpha", Kinds: []NodeKind{KindTopic, KindRule}})
		assert.ElementsMatch(t, []string{leaf, mid, top}, ids(got))
	})

	t.Run("several kinds with topic keep the topics", func(t *testing.T) {
		got := view(t, Filter{Project: "alpha", Kinds: []NodeKind{KindMemory, KindTopic}})
		assert.Len(t, got.Nodes, 4)
	})

	t.Run("several kinds without a project", func(t *testing.T) {
		got := view(t, Filter{Kinds: []NodeKind{KindRule, KindMemory}})
		assert.ElementsMatch(t, []string{noteAlpha, noteBeta, rule}, ids(got))
	})

	t.Run("global project selects global files only", func(t *testing.T) {
		got := view(t, Filter{Project: GlobalProject})
		assert.Equal(t, []string{rule}, ids(got))
		assert.Empty(t, got.Nodes[0].Project)
	})

	t.Run("unknown project is empty", func(t *testing.T) {
		assert.Empty(t, view(t, Filter{Project: "nope"}).Nodes)
	})
}

func TestStoreViewEmptyRepo(t *testing.T) {
	ctx := t.Context()
	dir := newRepo(ctx, t)
	commit(ctx, t, dir, map[string]string{"README.md": "hello\n"})
	store := newStoreFor(t, dir)

	t.Run("view slices are non nil and marshal as arrays", func(t *testing.T) {
		graph, err := store.View(ctx, Filter{})
		require.NoError(t, err)
		assert.NotNil(t, graph.Nodes)
		assert.NotNil(t, graph.Edges)
		assert.NotNil(t, graph.BrokenLinks)
		raw, err := json.Marshal(graph)
		require.NoError(t, err)
		assert.NotContains(t, string(raw), "null")
	})

	t.Run("report slices are non nil", func(t *testing.T) {
		report, err := store.Report(ctx)
		require.NoError(t, err)
		assert.NotNil(t, report.Hubs)
		assert.NotNil(t, report.PromotionCandidates)
		assert.NotNil(t, report.Orphans)
		assert.NotNil(t, report.BrokenLinks)
		assert.NotNil(t, report.ForgetCandidates)
		assert.Equal(t, Counts{}, report.Counts)
	})
}

func TestStoreMissingRepo(t *testing.T) {
	ctx := t.Context()

	t.Run("missing work dir is not found", func(t *testing.T) {
		store := NewStore(filepath.Join(t.TempDir(), "missing"), filepath.Join(t.TempDir(), "g.json"), noUsage())
		_, err := store.View(ctx, Filter{})
		require.Error(t, err)
		assert.ErrorIs(t, err, domain.ErrNotFound)
	})

	t.Run("repo without commits is not found", func(t *testing.T) {
		store := newStoreFor(t, newRepo(ctx, t))
		_, err := store.Report(ctx)
		require.Error(t, err)
		assert.ErrorIs(t, err, domain.ErrNotFound)
	})
}

func TestStoreReport(t *testing.T) {
	ctx := t.Context()
	store := newStoreFor(t, writeFixture(ctx, t))

	report, err := store.Report(ctx)
	require.NoError(t, err)

	t.Run("counts", func(t *testing.T) {
		assert.Equal(t, Counts{Nodes: 12, Edges: 12, BrokenLinks: 2, Orphans: 1, Promotion: 1, Untopiced: 7}, report.Counts)
	})

	t.Run("hubs ordered by in degree then id with linking projects", func(t *testing.T) {
		require.Len(t, report.Hubs, 9)
		assert.Equal(t, fixtureA, report.Hubs[0].ID)
		assert.Equal(t, 4, report.Hubs[0].InDegree)
		assert.Equal(t, 2, report.Hubs[0].LinkingProjects)
		assert.Equal(t, slices.Min([]string{fixtureB, fixtureC, fixtureBetaRule, fixturePlainRule, fixtureHelper, fixtureBetaOnly, fixtureBetaDup, fixtureGammaDup}), report.Hubs[1].ID)
		assert.Equal(t, 1, report.Hubs[1].InDegree)
	})

	t.Run("hub promotion flag", func(t *testing.T) {
		assert.True(t, report.Hubs[0].PromotionCandidate)
		assert.False(t, report.Hubs[1].PromotionCandidate)
	})

	t.Run("orphans as refs", func(t *testing.T) {
		assert.Equal(t, []NodeRef{{ID: fixtureD, Name: "d", Project: "alpha", Kind: KindMemory}}, report.Orphans)
	})

	t.Run("promotion candidates match the count", func(t *testing.T) {
		require.Len(t, report.PromotionCandidates, report.Counts.Promotion)
		assert.Equal(t, report.Hubs[0], report.PromotionCandidates[0])
	})

	t.Run("promotion candidates are not cut at the hub limit", func(t *testing.T) {
		dir := newRepo(ctx, t)
		files := map[string]string{}
		for i := range 25 {
			name := "t" + string(rune('a'+i))
			files[layout.Note("p", name+".md")] = "x\n"
			files[layout.Note("q", "from-"+name+".md")] = "[[" + name + "]]\n"
			files[layout.Note("r", "from-"+name+".md")] = "[[" + name + "]]\n"
		}
		commit(ctx, t, dir, files)
		got, err := newStoreFor(t, dir).Report(ctx)
		require.NoError(t, err)
		assert.Len(t, got.Hubs, 20)
		assert.Len(t, got.PromotionCandidates, 25)
		assert.Equal(t, 25, got.Counts.Promotion)
	})

	t.Run("broken links listed", func(t *testing.T) {
		assert.Len(t, report.BrokenLinks, 2)
	})

	t.Run("hubs capped at twenty", func(t *testing.T) {
		dir := newRepo(ctx, t)
		files := map[string]string{}
		for i := range 25 {
			target := layout.Note("p", "t"+string(rune('a'+i))+".md")
			files[target] = "x\n"
			files[layout.Note("p", "s"+string(rune('a'+i))+".md")] = "[[t" + string(rune('a'+i)) + "]]\n"
		}
		commit(ctx, t, dir, files)
		got, err := newStoreFor(t, dir).Report(ctx)
		require.NoError(t, err)
		assert.Len(t, got.Hubs, 20)
	})
}

func TestStoreNode(t *testing.T) {
	ctx := t.Context()
	dir := writeFixture(ctx, t)
	store := newStoreFor(t, dir)

	t.Run("detail with neighbours and byte exact content", func(t *testing.T) {
		detail, err := store.Node(ctx, fixtureA)
		require.NoError(t, err)
		assert.Equal(t, fixtureA, detail.Node.ID)
		assert.Equal(t, fixtureFiles()[fixtureA], detail.Content)
		assert.Equal(t, []string{"nope"}, detail.Broken)

		inIDs := make([]string, 0, len(detail.LinksIn))
		for _, n := range detail.LinksIn {
			inIDs = append(inIDs, n.ID)
		}
		expectedIn := []string{layout.Instructions(), fixtureB, fixtureBetaOnly, fixtureGammaDup}
		slices.Sort(expectedIn)
		assert.Equal(t, expectedIn, inIDs)
		assert.Equal(t, EdgeLink, detail.LinksIn[0].EdgeKind)
		assert.Equal(t, ProvenanceExtracted, detail.LinksIn[0].Provenance)
		assert.Len(t, detail.LinksOut, 8)
	})

	t.Run("skill content is the skill file", func(t *testing.T) {
		detail, err := store.Node(ctx, fixtureSkill)
		require.NoError(t, err)
		assert.Equal(t, skillBody, detail.Content)
	})

	t.Run("slices non nil for isolated node", func(t *testing.T) {
		detail, err := store.Node(ctx, fixtureD)
		require.NoError(t, err)
		assert.NotNil(t, detail.LinksOut)
		assert.NotNil(t, detail.LinksIn)
		assert.NotNil(t, detail.Broken)
	})

	t.Run("unknown id is not found", func(t *testing.T) {
		_, err := store.Node(ctx, layout.Note("alpha", "zzz.md"))
		require.Error(t, err)
		assert.ErrorIs(t, err, domain.ErrNotFound)
	})
}

func TestStoreContentByteExact(t *testing.T) {
	ctx := t.Context()
	dir := newRepo(ctx, t)
	content := "no trailing newline é\r\n\x00end"
	commit(ctx, t, dir, map[string]string{layout.Note("p", "x.md"): content})

	detail, err := newStoreFor(t, dir).Node(ctx, layout.Note("p", "x.md"))
	require.NoError(t, err)
	assert.Equal(t, content, detail.Content)
	assert.Equal(t, 2, detail.Node.Lines)
	assert.Equal(t, len(content), detail.Node.Bytes)
}

func TestStoreSnapshotUpdate(t *testing.T) {
	ctx := t.Context()

	tamper := func(t *testing.T, store *Store, edit func(*snapshot)) {
		t.Helper()
		snap, ok := loadSnapshot(store.file)
		require.True(t, ok)
		edit(&snap)
		require.NoError(t, saveSnapshot(store.file, snap))
	}
	sentinel := func(snap *snapshot) {
		facts := snap.Files[fixtureC]
		facts.Description = "sentinel"
		snap.Files[fixtureC] = facts
	}

	t.Run("same head reuses snapshot", func(t *testing.T) {
		store := newStoreFor(t, writeFixture(ctx, t))
		_, err := store.View(ctx, Filter{})
		require.NoError(t, err)
		tamper(t, store, sentinel)

		graph, err := store.View(ctx, Filter{})
		require.NoError(t, err)
		assert.Equal(t, "sentinel", nodeByID(t, graph, fixtureC).Description)
	})

	t.Run("incremental handles modify add delete and skill sub file", func(t *testing.T) {
		dir := writeFixture(ctx, t)
		store := newStoreFor(t, dir)
		_, err := store.View(ctx, Filter{})
		require.NoError(t, err)
		tamper(t, store, sentinel)
		tamper(t, store, func(snap *snapshot) {
			facts := snap.Files[fixtureB]
			facts.LastCommit = 1
			snap.Files[fixtureB] = facts
		})

		head := commit(ctx, t, dir, map[string]string{
			fixtureA:                               fixtureFiles()[fixtureA] + "more [[d]]\n",
			layout.Note("alpha", "e.md"):           "[[d]]\n",
			layout.SkillFile("deploy", "more.txt"): "1234567890",
		}, fixtureC)

		graph, err := store.View(ctx, Filter{})
		require.NoError(t, err)
		assert.Equal(t, head, graph.BuiltFrom)
		assert.Len(t, edgesBetween(graph, fixtureA, fixtureD), 1)
		assert.Equal(t, 2, nodeByID(t, graph, fixtureD).InDegree)
		assert.Equal(t, layout.Note("alpha", "e.md"), nodeByID(t, graph, layout.Note("alpha", "e.md")).ID)
		assert.Equal(t, len(skillBody)+len(skillExtra)+10, nodeByID(t, graph, fixtureSkill).Bytes)
		assert.Positive(t, nodeByID(t, graph, fixtureA).LastCommit)
		assert.Equal(t, int64(1), nodeByID(t, graph, fixtureB).LastCommit)

		for _, node := range graph.Nodes {
			assert.NotEqual(t, fixtureC, node.ID)
		}
		snap, ok := loadSnapshot(store.file)
		require.True(t, ok)
		assert.Equal(t, head, snap.BuiltFrom)
		assert.NotContains(t, snap.Files, fixtureC)
	})

	t.Run("incremental keeps untouched facts", func(t *testing.T) {
		dir := writeFixture(ctx, t)
		store := newStoreFor(t, dir)
		_, err := store.View(ctx, Filter{})
		require.NoError(t, err)
		tamper(t, store, sentinel)
		commit(ctx, t, dir, map[string]string{fixtureD: "changed\n"})

		graph, err := store.View(ctx, Filter{})
		require.NoError(t, err)
		assert.Equal(t, "sentinel", nodeByID(t, graph, fixtureC).Description)
	})

	t.Run("skill sub file change alone re-extracts skill", func(t *testing.T) {
		dir := writeFixture(ctx, t)
		store := newStoreFor(t, dir)
		_, err := store.View(ctx, Filter{})
		require.NoError(t, err)

		commit(ctx, t, dir, map[string]string{layout.SkillFile("deploy", "extra.sh"): "1"})
		graph, err := store.View(ctx, Filter{})
		require.NoError(t, err)
		assert.Equal(t, len(skillBody)+1, nodeByID(t, graph, fixtureSkill).Bytes)
	})

	t.Run("format version mismatch rebuilds fully", func(t *testing.T) {
		store := newStoreFor(t, writeFixture(ctx, t))
		_, err := store.View(ctx, Filter{})
		require.NoError(t, err)
		tamper(t, store, sentinel)
		tamper(t, store, func(snap *snapshot) { snap.Version = FormatVersion + 1 })

		graph, err := store.View(ctx, Filter{})
		require.NoError(t, err)
		assert.Empty(t, nodeByID(t, graph, fixtureC).Description)
	})

	t.Run("unreadable snapshot rebuilds fully", func(t *testing.T) {
		store := newStoreFor(t, writeFixture(ctx, t))
		_, err := store.View(ctx, Filter{})
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(store.file, []byte("{not json"), 0o600))

		graph, err := store.View(ctx, Filter{})
		require.NoError(t, err)
		assert.Len(t, graph.Nodes, 12)
	})

	t.Run("built from not an ancestor rebuilds fully", func(t *testing.T) {
		dir := newRepo(ctx, t)
		first := commit(ctx, t, dir, fixtureFiles())
		commit(ctx, t, dir, map[string]string{layout.Note("alpha", "second.md"): "x\n"})
		store := newStoreFor(t, dir)
		_, err := store.View(ctx, Filter{})
		require.NoError(t, err)
		tamper(t, store, sentinel)

		require.NoError(t, gitutil.Run(ctx, dir, "reset", "-q", "--hard", first))
		head := commit(ctx, t, dir, map[string]string{layout.Note("alpha", "third.md"): "y\n"})

		graph, err := store.View(ctx, Filter{})
		require.NoError(t, err)
		assert.Equal(t, head, graph.BuiltFrom)
		assert.Empty(t, nodeByID(t, graph, fixtureC).Description)
		for _, node := range graph.Nodes {
			assert.NotEqual(t, layout.Note("alpha", "second.md"), node.ID)
		}
		assert.Equal(t, layout.Note("alpha", "third.md"), nodeByID(t, graph, layout.Note("alpha", "third.md")).ID)
	})

	t.Run("unknown built from rebuilds fully", func(t *testing.T) {
		store := newStoreFor(t, writeFixture(ctx, t))
		_, err := store.View(ctx, Filter{})
		require.NoError(t, err)
		tamper(t, store, sentinel)
		tamper(t, store, func(snap *snapshot) { snap.BuiltFrom = "0123456789012345678901234567890123456789" })

		graph, err := store.View(ctx, Filter{})
		require.NoError(t, err)
		assert.Empty(t, nodeByID(t, graph, fixtureC).Description)
	})

	t.Run("snapshot file holds facts not resolved graph", func(t *testing.T) {
		store := newStoreFor(t, writeFixture(ctx, t))
		_, err := store.View(ctx, Filter{})
		require.NoError(t, err)
		raw, err := os.ReadFile(store.file)
		require.NoError(t, err)
		var generic map[string]json.RawMessage
		require.NoError(t, json.Unmarshal(raw, &generic))
		assert.Contains(t, generic, "version")
		assert.Contains(t, generic, "built_from")
		assert.Contains(t, generic, "files")
		assert.NotContains(t, generic, "edges")
	})
}
