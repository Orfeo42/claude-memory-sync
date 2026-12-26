package syncapi

import (
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitserver"
	"claude-memory-sync/internal/gitutil/gittest"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/machinestore"
	"claude-memory-sync/internal/tooladapter/supported"
)

func TestRender(t *testing.T) {
	newHandler := func(t *testing.T) (*Handler, string) {
		t.Helper()
		reposRoot := filepath.Join(t.TempDir(), "repos")
		require.NoError(t, gitserver.EnsureCanonical(t.Context(), reposRoot))
		return New(nil, reposRoot, machinestore.New(supported.Registry()), nil, nil), gitserver.CanonicalDir(reposRoot)
	}

	t.Run("an unmigrated commit is refused and not cached", func(t *testing.T) {
		handler, canonical := newHandler(t)
		commit := gittest.CommitFiles(t, canonical, map[string]string{"global/CLAUDE.md": "x\n"}, "seed", time.Now())

		_, err := handler.render(t.Context(), commit)

		require.ErrorIs(t, err, ErrStoreNotMigrated)
		require.ErrorIs(t, err, domain.ErrUnavailable)
		require.Empty(t, handler.rendered)
	})

	t.Run("keeps only the most recent commits", func(t *testing.T) {
		handler, canonical := newHandler(t)
		commits := make([]string, 0, maxRenderedCommits+1)
		for i := range maxRenderedCommits + 1 {
			commit := gittest.CommitFiles(t, canonical, map[string]string{layout.Rule("a.md"): strconv.Itoa(i)}, "seed", time.Now())
			commits = append(commits, commit)
			_, err := handler.render(t.Context(), commit)
			require.NoError(t, err)
		}

		cached := make([]string, 0, len(handler.rendered))
		for _, rendered := range handler.rendered {
			cached = append(cached, rendered.commit)
		}
		require.Equal(t, commits[1:], cached)
	})

	t.Run("a hit becomes the most recently used", func(t *testing.T) {
		handler, canonical := newHandler(t)
		commits := make([]string, 0, maxRenderedCommits)
		for i := range maxRenderedCommits {
			commit := gittest.CommitFiles(t, canonical, map[string]string{layout.Rule("a.md"): strconv.Itoa(i)}, "seed", time.Now())
			commits = append(commits, commit)
			_, err := handler.render(t.Context(), commit)
			require.NoError(t, err)
		}
		_, err := handler.render(t.Context(), commits[0])
		require.NoError(t, err)
		extra := gittest.CommitFiles(t, canonical, map[string]string{layout.Rule("a.md"): "extra"}, "seed", time.Now())
		_, err = handler.render(t.Context(), extra)
		require.NoError(t, err)

		cached := make([]string, 0, len(handler.rendered))
		for _, rendered := range handler.rendered {
			cached = append(cached, rendered.commit)
		}
		require.Equal(t, []string{commits[2], commits[3], commits[0], extra}, cached)
	})
}
