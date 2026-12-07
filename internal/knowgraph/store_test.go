package knowgraph

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitutil"
)

func TestStoreView(t *testing.T) {
	ctx := t.Context()
	dir := writeFixture(ctx, t)
	store := newStoreFor(t, dir)
	fixedNow := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	store.now = func() time.Time { return fixedNow }

	full, err := store.View(ctx, Filter{Index: true})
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
		assert.Equal(t, []string{
			"global/CLAUDE.md",
			"global/agents/helper.md",
			"global/rules/beta-rule.md",
			"global/rules/plain.md",
			fixtureSkill,
			fixtureIndex,
			fixtureA, fixtureB, fixtureC, fixtureD,
			"projects/beta/memory/beta-only.md",
			"projects/beta/memory/dup.md",
			"projects/gamma/memory/dup.md",
		}, ids)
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
		edges := edgesBetween(full, fixtureA, "global/rules/beta-rule.md")
		require.Len(t, edges, 1)
		assert.False(t, edges[0].CrossProject)
		assert.Len(t, edgesBetween(full, fixtureA, "global/rules/plain.md"), 1)
	})

	t.Run("step 4 global stem match", func(t *testing.T) {
		edges := edgesBetween(full, fixtureA, "global/agents/helper.md")
		require.Len(t, edges, 1)
		assert.False(t, edges[0].CrossProject)
	})

	t.Run("step 5 cross project match", func(t *testing.T) {
		edges := edgesBetween(full, fixtureA, "projects/beta/memory/beta-only.md")
		require.Len(t, edges, 1)
		assert.True(t, edges[0].CrossProject)
		assert.False(t, edges[0].Ambiguous)
	})

	t.Run("cross project by name from another project", func(t *testing.T) {
		edges := edgesBetween(full, "projects/beta/memory/beta-only.md", fixtureA)
		require.Len(t, edges, 1)
		assert.True(t, edges[0].CrossProject)
	})

	t.Run("global source resolves into projects as cross project", func(t *testing.T) {
		edges := edgesBetween(full, "global/CLAUDE.md", fixtureA)
		require.Len(t, edges, 1)
		assert.True(t, edges[0].CrossProject)
	})

	t.Run("ambiguous match yields one edge per match", func(t *testing.T) {
		beta := edgesBetween(full, fixtureA, "projects/beta/memory/dup.md")
		gamma := edgesBetween(full, fixtureA, "projects/gamma/memory/dup.md")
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
			{Source: "global/rules/plain.md", Target: "alpha-only"},
			{Source: fixtureA, Target: "nope"},
		}, full.BrokenLinks)
		assert.Equal(t, 1, nodeByID(t, full, fixtureA).BrokenLinks)
	})

	t.Run("index edges for existing targets", func(t *testing.T) {
		for _, target := range []string{fixtureA, fixtureB, fixtureC} {
			edges := edgesBetween(full, fixtureIndex, target)
			require.Len(t, edges, 1)
			assert.Equal(t, EdgeIndex, edges[0].Kind)
			assert.Equal(t, ProvenanceExtracted, edges[0].Provenance)
			assert.True(t, nodeByID(t, full, target).Indexed)
		}
		assert.False(t, nodeByID(t, full, fixtureD).Indexed)
	})

	t.Run("index gaps dangling and unindexed incl project without index", func(t *testing.T) {
		assert.Equal(t, []IndexGap{
			{Project: "alpha", Kind: GapDangling, Path: "projects/alpha/memory/gone.md"},
			{Project: "alpha", Kind: GapUnindexed, Path: fixtureD},
			{Project: "beta", Kind: GapUnindexed, Path: "projects/beta/memory/beta-only.md"},
			{Project: "beta", Kind: GapUnindexed, Path: "projects/beta/memory/dup.md"},
			{Project: "gamma", Kind: GapUnindexed, Path: "projects/gamma/memory/dup.md"},
		}, full.IndexGaps)
	})

	t.Run("orphan only memory without link edges", func(t *testing.T) {
		assert.True(t, nodeByID(t, full, fixtureD).Orphan)
		assert.False(t, nodeByID(t, full, fixtureA).Orphan)
		assert.False(t, nodeByID(t, full, "global/rules/plain.md").Orphan)
	})

	t.Run("degrees count link edges only", func(t *testing.T) {
		a := nodeByID(t, full, fixtureA)
		assert.Equal(t, 4, a.InDegree)
		assert.Equal(t, 8, a.OutDegree)
		assert.Equal(t, 0, nodeByID(t, full, fixtureIndex).OutDegree)
	})

	t.Run("promotion candidate needs two other projects", func(t *testing.T) {
		assert.True(t, nodeByID(t, full, fixtureA).PromotionCandidate)
		assert.False(t, nodeByID(t, full, fixtureB).PromotionCandidate)
		assert.False(t, nodeByID(t, full, "projects/beta/memory/dup.md").PromotionCandidate)
	})

	t.Run("skill bytes sum all files and lines from SKILL.md", func(t *testing.T) {
		skill := nodeByID(t, full, fixtureSkill)
		assert.Equal(t, len(skillBody)+len(skillExtra), skill.Bytes)
		assert.Equal(t, 4, skill.Lines)
		assert.Equal(t, "Deploy Skill", skill.Name)
	})

	t.Run("rule scoped and fallback name", func(t *testing.T) {
		assert.True(t, nodeByID(t, full, "global/rules/beta-rule.md").Scoped)
		plain := nodeByID(t, full, "global/rules/plain.md")
		assert.False(t, plain.Scoped)
		assert.Equal(t, "plain", plain.Name)
		assert.Positive(t, plain.LastCommit)
	})

	t.Run("filter project", func(t *testing.T) {
		got, err := store.View(ctx, Filter{Project: "beta"})
		require.NoError(t, err)
		assert.Len(t, got.Nodes, 2)
		assert.Empty(t, got.Edges)
		assert.Len(t, got.IndexGaps, 2)
	})

	t.Run("filter kind rule drops gaps", func(t *testing.T) {
		got, err := store.View(ctx, Filter{Kind: KindRule})
		require.NoError(t, err)
		assert.Len(t, got.Nodes, 2)
		assert.Empty(t, got.IndexGaps)
		assert.Empty(t, got.Edges)
	})

	t.Run("filter kind memory in project keeps internal edges and gaps", func(t *testing.T) {
		got, err := store.View(ctx, Filter{Kind: KindMemory, Project: "alpha"})
		require.NoError(t, err)
		assert.Len(t, got.Nodes, 4)
		assert.Len(t, got.Edges, 3)
		assert.Len(t, got.IndexGaps, 2)
		assert.Len(t, got.BrokenLinks, 1)
	})

	t.Run("filter kind index keeps all gaps", func(t *testing.T) {
		got, err := store.View(ctx, Filter{Kind: KindIndex})
		require.NoError(t, err)
		assert.Len(t, got.Nodes, 1)
		assert.Len(t, got.IndexGaps, 5)
	})

	t.Run("filter type drops gaps", func(t *testing.T) {
		got, err := store.View(ctx, Filter{Type: "feedback"})
		require.NoError(t, err)
		require.Len(t, got.Nodes, 1)
		assert.Equal(t, fixtureA, got.Nodes[0].ID)
		assert.Empty(t, got.IndexGaps)
		assert.Len(t, got.BrokenLinks, 1)
	})

	t.Run("filter orphans", func(t *testing.T) {
		got, err := store.View(ctx, Filter{Orphans: true})
		require.NoError(t, err)
		require.Len(t, got.Nodes, 1)
		assert.Equal(t, fixtureD, got.Nodes[0].ID)
		assert.Empty(t, got.IndexGaps)
		assert.Empty(t, got.BrokenLinks)
	})

	t.Run("filter broken", func(t *testing.T) {
		got, err := store.View(ctx, Filter{Broken: true})
		require.NoError(t, err)
		assert.Len(t, got.Nodes, 2)
		assert.Len(t, got.BrokenLinks, 2)
		assert.Empty(t, got.IndexGaps)
	})

	t.Run("filters combine", func(t *testing.T) {
		got, err := store.View(ctx, Filter{Project: "alpha", Orphans: true})
		require.NoError(t, err)
		assert.Len(t, got.Nodes, 1)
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
		assert.NotNil(t, graph.IndexGaps)
		raw, err := json.Marshal(graph)
		require.NoError(t, err)
		assert.NotContains(t, string(raw), "null")
	})

	t.Run("report slices are non nil", func(t *testing.T) {
		report, err := store.Report(ctx)
		require.NoError(t, err)
		assert.NotNil(t, report.Hubs)
		assert.NotNil(t, report.Orphans)
		assert.NotNil(t, report.BrokenLinks)
		assert.NotNil(t, report.IndexGaps)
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
		assert.Equal(t, Counts{Nodes: 13, Edges: 15, BrokenLinks: 2, Orphans: 1, Unindexed: 4, Dangling: 1, Promotion: 1, Untopiced: 7}, report.Counts)
	})

	t.Run("hubs ordered by in degree then id with linking projects", func(t *testing.T) {
		require.Len(t, report.Hubs, 9)
		assert.Equal(t, fixtureA, report.Hubs[0].ID)
		assert.Equal(t, 4, report.Hubs[0].InDegree)
		assert.Equal(t, 2, report.Hubs[0].LinkingProjects)
		assert.Equal(t, "global/agents/helper.md", report.Hubs[1].ID)
		assert.Equal(t, 1, report.Hubs[1].InDegree)
	})

	t.Run("hub promotion flag", func(t *testing.T) {
		assert.True(t, report.Hubs[0].PromotionCandidate)
		assert.False(t, report.Hubs[1].PromotionCandidate)
	})

	t.Run("orphans as refs", func(t *testing.T) {
		assert.Equal(t, []NodeRef{{ID: fixtureD, Name: "d", Project: "alpha", Kind: KindMemory}}, report.Orphans)
	})

	t.Run("broken links and gaps listed", func(t *testing.T) {
		assert.Len(t, report.BrokenLinks, 2)
		assert.Len(t, report.IndexGaps, 5)
	})

	t.Run("hubs capped at twenty", func(t *testing.T) {
		dir := newRepo(ctx, t)
		files := map[string]string{}
		for i := range 25 {
			target := "projects/p/memory/t" + string(rune('a'+i)) + ".md"
			files[target] = "x\n"
			files["projects/p/memory/s"+string(rune('a'+i))+".md"] = "[[t" + string(rune('a'+i)) + "]]\n"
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
		assert.Equal(t, []string{
			"global/CLAUDE.md", fixtureIndex, fixtureB,
			"projects/beta/memory/beta-only.md", "projects/gamma/memory/dup.md",
		}, inIDs)
		assert.Equal(t, EdgeIndex, detail.LinksIn[1].EdgeKind)
		assert.Equal(t, EdgeLink, detail.LinksIn[0].EdgeKind)
		assert.Equal(t, ProvenanceExtracted, detail.LinksIn[0].Provenance)
		assert.Len(t, detail.LinksOut, 8)
	})

	t.Run("index node lists index neighbours", func(t *testing.T) {
		detail, err := store.Node(ctx, fixtureIndex)
		require.NoError(t, err)
		require.Len(t, detail.LinksOut, 3)
		assert.Equal(t, EdgeIndex, detail.LinksOut[0].EdgeKind)
		assert.Equal(t, fixtureA, detail.LinksOut[0].ID)
		assert.Empty(t, detail.LinksIn)
	})

	t.Run("skill content is SKILL.md", func(t *testing.T) {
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
		_, err := store.Node(ctx, "projects/alpha/memory/zzz.md")
		require.Error(t, err)
		assert.ErrorIs(t, err, domain.ErrNotFound)
	})
}

func TestStoreContentByteExact(t *testing.T) {
	ctx := t.Context()
	dir := newRepo(ctx, t)
	content := "no trailing newline é\r\n\x00end"
	commit(ctx, t, dir, map[string]string{"projects/p/memory/x.md": content})

	detail, err := newStoreFor(t, dir).Node(ctx, "projects/p/memory/x.md")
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
			fixtureA:                        fixtureFiles()[fixtureA] + "more [[d]]\n",
			"projects/alpha/memory/e.md":    "[[d]]\n",
			"global/skills/deploy/more.txt": "1234567890",
		}, fixtureC)

		graph, err := store.View(ctx, Filter{})
		require.NoError(t, err)
		assert.Equal(t, head, graph.BuiltFrom)
		assert.Len(t, edgesBetween(graph, fixtureA, fixtureD), 1)
		assert.Equal(t, 2, nodeByID(t, graph, fixtureD).InDegree)
		assert.Equal(t, "projects/alpha/memory/e.md", nodeByID(t, graph, "projects/alpha/memory/e.md").ID)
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

		commit(ctx, t, dir, map[string]string{"global/skills/deploy/extra.sh": "1"})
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

		graph, err := store.View(ctx, Filter{Index: true})
		require.NoError(t, err)
		assert.Len(t, graph.Nodes, 13)
	})

	t.Run("built from not an ancestor rebuilds fully", func(t *testing.T) {
		dir := newRepo(ctx, t)
		first := commit(ctx, t, dir, fixtureFiles())
		commit(ctx, t, dir, map[string]string{"projects/alpha/memory/second.md": "x\n"})
		store := newStoreFor(t, dir)
		_, err := store.View(ctx, Filter{})
		require.NoError(t, err)
		tamper(t, store, sentinel)

		require.NoError(t, gitutil.Run(ctx, dir, "reset", "-q", "--hard", first))
		head := commit(ctx, t, dir, map[string]string{"projects/alpha/memory/third.md": "y\n"})

		graph, err := store.View(ctx, Filter{})
		require.NoError(t, err)
		assert.Equal(t, head, graph.BuiltFrom)
		assert.Empty(t, nodeByID(t, graph, fixtureC).Description)
		for _, node := range graph.Nodes {
			assert.NotEqual(t, "projects/alpha/memory/second.md", node.ID)
		}
		assert.Equal(t, "projects/alpha/memory/third.md", nodeByID(t, graph, "projects/alpha/memory/third.md").ID)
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
