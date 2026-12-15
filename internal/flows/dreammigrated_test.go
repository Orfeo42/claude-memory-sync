package flows

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/dream"
	"claude-memory-sync/internal/gitutil/gittest"
	"claude-memory-sync/internal/knowgraph"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/runs"
	"claude-memory-sync/internal/workrepo"
)

func TestRunnerDreamMarkerOutsideMain(t *testing.T) {
	t.Run("marker that is not an ancestor of main is replayed", func(t *testing.T) {
		f := newDreamFixture(t, dreamSeed())
		require.NoError(t, workrepo.EnsureWork(t.Context(), f.cfg.ReposDir, f.cfg.WorkDir))
		tree := strings.TrimSpace(gittest.RunGit(t, f.bare, nil, "rev-parse", f.seedHead+"^{tree}"))
		orphan := strings.TrimSpace(gittest.RunGit(t, f.bare, nil, "-c", "user.name=alpha", "-c", "user.email=alpha@local", "commit-tree", tree, "-m", "orphan marker"))
		require.NoError(t, dream.AdvanceMarker(t.Context(), f.cfg.ReposDir, orphan))
		f.pushToCanonical(t, map[string]string{layout.Note("HOME-dev-lib", "n.md"): dreamEntry("n")})
		f.graph = knowgraph.Graph{Nodes: []knowgraph.Node{{ID: layout.Note("HOME-dev-lib", "n.md"), Kind: knowgraph.KindMemory, Project: dreamLib}}}

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		assert.Equal(t, runs.StepSucceeded, f.rec.stepNamed("replay").Status)
		assert.Equal(t, []string{dreamLib}, f.planCalls)
	})
}
