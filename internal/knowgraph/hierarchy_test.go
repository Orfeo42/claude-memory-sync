package knowgraph

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/layout"
)

var (
	hierMemA    = layout.Note("HOME-dev-app", "a.md")
	hierMemB    = layout.Note("HOME-dev-app", "b.md")
	hierMemC    = layout.Note("HOME-dev-lib", "c.md")
	hierMemLose = layout.Note("HOME-dev-lib", "lose.md")
	hierRule    = layout.Rule("r.md")
)

func hierTopic(name, parent string, members ...string) string {
	var body strings.Builder
	body.WriteString("---\nname: " + name + "\ndescription: d\ntype: topic\n---\n\n")
	if parent != "" {
		body.WriteString("Parent: [[" + parent + "]]\n\n")
	}
	body.WriteString("## Entries\n\n")
	for _, member := range members {
		body.WriteString("- " + member + "\n")
	}
	return body.String()
}

func hierFiles(topicFiles map[string]string) map[string]string {
	files := map[string]string{
		hierMemA:    "a\n",
		hierMemB:    "b\n",
		hierMemC:    "c\n",
		hierMemLose: "lose\n",
		hierRule:    "rule\n",
	}
	for path, body := range topicFiles {
		files[path] = body
	}
	return files
}

func hierStore(t *testing.T, topicFiles map[string]string) *Store {
	t.Helper()
	ctx := t.Context()
	dir := newRepo(ctx, t)
	commit(ctx, t, dir, hierFiles(topicFiles))
	return newStoreFor(t, dir)
}

func chainFiles() map[string]string {
	return map[string]string{
		layout.Topic("root"): hierTopic("root", "", hierMemA),
		layout.Topic("mid"):  hierTopic("mid", "root", hierMemA, hierMemB),
		layout.Topic("leaf"): hierTopic("leaf", "mid", hierMemC),
	}
}

func TestHierarchyChain(t *testing.T) {
	graph, err := hierStore(t, chainFiles()).View(t.Context(), Filter{})
	require.NoError(t, err)

	t.Run("topic depths", func(t *testing.T) {
		assert.Equal(t, 0, nodeByID(t, graph, layout.Topic("root")).Depth)
		assert.Equal(t, 1, nodeByID(t, graph, layout.Topic("mid")).Depth)
		assert.Equal(t, 2, nodeByID(t, graph, layout.Topic("leaf")).Depth)
	})

	t.Run("memory depth is deepest topic plus one", func(t *testing.T) {
		assert.Equal(t, 2, nodeByID(t, graph, hierMemA).Depth)
		assert.Equal(t, 2, nodeByID(t, graph, hierMemB).Depth)
		assert.Equal(t, 3, nodeByID(t, graph, hierMemC).Depth)
	})

	t.Run("untopiced memory and rule are minus one", func(t *testing.T) {
		assert.Equal(t, -1, nodeByID(t, graph, hierMemLose).Depth)
		assert.Equal(t, -1, nodeByID(t, graph, hierRule).Depth)
	})

	t.Run("total counts shared entry once", func(t *testing.T) {
		assert.Equal(t, 3, nodeByID(t, graph, layout.Topic("root")).Total)
		assert.Equal(t, 3, nodeByID(t, graph, layout.Topic("mid")).Total)
		assert.Equal(t, 1, nodeByID(t, graph, layout.Topic("leaf")).Total)
	})

	t.Run("children and non topic totals", func(t *testing.T) {
		assert.Equal(t, 1, nodeByID(t, graph, layout.Topic("root")).Children)
		assert.Equal(t, 1, nodeByID(t, graph, layout.Topic("mid")).Children)
		assert.Equal(t, 0, nodeByID(t, graph, layout.Topic("leaf")).Children)
		assert.Equal(t, 0, nodeByID(t, graph, hierMemA).Total)
		assert.Equal(t, 0, nodeByID(t, graph, hierMemA).Children)
	})
}

func TestHierarchyMissingParentIsRoot(t *testing.T) {
	graph, err := hierStore(t, map[string]string{
		layout.Topic("lonely"): hierTopic("lonely", "ghost", hierMemA),
	}).View(t.Context(), Filter{})
	require.NoError(t, err)
	assert.Equal(t, 0, nodeByID(t, graph, layout.Topic("lonely")).Depth)
	assert.Equal(t, 1, nodeByID(t, graph, hierMemA).Depth)
}

func TestHierarchyCycle(t *testing.T) {
	store := hierStore(t, map[string]string{
		layout.Topic("x"): hierTopic("x", "y", hierMemA),
		layout.Topic("y"): hierTopic("y", "x", hierMemB),
	})

	t.Run("finite depths", func(t *testing.T) {
		graph, err := store.View(t.Context(), Filter{})
		require.NoError(t, err)
		assert.Equal(t, 1, nodeByID(t, graph, layout.Topic("x")).Depth)
		assert.Equal(t, 1, nodeByID(t, graph, layout.Topic("y")).Depth)
		assert.Equal(t, 2, nodeByID(t, graph, layout.Topic("x")).Total)
	})

	t.Run("overview still lists both topics", func(t *testing.T) {
		report, err := store.Report(t.Context())
		require.NoError(t, err)
		assert.Len(t, report.Topics, 2)
	})
}

func TestHierarchyOverview(t *testing.T) {
	files := chainFiles()
	files[layout.Topic("solo")] = hierTopic("solo", "", hierMemLose)
	report, err := hierStore(t, files).Report(t.Context())
	require.NoError(t, err)

	t.Run("pre-order roots by total then children", func(t *testing.T) {
		slugs := make([]string, 0, len(report.Topics))
		for _, topic := range report.Topics {
			slugs = append(slugs, topic.Slug)
		}
		assert.Equal(t, []string{"root", "mid", "leaf", "solo"}, slugs)
	})

	t.Run("summary fields", func(t *testing.T) {
		assert.Equal(t, TopicSummary{ID: layout.Topic("mid"), Slug: "mid", Description: "d", Parent: "root", Members: 2, Depth: 1, Total: 3, Children: 1}, report.Topics[1])
	})

	t.Run("counts", func(t *testing.T) {
		assert.Equal(t, 2, report.Counts.Roots)
		assert.Equal(t, 2, report.Counts.MaxDepth)
	})
}

func TestHierarchyProjectOverlay(t *testing.T) {
	graph, err := hierStore(t, chainFiles()).View(t.Context(), Filter{Projects: true})
	require.NoError(t, err)
	project := nodeByID(t, graph, projectID("HOME-dev-app"))
	assert.Equal(t, -1, project.Depth)
	assert.Equal(t, 0, project.Total)
	assert.Equal(t, 0, project.Children)
}
