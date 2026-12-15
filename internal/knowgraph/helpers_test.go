package knowgraph

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/gitutil"
	"claude-memory-sync/internal/layout"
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
	skillBody  = "---\nname: Deploy Skill\n---\nsteps\n"
	skillExtra = "12345"
)

var (
	fixtureA         = layout.Note("alpha", "a.md")
	fixtureB         = layout.Note("alpha", "b.md")
	fixtureC         = layout.Note("alpha", "c.md")
	fixtureD         = layout.Note("alpha", "d.md")
	fixtureSkill     = layout.Skill("deploy")
	fixtureBetaOnly  = layout.Note("beta", "beta-only.md")
	fixtureBetaDup   = layout.Note("beta", "dup.md")
	fixtureGammaDup  = layout.Note("gamma", "dup.md")
	fixtureBetaRule  = layout.Rule("beta-rule.md")
	fixturePlainRule = layout.Rule("plain.md")
	fixtureHelper    = layout.Agent("helper.md")
)

func fixtureFiles() map[string]string {
	return map[string]string{
		"README.md": "unrelated\n",
		fixtureA: "---\nname: Alpha Note\ntype: feedback\n---\n" +
			"see [[b]] and [[Name Of C|alias]] and [[Beta Rule]] and [[plain]] and [[helper]] and [[beta-only]]\n" +
			"and [[dup]] and [[b#heading]] and [[Alpha Note]] and [[nope]]\n```\n[[fenced]]\n```\n`[[inline]]`\n",
		fixtureB:                               "---\nname: Bee Note\n---\nplain [[a]]\n",
		fixtureC:                               "---\nname: Name Of C\ntype: user\n---\nc body\n",
		fixtureD:                               "isolated\n",
		fixtureBetaOnly:                        "[[Alpha Note]]\n",
		fixtureBetaDup:                         "beta dup\n",
		fixtureGammaDup:                        "[[Alpha Note]]\n",
		fixtureBetaRule:                        "---\nname: Beta Rule\napplies_to:\n  - \"**/*.go\"\n---\nrule body\n",
		fixturePlainRule:                       "links [[alpha-only]]\n",
		fixtureHelper:                          "---\nname: Helper Agent\n---\nagent\n",
		layout.Instructions():                  "see [[a]]\n",
		fixtureSkill:                           skillBody,
		layout.SkillFile("deploy", "extra.sh"): skillExtra,
		"other/file.md":                        "ignored\n",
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
