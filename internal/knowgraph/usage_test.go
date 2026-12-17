package knowgraph

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/frontmatter"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/usage"
)

var usageNow = time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

func candidateNode(id string) Node {
	return Node{ID: id, Kind: KindMemory, Type: "project", LastCommit: usageNow.AddDate(0, 0, -200).Unix()}
}

func completeTotals() usage.Totals {
	return usage.Totals{Since: "2026-01-01", Paths: map[string]usage.PathUsage{}}
}

func usageSource(totals usage.Totals, err error) *MockUsageSource {
	return &MockUsageSource{LoadFunc: func(context.Context, time.Time, int) (usage.Totals, error) {
		return totals, err
	}}
}

func futureStore(t *testing.T, dir string, source UsageSource) *Store {
	t.Helper()
	store := newStoreFor(t, dir)
	store.usage = source
	store.now = func() time.Time { return time.Now().AddDate(0, 0, 200) }
	return store
}

func TestForgetCandidates(t *testing.T) {
	t.Run("old unused unlinked memory is a candidate", func(t *testing.T) {
		got := forgetCandidates([]Node{candidateNode(layout.Note("a", "x.md"))}, completeTotals(), usageNow)
		require.Len(t, got, 1)
	})

	t.Run("no candidates while usage data is younger than the window", func(t *testing.T) {
		totals := usage.Totals{Since: "2026-03-04", Paths: map[string]usage.PathUsage{}}
		assert.Empty(t, forgetCandidates([]Node{candidateNode(layout.Note("a", "x.md"))}, totals, usageNow))
	})

	t.Run("candidates when usage data is exactly as old as the window", func(t *testing.T) {
		totals := usage.Totals{Since: "2026-03-03", Paths: map[string]usage.PathUsage{}}
		assert.Len(t, forgetCandidates([]Node{candidateNode(layout.Note("a", "x.md"))}, totals, usageNow), 1)
	})

	t.Run("no candidates without any usage file", func(t *testing.T) {
		assert.Empty(t, forgetCandidates([]Node{candidateNode(layout.Note("a", "x.md"))}, usage.Totals{}, usageNow))
	})

	t.Run("used node is not a candidate", func(t *testing.T) {
		node := candidateNode(layout.Note("a", "x.md"))
		node.Uses = 1
		assert.Empty(t, forgetCandidates([]Node{node}, completeTotals(), usageNow))
	})

	t.Run("feedback type is not a candidate", func(t *testing.T) {
		node := candidateNode(layout.Note("a", "x.md"))
		node.Type = "feedback"
		assert.Empty(t, forgetCandidates([]Node{node}, completeTotals(), usageNow))
	})

	t.Run("unknown type is not a candidate", func(t *testing.T) {
		node := candidateNode(layout.Note("a", "x.md"))
		node.Type = frontmatter.TypeUnknown
		assert.Empty(t, forgetCandidates([]Node{node}, completeTotals(), usageNow))
	})

	t.Run("inbound link keeps the node", func(t *testing.T) {
		node := candidateNode(layout.Note("a", "x.md"))
		node.InDegree = 1
		assert.Empty(t, forgetCandidates([]Node{node}, completeTotals(), usageNow))
	})

	t.Run("recent commit keeps the node", func(t *testing.T) {
		node := candidateNode(layout.Note("a", "x.md"))
		node.LastCommit = usageNow.AddDate(0, 0, -89).Unix()
		assert.Empty(t, forgetCandidates([]Node{node}, completeTotals(), usageNow))
	})

	t.Run("non memory kinds are never candidates", func(t *testing.T) {
		rule := candidateNode(layout.Rule("r.md"))
		rule.Kind = KindRule
		skill := candidateNode(layout.Skill("s"))
		skill.Kind = KindSkill
		assert.Empty(t, forgetCandidates([]Node{rule, skill}, completeTotals(), usageNow))
	})

	t.Run("sorted by oldest commit then id", func(t *testing.T) {
		older := candidateNode(layout.Note("a", "z.md"))
		older.LastCommit -= 1000
		tieB := candidateNode(layout.Note("a", "b.md"))
		tieA := candidateNode(layout.Note("a", "a.md"))

		got := forgetCandidates([]Node{tieB, older, tieA}, completeTotals(), usageNow)
		require.Len(t, got, 3)
		assert.Equal(t, []string{older.ID, tieA.ID, tieB.ID}, []string{got[0].ID, got[1].ID, got[2].ID})
	})
}

func TestOverlayUsage(t *testing.T) {
	ctx := t.Context()
	dir := writeFixture(ctx, t)
	totals := usage.Totals{Since: "2020-01-01", Paths: map[string]usage.PathUsage{
		fixtureSkill: {Uses: 3, LastUsed: "2026-05-01"},
		fixtureD:     {Uses: 0, LastUsed: "2025-01-01"},
	}}

	t.Run("view nodes carry uses and last used", func(t *testing.T) {
		graph, err := futureStore(t, dir, usageSource(totals, nil)).View(ctx, Filter{})
		require.NoError(t, err)
		skill := nodeByID(t, graph, fixtureSkill)
		assert.Equal(t, 3, skill.Uses)
		assert.Equal(t, "2026-05-01", skill.LastUsed)
		assert.Equal(t, "2025-01-01", nodeByID(t, graph, fixtureD).LastUsed)
		assert.Zero(t, nodeByID(t, graph, fixtureA).Uses)
	})

	t.Run("node detail carries uses", func(t *testing.T) {
		detail, err := futureStore(t, dir, usageSource(totals, nil)).Node(ctx, fixtureSkill)
		require.NoError(t, err)
		assert.Equal(t, 3, detail.Node.Uses)
	})

	t.Run("usage is passed the store clock and the window", func(t *testing.T) {
		source := usageSource(totals, nil)
		store := futureStore(t, dir, source)
		fixed := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
		store.now = func() time.Time { return fixed }

		_, err := store.View(ctx, Filter{})
		require.NoError(t, err)
		require.Len(t, source.LoadCalls(), 1)
		assert.Equal(t, fixed, source.LoadCalls()[0].Now)
		assert.Equal(t, UsageWindowDays, source.LoadCalls()[0].WindowDays)
	})

	t.Run("persisted snapshot stays free of usage", func(t *testing.T) {
		store := futureStore(t, dir, usageSource(totals, nil))
		_, err := store.View(ctx, Filter{})
		require.NoError(t, err)
		snap, ok := loadSnapshot(store.file)
		require.True(t, ok)
		raw, err := json.Marshal(snap)
		require.NoError(t, err)
		assert.NotContains(t, string(raw), "2026-05-01")
	})

	t.Run("usage failure serves the graph without usage", func(t *testing.T) {
		store := futureStore(t, dir, usageSource(usage.Totals{}, errors.New("boom")))

		graph, err := store.View(ctx, Filter{})
		require.NoError(t, err)
		assert.Zero(t, nodeByID(t, graph, fixtureSkill).Uses)

		report, err := store.Report(ctx)
		require.NoError(t, err)
		assert.Empty(t, report.UsageSince)
		assert.Empty(t, report.ForgetCandidates)
		assert.Zero(t, report.Counts.ForgetCandidates)
	})
}

func TestStoreReportForget(t *testing.T) {
	ctx := t.Context()

	t.Run("candidates, since and json shape", func(t *testing.T) {
		dir := writeFixture(ctx, t)
		report, err := futureStore(t, dir, usageSource(usage.Totals{Since: "2020-01-01", Paths: map[string]usage.PathUsage{}}, nil)).Report(ctx)
		require.NoError(t, err)

		assert.Equal(t, "2020-01-01", report.UsageSince)
		assert.Equal(t, 1, report.Counts.ForgetCandidates)
		assert.Equal(t, []NodeRef{{ID: fixtureD, Name: "d", Project: "alpha", Kind: KindMemory}}, report.ForgetCandidates)

		raw, err := json.Marshal(report)
		require.NoError(t, err)
		assert.Contains(t, string(raw), `"usage_since":"2020-01-01"`)
	})

	t.Run("used candidate drops out", func(t *testing.T) {
		dir := writeFixture(ctx, t)
		totals := usage.Totals{Since: "2020-01-01", Paths: map[string]usage.PathUsage{fixtureD: {Uses: 1, LastUsed: "2026-01-01"}}}
		report, err := futureStore(t, dir, usageSource(totals, nil)).Report(ctx)
		require.NoError(t, err)
		assert.Empty(t, report.ForgetCandidates)
		assert.NotNil(t, report.ForgetCandidates)
	})

	t.Run("young usage data yields no candidates but reports since", func(t *testing.T) {
		dir := writeFixture(ctx, t)
		since := time.Now().AddDate(0, 0, 200-10).Format(usage.DayLayout)
		report, err := futureStore(t, dir, usageSource(usage.Totals{Since: since, Paths: map[string]usage.PathUsage{}}, nil)).Report(ctx)
		require.NoError(t, err)
		assert.Equal(t, since, report.UsageSince)
		assert.Empty(t, report.ForgetCandidates)
		assert.Zero(t, report.Counts.ForgetCandidates)
	})

	t.Run("list capped at fifty while count is the total", func(t *testing.T) {
		dir := newRepo(ctx, t)
		files := map[string]string{}
		for i := range 55 {
			files[layout.Note("p", fmt.Sprintf("m%02d.md", i))] = "x\n"
		}
		commit(ctx, t, dir, files)

		report, err := futureStore(t, dir, usageSource(usage.Totals{Since: "2020-01-01", Paths: map[string]usage.PathUsage{}}, nil)).Report(ctx)
		require.NoError(t, err)
		assert.Equal(t, 55, report.Counts.ForgetCandidates)
		require.Len(t, report.ForgetCandidates, 50)
		assert.Equal(t, layout.Note("p", "m00.md"), report.ForgetCandidates[0].ID)
	})
}

func TestStoreForgetCandidates(t *testing.T) {
	ctx := t.Context()

	t.Run("returns candidates when usage covers the window", func(t *testing.T) {
		dir := writeFixture(ctx, t)
		store := futureStore(t, dir, usageSource(usage.Totals{Since: "2020-01-01", Paths: map[string]usage.PathUsage{}}, nil))

		got, err := store.ForgetCandidates(ctx)
		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, fixtureD, got[0].ID)
	})

	t.Run("returns empty when usage does not cover the window", func(t *testing.T) {
		dir := writeFixture(ctx, t)
		since := time.Now().AddDate(0, 0, 200-10).Format(usage.DayLayout)
		store := futureStore(t, dir, usageSource(usage.Totals{Since: since, Paths: map[string]usage.PathUsage{}}, nil))

		got, err := store.ForgetCandidates(ctx)
		require.NoError(t, err)
		assert.NotNil(t, got)
		assert.Empty(t, got)
	})

	t.Run("excludes feedback entries", func(t *testing.T) {
		dir := writeFixture(ctx, t)
		store := futureStore(t, dir, usageSource(usage.Totals{Since: "2020-01-01", Paths: map[string]usage.PathUsage{}}, nil))

		got, err := store.ForgetCandidates(ctx)
		require.NoError(t, err)
		for _, node := range got {
			assert.NotEqual(t, fixtureA, node.ID)
			assert.False(t, frontmatter.Protected(node.Type))
		}
	})
}
