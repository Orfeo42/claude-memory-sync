package knowgraph

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/layout"
)

func TestStoreNeighbourhood(t *testing.T) {
	ctx := t.Context()
	noteA := layout.Note("p", "a.md")
	noteB := layout.Note("p", "b.md")
	noteC := layout.Note("p", "c.md")
	noteD := layout.Note("p", "d.md")
	noteE := layout.Note("p", "e.md")
	noteF := layout.Note("p", "f.md")

	dir := newRepo(ctx, t)
	head := commit(ctx, t, dir, map[string]string{
		noteA: "[[b]] [[gone]]\n",
		noteB: "[[c]]\n",
		noteC: "[[a]] [[d]]\n",
		noteD: "[[e]]\n",
		noteE: "end [[lost]]\n",
		noteF: "alone\n",
	})
	store := newStoreFor(t, dir)
	fixedNow := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	store.now = func() time.Time { return fixedNow }

	ids := func(graph Graph) []string {
		got := make([]string, 0, len(graph.Nodes))
		for _, node := range graph.Nodes {
			got = append(got, node.ID)
		}
		return got
	}

	t.Run("depth one follows both directions through a cycle", func(t *testing.T) {
		got, err := store.Neighbourhood(ctx, noteA, 1)
		require.NoError(t, err)
		assert.Equal(t, []string{noteA, noteB, noteC}, ids(got))
		assert.Len(t, got.Edges, 3)
		assert.Equal(t, []BrokenLink{{Source: noteA, Target: "gone"}}, got.BrokenLinks)
		assert.Equal(t, head, got.BuiltFrom)
		assert.Equal(t, fixedNow, got.GeneratedAt)
		assert.Equal(t, 3, nodeByID(t, got, noteC).Connections)
	})

	t.Run("deeper reaches further and terminates", func(t *testing.T) {
		two, err := store.Neighbourhood(ctx, noteA, 2)
		require.NoError(t, err)
		assert.Equal(t, []string{noteA, noteB, noteC, noteD}, ids(two))

		three, err := store.Neighbourhood(ctx, noteA, 3)
		require.NoError(t, err)
		assert.Equal(t, []string{noteA, noteB, noteC, noteD, noteE}, ids(three))
		assert.Len(t, three.Edges, 5)
		assert.Len(t, three.BrokenLinks, 2)
	})

	t.Run("isolated node has non nil empty slices", func(t *testing.T) {
		got, err := store.Neighbourhood(ctx, noteF, 3)
		require.NoError(t, err)
		assert.Equal(t, []string{noteF}, ids(got))
		assert.NotNil(t, got.Edges)
		assert.NotNil(t, got.BrokenLinks)
	})

	t.Run("unknown id is not found", func(t *testing.T) {
		_, err := store.Neighbourhood(ctx, layout.Note("p", "zzz.md"), 1)
		require.ErrorIs(t, err, domain.ErrNotFound)
	})

	t.Run("missing repo is not found", func(t *testing.T) {
		_, err := newStoreFor(t, newRepo(ctx, t)).Neighbourhood(ctx, noteA, 1)
		require.ErrorIs(t, err, domain.ErrNotFound)
	})
}
