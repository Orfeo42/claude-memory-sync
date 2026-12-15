package dream

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/gitutil/gittest"
	"claude-memory-sync/internal/layout"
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
		head := gittest.CommitFiles(t, repo, map[string]string{layout.Instructions(): "v1"}, "seed", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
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
		head := gittest.CommitFiles(t, repo, map[string]string{layout.Instructions(): "v1"}, "seed", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))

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

func TestFactsMarker(t *testing.T) {
	t.Run("missing ref yields empty", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		gittest.InitBareRepo(t, filepath.Join(reposDir, "canonical.git"))

		sha, err := FactsMarker(context.Background(), reposDir)
		require.NoError(t, err)
		assert.Empty(t, sha)
	})

	t.Run("returns the sha after advance and leaves the other marker alone", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		repo := filepath.Join(reposDir, "canonical.git")
		gittest.InitBareRepo(t, repo)
		head := gittest.CommitFiles(t, repo, map[string]string{layout.Instructions(): "v1"}, "seed", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
		require.NoError(t, AdvanceFactsMarker(context.Background(), reposDir, head))

		sha, err := FactsMarker(context.Background(), reposDir)
		require.NoError(t, err)
		assert.Equal(t, head, sha)
		other, err := Marker(context.Background(), reposDir)
		require.NoError(t, err)
		assert.Empty(t, other)
	})

	t.Run("missing repo fails", func(t *testing.T) {
		_, err := FactsMarker(context.Background(), t.TempDir())
		require.Error(t, err)
	})
}

func TestAdvanceFactsMarker(t *testing.T) {
	t.Run("sets the facts ref", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		repo := filepath.Join(reposDir, "canonical.git")
		gittest.InitBareRepo(t, repo)
		head := gittest.CommitFiles(t, repo, map[string]string{layout.Instructions(): "v1"}, "seed", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))

		require.NoError(t, AdvanceFactsMarker(context.Background(), reposDir, head))

		assert.Contains(t, gittest.RunGit(t, "", nil, "-C", repo, "rev-parse", "refs/dream/facts-processed"), head)
	})

	t.Run("unknown sha fails", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		gittest.InitBareRepo(t, filepath.Join(reposDir, "canonical.git"))

		err := AdvanceFactsMarker(context.Background(), reposDir, "0123456789012345678901234567890123456789")
		require.Error(t, err)
	})
}

func TestRulesMarker(t *testing.T) {
	t.Run("missing ref yields empty", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		gittest.InitBareRepo(t, filepath.Join(reposDir, "canonical.git"))

		sha, err := RulesMarker(context.Background(), reposDir)
		require.NoError(t, err)
		assert.Empty(t, sha)
	})

	t.Run("returns the sha after advance and leaves the other markers alone", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		repo := filepath.Join(reposDir, "canonical.git")
		gittest.InitBareRepo(t, repo)
		head := gittest.CommitFiles(t, repo, map[string]string{layout.Instructions(): "v1"}, "seed", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
		require.NoError(t, AdvanceRulesMarker(context.Background(), reposDir, head))

		sha, err := RulesMarker(context.Background(), reposDir)
		require.NoError(t, err)
		assert.Equal(t, head, sha)
		other, err := Marker(context.Background(), reposDir)
		require.NoError(t, err)
		assert.Empty(t, other)
	})

	t.Run("missing repo fails", func(t *testing.T) {
		_, err := RulesMarker(context.Background(), t.TempDir())
		require.Error(t, err)
	})
}

func TestAdvanceRulesMarker(t *testing.T) {
	t.Run("sets the rules ref", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		repo := filepath.Join(reposDir, "canonical.git")
		gittest.InitBareRepo(t, repo)
		head := gittest.CommitFiles(t, repo, map[string]string{layout.Instructions(): "v1"}, "seed", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))

		require.NoError(t, AdvanceRulesMarker(context.Background(), reposDir, head))

		assert.Contains(t, gittest.RunGit(t, "", nil, "-C", repo, "rev-parse", "refs/dream/rules-processed"), head)
	})

	t.Run("unknown sha fails", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		gittest.InitBareRepo(t, filepath.Join(reposDir, "canonical.git"))

		err := AdvanceRulesMarker(context.Background(), reposDir, "0123456789012345678901234567890123456789")
		require.Error(t, err)
	})
}

func TestMarkerRefs(t *testing.T) {
	t.Run("lists the three marker refs", func(t *testing.T) {
		require.Equal(t, []string{"refs/dream/last-processed", "refs/dream/facts-processed", "refs/dream/rules-processed"}, MarkerRefs())
	})
}
