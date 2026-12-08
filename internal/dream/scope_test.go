package dream

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/knowgraph"
)

func scopeGraph() knowgraph.Graph {
	return knowgraph.Graph{
		Nodes: []knowgraph.Node{
			{ID: "projects/HOME-dev-app/memory/a.md", Kind: knowgraph.KindMemory, Project: "HOME-dev-app", Name: "shared"},
			{ID: "projects/HOME-dev-lib/memory/b.md", Kind: knowgraph.KindMemory, Project: "HOME-dev-lib", Name: "shared"},
			{ID: "projects/HOME-dev-web/memory/c.md", Kind: knowgraph.KindMemory, Project: "HOME-dev-web", Name: "other"},
			{ID: "projects/HOME-dev-api/memory/d.md", Kind: knowgraph.KindMemory, Project: "HOME-dev-api", Name: "d"},
			{ID: "projects/HOME-dev-rule/memory/MEMORY.md", Kind: knowgraph.KindIndex, Project: "HOME-dev-rule"},
			{ID: "global/rules/r.md", Kind: knowgraph.KindRule},
		},
		Edges: []knowgraph.Edge{
			{Source: "projects/HOME-dev-web/memory/c.md", Target: "projects/HOME-dev-api/memory/d.md", CrossProject: true},
			{Source: "projects/HOME-dev-app/memory/a.md", Target: "projects/HOME-dev-web/memory/c.md"},
		},
	}
}

func TestScope(t *testing.T) {
	t.Run("changed index files do not pull a project in", func(t *testing.T) {
		scope, err := Scope(t.TempDir(), []string{"projects/HOME-dev-api/memory/MEMORY.md", "projects/HOME-dev-rule/memory/MEMORY.md"}, scopeGraph())

		require.NoError(t, err)
		assert.Empty(t, scope)
	})

	t.Run("projects of changed memory paths", func(t *testing.T) {
		scope, err := Scope(t.TempDir(), []string{"projects/HOME-dev-web/memory/c.md", "projects/HOME-dev-web/memory/new.md"}, knowgraph.Graph{
			Nodes: scopeGraph().Nodes,
		})

		require.NoError(t, err)
		assert.Equal(t, []string{"HOME-dev-web"}, scope)
	})

	t.Run("other end of a cross project edge", func(t *testing.T) {
		scope, err := Scope(t.TempDir(), []string{"projects/HOME-dev-api/memory/d.md"}, scopeGraph())

		require.NoError(t, err)
		assert.Equal(t, []string{"HOME-dev-api", "HOME-dev-web"}, scope)
	})

	t.Run("edges that are not cross project are ignored", func(t *testing.T) {
		graph := scopeGraph()
		graph.Nodes[0].Name = "unique"
		scope, err := Scope(t.TempDir(), []string{"projects/HOME-dev-app/memory/a.md"}, graph)

		require.NoError(t, err)
		assert.Equal(t, []string{"HOME-dev-app"}, scope)
	})

	t.Run("projects holding a node with the same name", func(t *testing.T) {
		scope, err := Scope(t.TempDir(), []string{"projects/HOME-dev-app/memory/a.md"}, scopeGraph())

		require.NoError(t, err)
		assert.Equal(t, []string{"HOME-dev-app", "HOME-dev-lib"}, scope)
	})

	t.Run("projects cited by a changed rule", func(t *testing.T) {
		workDir := t.TempDir()
		writeFile(t, workDir, "global/rules/r.md", "Evidence: HOME-dev-api/d.md and HOME-dev-ghost/x.md\n")

		scope, err := Scope(workDir, []string{"global/rules/r.md"}, scopeGraph())

		require.NoError(t, err)
		assert.Equal(t, []string{"HOME-dev-api"}, scope)
	})

	t.Run("a deleted rule adds nothing", func(t *testing.T) {
		scope, err := Scope(t.TempDir(), []string{"global/rules/gone.md"}, scopeGraph())

		require.NoError(t, err)
		assert.Empty(t, scope)
	})

	t.Run("projects without memory nodes are dropped", func(t *testing.T) {
		scope, err := Scope(t.TempDir(), []string{"projects/HOME-dev-rule/memory/e.md", "projects/HOME-dev-none/memory/f.md"}, scopeGraph())

		require.NoError(t, err)
		assert.Empty(t, scope)
	})
}

func TestRulesCiting(t *testing.T) {
	t.Run("concatenates citing rules sorted by name", func(t *testing.T) {
		workDir := t.TempDir()
		writeFile(t, workDir, "global/rules/b.md", "B cites HOME-dev-app/x.md\n\n")
		writeFile(t, workDir, "global/rules/a.md", "A cites HOME-dev-app/y.md\n")
		writeFile(t, workDir, "global/rules/c.md", "C cites HOME-dev-lib/z.md\n")

		out, err := RulesCiting(workDir, "HOME-dev-app")

		require.NoError(t, err)
		assert.Equal(t, "--- global/rules/a.md ---\nA cites HOME-dev-app/y.md\n--- global/rules/b.md ---\nB cites HOME-dev-app/x.md\n", out)
	})

	t.Run("none cite the project", func(t *testing.T) {
		workDir := t.TempDir()
		writeFile(t, workDir, "global/rules/a.md", "nothing\n")

		out, err := RulesCiting(workDir, "HOME-dev-app")

		require.NoError(t, err)
		assert.Empty(t, out)
	})

	t.Run("missing rules dir", func(t *testing.T) {
		out, err := RulesCiting(t.TempDir(), "HOME-dev-app")

		require.NoError(t, err)
		assert.Empty(t, out)
	})
}

func TestNamesakes(t *testing.T) {
	t.Run("none", func(t *testing.T) {
		workDir := t.TempDir()
		writeFile(t, workDir, "projects/HOME-dev-app/memory/a.md", entryContent("a", "project", "x"))
		writeFile(t, workDir, "projects/HOME-dev-lib/memory/b.md", entryContent("b", "project", "y"))

		out, err := Namesakes(workDir, "HOME-dev-app", []string{"HOME-dev-app", "HOME-dev-lib"})

		require.NoError(t, err)
		assert.Empty(t, out)
	})

	t.Run("one", func(t *testing.T) {
		workDir := t.TempDir()
		writeFile(t, workDir, "projects/HOME-dev-app/memory/a.md", "app\n")
		writeFile(t, workDir, "projects/HOME-dev-lib/memory/a.md", "lib\n\n")

		out, err := Namesakes(workDir, "HOME-dev-app", []string{"HOME-dev-app", "HOME-dev-lib"})

		require.NoError(t, err)
		assert.Equal(t, "--- HOME-dev-lib/a.md ---\nlib\n", out)
	})

	t.Run("ordered by file then project and own project excluded", func(t *testing.T) {
		workDir := t.TempDir()
		for _, file := range []string{"b.md", "a.md"} {
			writeFile(t, workDir, "projects/HOME-dev-app/memory/"+file, "app\n")
			writeFile(t, workDir, "projects/HOME-dev-lib/memory/"+file, "lib "+file+"\n")
			writeFile(t, workDir, "projects/HOME-dev-api/memory/"+file, "api "+file+"\n")
		}

		out, err := Namesakes(workDir, "HOME-dev-app", []string{"HOME-dev-app", "HOME-dev-lib", "HOME-dev-api"})

		require.NoError(t, err)
		assert.Equal(t, "--- HOME-dev-lib/a.md ---\nlib a.md\n--- HOME-dev-api/a.md ---\napi a.md\n--- HOME-dev-lib/b.md ---\nlib b.md\n--- HOME-dev-api/b.md ---\napi b.md\n", out)
	})
}

func TestNamesakeProjects(t *testing.T) {
	t.Run("none", func(t *testing.T) {
		workDir := t.TempDir()
		writeFile(t, workDir, "projects/HOME-dev-app/memory/a.md", entryContent("a", "project", "x"))
		writeFile(t, workDir, "projects/HOME-dev-lib/memory/b.md", entryContent("b", "project", "y"))

		got, err := NamesakeProjects(workDir, []string{"HOME-dev-app", "HOME-dev-lib"})

		require.NoError(t, err)
		assert.Empty(t, got)
		assert.NotNil(t, got)
	})

	t.Run("a pair", func(t *testing.T) {
		workDir := t.TempDir()
		writeFile(t, workDir, "projects/HOME-dev-lib/memory/a.md", "lib\n")
		writeFile(t, workDir, "projects/HOME-dev-app/memory/a.md", "app\n")

		got, err := NamesakeProjects(workDir, []string{"HOME-dev-lib", "HOME-dev-app"})

		require.NoError(t, err)
		assert.Equal(t, []string{"HOME-dev-app", "HOME-dev-lib"}, got)
	})

	t.Run("the index never counts", func(t *testing.T) {
		workDir := t.TempDir()
		writeFile(t, workDir, "projects/HOME-dev-app/memory/MEMORY.md", "app\n")
		writeFile(t, workDir, "projects/HOME-dev-lib/memory/MEMORY.md", "lib\n")

		got, err := NamesakeProjects(workDir, []string{"HOME-dev-app", "HOME-dev-lib"})

		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("only the projects sharing a name", func(t *testing.T) {
		workDir := t.TempDir()
		writeFile(t, workDir, "projects/HOME-dev-app/memory/a.md", "app\n")
		writeFile(t, workDir, "projects/HOME-dev-lib/memory/a.md", "lib\n")
		writeFile(t, workDir, "projects/HOME-dev-api/memory/b.md", "api\n")

		got, err := NamesakeProjects(workDir, []string{"HOME-dev-app", "HOME-dev-lib", "HOME-dev-api"})

		require.NoError(t, err)
		assert.Equal(t, []string{"HOME-dev-app", "HOME-dev-lib"}, got)
	})
}
