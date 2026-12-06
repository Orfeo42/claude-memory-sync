package knowgraph

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/gitutil"
	"claude-memory-sync/internal/usage"
)

func newRepo(ctx context.Context, t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, gitutil.Run(ctx, dir, "init", "-q", "-b", "main"))
	require.NoError(t, gitutil.Run(ctx, dir, "config", "user.name", "test"))
	require.NoError(t, gitutil.Run(ctx, dir, "config", "user.email", "test@example.com"))
	require.NoError(t, gitutil.Run(ctx, dir, "config", "commit.gpgsign", "false"))
	return dir
}

func commit(ctx context.Context, t *testing.T, dir string, files map[string]string, remove ...string) string {
	t.Helper()
	for name, content := range files {
		full := filepath.Join(dir, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o750))
		require.NoError(t, os.WriteFile(full, []byte(content), 0o600))
	}
	for _, name := range remove {
		require.NoError(t, os.Remove(filepath.Join(dir, name)))
	}
	require.NoError(t, gitutil.Run(ctx, dir, "add", "-A"))
	require.NoError(t, gitutil.Run(ctx, dir, "commit", "-q", "--allow-empty", "-m", "change"))
	head, err := gitutil.RunOutput(ctx, dir, "rev-parse", "HEAD")
	require.NoError(t, err)
	return head
}

func noUsage() *MockUsageSource {
	return &MockUsageSource{LoadFunc: func(context.Context, time.Time, int) (usage.Totals, error) {
		return usage.Totals{}, nil
	}}
}

func newStoreFor(t *testing.T, dir string) *Store {
	t.Helper()
	return NewStore(dir, filepath.Join(t.TempDir(), "nested", "state", "graph.json"), noUsage())
}

const (
	fixtureA = "projects/alpha/memory/a.md"
	fixtureB = "projects/alpha/memory/b.md"
	fixtureC = "projects/alpha/memory/c.md"
	fixtureD = "projects/alpha/memory/d.md"

	fixtureIndex = "projects/alpha/memory/MEMORY.md"
	fixtureSkill = "global/skills/deploy/SKILL.md"
	skillBody    = "---\nname: Deploy Skill\n---\nsteps\n"
	skillExtra   = "12345"
)

func fixtureFiles() map[string]string {
	return map[string]string{
		"README.md": "unrelated\n",
		fixtureIndex: "# Index\n- [a](a.md) first\n- [b](./b.md#section) second\n- [c](c.md \"title\") third\n" +
			"- [gone](gone.md) missing\n- [ext](https://example.com/x.md) external\n- [other](../beta/x.md) out of dir\n",
		fixtureA: "---\nname: Alpha Note\ntype: feedback\n---\n" +
			"see [[b]] and [[Name Of C|alias]] and [[Beta Rule]] and [[plain]] and [[helper]] and [[beta-only]]\n" +
			"and [[dup]] and [[b#heading]] and [[Alpha Note]] and [[nope]]\n```\n[[fenced]]\n```\n`[[inline]]`\n",
		fixtureB:                            "---\nname: Bee Note\n---\nplain [[a]]\n",
		fixtureC:                            "---\nname: Name Of C\ntype: user\n---\nc body\n",
		fixtureD:                            "isolated\n",
		"projects/beta/memory/beta-only.md": "[[Alpha Note]]\n",
		"projects/beta/memory/dup.md":       "beta dup\n",
		"projects/gamma/memory/dup.md":      "[[Alpha Note]]\n",
		"global/rules/beta-rule.md":         "---\nname: Beta Rule\npaths:\n  - \"**/*.go\"\n---\nrule body\n",
		"global/rules/plain.md":             "links [[alpha-only]]\n",
		"global/agents/helper.md":           "---\nname: Helper Agent\n---\nagent\n",
		"global/CLAUDE.md":                  "see [[a]]\n",
		fixtureSkill:                        skillBody,
		"global/skills/deploy/extra.sh":     skillExtra,
		"other/file.md":                     "ignored\n",
	}
}

func writeFixture(ctx context.Context, t *testing.T) string {
	t.Helper()
	dir := newRepo(ctx, t)
	commit(ctx, t, dir, fixtureFiles())
	return dir
}

func nodeByID(t *testing.T, graph Graph, id string) Node {
	t.Helper()
	for _, node := range graph.Nodes {
		if node.ID == id {
			return node
		}
	}
	require.Failf(t, "node missing", "node %s not in graph", id)
	return Node{}
}

func edgesBetween(graph Graph, source, target string) []Edge {
	var edges []Edge
	for _, edge := range graph.Edges {
		if edge.Source == source && edge.Target == target {
			edges = append(edges, edge)
		}
	}
	return edges
}
