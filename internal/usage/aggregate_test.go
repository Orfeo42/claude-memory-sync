package usage_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/gitutil"
	"claude-memory-sync/internal/usage"
)

const (
	pathA = "projects/alpha/memory/a.md"
	pathB = "global/skills/deploy/SKILL.md"
)

func newClientRepo(t *testing.T, reposDir, id string, files map[string]string) {
	t.Helper()
	ctx := t.Context()
	bare := filepath.Join(reposDir, "clients", id+".git")
	require.NoError(t, os.MkdirAll(bare, 0o750))
	require.NoError(t, gitutil.Run(ctx, bare, "init", "-q", "--bare", "-b", "main"))
	if files == nil {
		return
	}

	work := t.TempDir()
	require.NoError(t, gitutil.Run(ctx, work, "init", "-q", "-b", "main"))
	require.NoError(t, gitutil.Run(ctx, work, "config", "user.name", "test"))
	require.NoError(t, gitutil.Run(ctx, work, "config", "user.email", "test@example.com"))
	require.NoError(t, gitutil.Run(ctx, work, "config", "commit.gpgsign", "false"))
	for name, content := range files {
		require.NoError(t, os.WriteFile(filepath.Join(work, name), []byte(content), 0o600))
	}
	require.NoError(t, gitutil.Run(ctx, work, "add", "-A"))
	require.NoError(t, gitutil.Run(ctx, work, "commit", "-q", "-m", "usage"))
	require.NoError(t, gitutil.Run(ctx, work, "push", "-q", bare, "HEAD:refs/heads/main"))
}

func usageJSON(t *testing.T, since string, counts map[string]map[string]int) map[string]string {
	t.Helper()
	data, err := usage.File{Version: usage.FormatVersion, Since: since, Counts: counts}.Marshal()
	require.NoError(t, err)
	return map[string]string{usage.FileName: string(data)}
}

func TestLoad(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

	t.Run("no clients directory", func(t *testing.T) {
		totals, err := usage.Load(t.Context(), t.TempDir(), now, 90)
		require.NoError(t, err)
		assert.Empty(t, totals.Since)
		assert.Empty(t, totals.Paths)
	})

	t.Run("two clients summed", func(t *testing.T) {
		reposDir := t.TempDir()
		newClientRepo(t, reposDir, "one", usageJSON(t, "2026-01-01", map[string]map[string]int{pathA: {"2026-05-01": 2, "2026-05-02": 1}}))
		newClientRepo(t, reposDir, "two", usageJSON(t, "2026-01-01", map[string]map[string]int{pathA: {"2026-05-03": 4}, pathB: {"2026-05-04": 1}}))

		totals, err := usage.Load(t.Context(), reposDir, now, 90)
		require.NoError(t, err)
		assert.Equal(t, usage.PathUsage{Uses: 7, LastUsed: "2026-05-03"}, totals.Paths[pathA])
		assert.Equal(t, usage.PathUsage{Uses: 1, LastUsed: "2026-05-04"}, totals.Paths[pathB])
	})

	t.Run("window boundary", func(t *testing.T) {
		reposDir := t.TempDir()
		newClientRepo(t, reposDir, "one", usageJSON(t, "2026-01-01", map[string]map[string]int{pathA: {"2026-03-04": 5, "2026-03-03": 3}}))

		totals, err := usage.Load(t.Context(), reposDir, now, 90)
		require.NoError(t, err)
		assert.Equal(t, 5, totals.Paths[pathA].Uses)
	})

	t.Run("last used beyond the window is still reported", func(t *testing.T) {
		reposDir := t.TempDir()
		newClientRepo(t, reposDir, "one", usageJSON(t, "2025-01-01", map[string]map[string]int{pathA: {"2026-01-10": 2}}))

		totals, err := usage.Load(t.Context(), reposDir, now, 90)
		require.NoError(t, err)
		assert.Equal(t, usage.PathUsage{Uses: 0, LastUsed: "2026-01-10"}, totals.Paths[pathA])
	})

	t.Run("client without file or branch contributes nothing", func(t *testing.T) {
		reposDir := t.TempDir()
		newClientRepo(t, reposDir, "empty", nil)
		newClientRepo(t, reposDir, "nofile", map[string]string{"other.txt": "x"})
		newClientRepo(t, reposDir, "one", usageJSON(t, "2026-02-01", map[string]map[string]int{pathA: {"2026-05-01": 1}}))

		totals, err := usage.Load(t.Context(), reposDir, now, 90)
		require.NoError(t, err)
		assert.Equal(t, "2026-02-01", totals.Since)
		assert.Equal(t, 1, totals.Paths[pathA].Uses)
	})

	t.Run("since is the latest among clients", func(t *testing.T) {
		reposDir := t.TempDir()
		newClientRepo(t, reposDir, "one", usageJSON(t, "2026-01-01", nil))
		newClientRepo(t, reposDir, "two", usageJSON(t, "2026-03-15", nil))

		totals, err := usage.Load(t.Context(), reposDir, now, 90)
		require.NoError(t, err)
		assert.Equal(t, "2026-03-15", totals.Since)
	})

	t.Run("malformed file skipped without failing the load", func(t *testing.T) {
		reposDir := t.TempDir()
		newClientRepo(t, reposDir, "bad", map[string]string{usage.FileName: "not json"})
		newClientRepo(t, reposDir, "one", usageJSON(t, "2026-01-01", map[string]map[string]int{pathA: {"2026-05-01": 1}}))

		totals, err := usage.Load(t.Context(), reposDir, now, 90)
		require.NoError(t, err)
		assert.Equal(t, "2026-01-01", totals.Since)
		assert.Equal(t, 1, totals.Paths[pathA].Uses)
	})
}

func TestSourceLoad(t *testing.T) {
	t.Run("loads from its repos dir", func(t *testing.T) {
		reposDir := t.TempDir()
		newClientRepo(t, reposDir, "one", usageJSON(t, "2026-01-01", map[string]map[string]int{pathA: {"2026-05-01": 1}}))

		totals, err := usage.Source{ReposDir: reposDir}.Load(t.Context(), time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), 90)
		require.NoError(t, err)
		assert.Equal(t, 1, totals.Paths[pathA].Uses)
	})
}
