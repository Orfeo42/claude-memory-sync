package dream

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/knowgraph"
	"claude-memory-sync/internal/layout"
)

func scopeGraph() knowgraph.Graph {
	return knowgraph.Graph{
		Nodes: []knowgraph.Node{
			{ID: layout.Note("HOME-dev-app", "a.md"), Kind: knowgraph.KindMemory, Project: "HOME-dev-app", Name: "shared"},
			{ID: layout.Note("HOME-dev-lib", "b.md"), Kind: knowgraph.KindMemory, Project: "HOME-dev-lib", Name: "shared"},
			{ID: layout.Note("HOME-dev-web", "c.md"), Kind: knowgraph.KindMemory, Project: "HOME-dev-web", Name: "other"},
			{ID: layout.Note("HOME-dev-api", "d.md"), Kind: knowgraph.KindMemory, Project: "HOME-dev-api", Name: "d"},
			{ID: layout.Rule("r.md"), Kind: knowgraph.KindRule},
		},
		Edges: []knowgraph.Edge{
			{Source: layout.Note("HOME-dev-web", "c.md"), Target: layout.Note("HOME-dev-api", "d.md"), CrossProject: true},
			{Source: layout.Note("HOME-dev-app", "a.md"), Target: layout.Note("HOME-dev-web", "c.md")},
		},
	}
}

func TestScope(t *testing.T) {
	t.Run("projects of changed memory paths", func(t *testing.T) {
		scope, err := Scope(t.TempDir(), []string{layout.Note("HOME-dev-web", "c.md"), layout.Note("HOME-dev-web", "new.md")}, knowgraph.Graph{
			Nodes: scopeGraph().Nodes,
		})

		require.NoError(t, err)
		assert.Equal(t, []string{"HOME-dev-web"}, scope)
	})

	t.Run("other end of a cross project edge", func(t *testing.T) {
		scope, err := Scope(t.TempDir(), []string{layout.Note("HOME-dev-api", "d.md")}, scopeGraph())

		require.NoError(t, err)
		assert.Equal(t, []string{"HOME-dev-api", "HOME-dev-web"}, scope)
	})

	t.Run("edges that are not cross project are ignored", func(t *testing.T) {
		graph := scopeGraph()
		graph.Nodes[0].Name = "unique"
		scope, err := Scope(t.TempDir(), []string{layout.Note("HOME-dev-app", "a.md")}, graph)

		require.NoError(t, err)
		assert.Equal(t, []string{"HOME-dev-app"}, scope)
	})

	t.Run("projects holding a node with the same name", func(t *testing.T) {
		scope, err := Scope(t.TempDir(), []string{layout.Note("HOME-dev-app", "a.md")}, scopeGraph())

		require.NoError(t, err)
		assert.Equal(t, []string{"HOME-dev-app", "HOME-dev-lib"}, scope)
	})

	t.Run("projects cited by a changed rule", func(t *testing.T) {
		workDir := t.TempDir()
		writeFile(t, workDir, layout.Rule("r.md"), "Evidence: HOME-dev-api/d.md and HOME-dev-ghost/x.md\n")

		scope, err := Scope(workDir, []string{layout.Rule("r.md")}, scopeGraph())

		require.NoError(t, err)
		assert.Equal(t, []string{"HOME-dev-api"}, scope)
	})

	t.Run("a deleted rule adds nothing", func(t *testing.T) {
		scope, err := Scope(t.TempDir(), []string{layout.Rule("gone.md")}, scopeGraph())

		require.NoError(t, err)
		assert.Empty(t, scope)
	})

	t.Run("projects without memory nodes are dropped", func(t *testing.T) {
		scope, err := Scope(t.TempDir(), []string{layout.Note("HOME-dev-rule", "e.md"), layout.Note("HOME-dev-none", "f.md")}, scopeGraph())

		require.NoError(t, err)
		assert.Empty(t, scope)
	})
}

func TestRulesCiting(t *testing.T) {
	t.Run("concatenates citing rules sorted by name", func(t *testing.T) {
		workDir := t.TempDir()
		writeFile(t, workDir, layout.Rule("b.md"), "B cites HOME-dev-app/x.md\n\n")
		writeFile(t, workDir, layout.Rule("a.md"), "A cites HOME-dev-app/y.md\n")
		writeFile(t, workDir, layout.Rule("c.md"), "C cites HOME-dev-lib/z.md\n")

		out, err := RulesCiting(workDir, "HOME-dev-app")

		require.NoError(t, err)
		assert.Equal(t, "--- "+layout.Rule("a.md")+" ---\nA cites HOME-dev-app/y.md\n--- "+layout.Rule("b.md")+" ---\nB cites HOME-dev-app/x.md\n", out)
	})

	t.Run("none cite the project", func(t *testing.T) {
		workDir := t.TempDir()
		writeFile(t, workDir, layout.Rule("a.md"), "nothing\n")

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
		writeFile(t, workDir, layout.Note("HOME-dev-app", "a.md"), entryContent("a", "project", "x"))
		writeFile(t, workDir, layout.Note("HOME-dev-lib", "b.md"), entryContent("b", "project", "y"))

		out, err := Namesakes(workDir, "HOME-dev-app", []string{"HOME-dev-app", "HOME-dev-lib"})

		require.NoError(t, err)
		assert.Empty(t, out)
	})

	t.Run("one", func(t *testing.T) {
		workDir := t.TempDir()
		writeFile(t, workDir, layout.Note("HOME-dev-app", "a.md"), "app\n")
		writeFile(t, workDir, layout.Note("HOME-dev-lib", "a.md"), "lib\n\n")

		out, err := Namesakes(workDir, "HOME-dev-app", []string{"HOME-dev-app", "HOME-dev-lib"})

		require.NoError(t, err)
		assert.Equal(t, "--- HOME-dev-lib/a.md ---\nlib\n", out)
	})

	t.Run("ordered by file then project and own project excluded", func(t *testing.T) {
		workDir := t.TempDir()
		for _, file := range []string{"b.md", "a.md"} {
			writeFile(t, workDir, layout.Note("HOME-dev-app", file), "app\n")
			writeFile(t, workDir, layout.Note("HOME-dev-lib", file), "lib "+file+"\n")
			writeFile(t, workDir, layout.Note("HOME-dev-api", file), "api "+file+"\n")
		}

		out, err := Namesakes(workDir, "HOME-dev-app", []string{"HOME-dev-app", "HOME-dev-lib", "HOME-dev-api"})

		require.NoError(t, err)
		assert.Equal(t, "--- HOME-dev-lib/a.md ---\nlib a.md\n--- HOME-dev-api/a.md ---\napi a.md\n--- HOME-dev-lib/b.md ---\nlib b.md\n--- HOME-dev-api/b.md ---\napi b.md\n", out)
	})
}

func TestNamesakeProjects(t *testing.T) {
	t.Run("none", func(t *testing.T) {
		workDir := t.TempDir()
		writeFile(t, workDir, layout.Note("HOME-dev-app", "a.md"), entryContent("a", "project", "x"))
		writeFile(t, workDir, layout.Note("HOME-dev-lib", "b.md"), entryContent("b", "project", "y"))

		got, err := NamesakeProjects(workDir, []string{"HOME-dev-app", "HOME-dev-lib"})

		require.NoError(t, err)
		assert.Empty(t, got)
		assert.NotNil(t, got)
	})

	t.Run("a pair", func(t *testing.T) {
		workDir := t.TempDir()
		writeFile(t, workDir, layout.Note("HOME-dev-lib", "a.md"), "lib\n")
		writeFile(t, workDir, layout.Note("HOME-dev-app", "a.md"), "app\n")

		got, err := NamesakeProjects(workDir, []string{"HOME-dev-lib", "HOME-dev-app"})

		require.NoError(t, err)
		assert.Equal(t, []string{"HOME-dev-app", "HOME-dev-lib"}, got)
	})

	t.Run("only the projects sharing a name", func(t *testing.T) {
		workDir := t.TempDir()
		writeFile(t, workDir, layout.Note("HOME-dev-app", "a.md"), "app\n")
		writeFile(t, workDir, layout.Note("HOME-dev-lib", "a.md"), "lib\n")
		writeFile(t, workDir, layout.Note("HOME-dev-api", "b.md"), "api\n")

		got, err := NamesakeProjects(workDir, []string{"HOME-dev-app", "HOME-dev-lib", "HOME-dev-api"})

		require.NoError(t, err)
		assert.Equal(t, []string{"HOME-dev-app", "HOME-dev-lib"}, got)
	})
}
