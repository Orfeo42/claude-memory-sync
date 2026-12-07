package dream

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/gitutil/gittest"
)

func TestMarker(t *testing.T) {
	t.Run("missing ref yields empty", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		gittest.InitBareRepo(t, filepath.Join(reposDir, "canonical.git"))

		sha, err := Marker(context.Background(), reposDir)
		require.NoError(t, err)
		assert.Empty(t, sha)
	})

	t.Run("returns the sha after advance", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		repo := filepath.Join(reposDir, "canonical.git")
		gittest.InitBareRepo(t, repo)
		head := gittest.CommitFiles(t, repo, map[string]string{"global/CLAUDE.md": "v1"}, "seed", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
		require.NoError(t, AdvanceMarker(context.Background(), reposDir, head))

		sha, err := Marker(context.Background(), reposDir)
		require.NoError(t, err)
		assert.Equal(t, head, sha)
	})

	t.Run("missing repo fails", func(t *testing.T) {
		_, err := Marker(context.Background(), t.TempDir())
		require.Error(t, err)
	})
}

func TestAdvanceMarker(t *testing.T) {
	t.Run("sets the ref", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		repo := filepath.Join(reposDir, "canonical.git")
		gittest.InitBareRepo(t, repo)
		head := gittest.CommitFiles(t, repo, map[string]string{"global/CLAUDE.md": "v1"}, "seed", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))

		require.NoError(t, AdvanceMarker(context.Background(), reposDir, head))

		assert.Contains(t, gittest.RunGit(t, "", nil, "-C", repo, "rev-parse", "refs/dream/last-processed"), head)
	})

	t.Run("unknown sha fails", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		gittest.InitBareRepo(t, filepath.Join(reposDir, "canonical.git"))

		err := AdvanceMarker(context.Background(), reposDir, "0123456789012345678901234567890123456789")
		require.Error(t, err)
	})
}
