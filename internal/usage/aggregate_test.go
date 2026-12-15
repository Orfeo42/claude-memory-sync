package usage_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/gitutil"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/machinestore"
	"claude-memory-sync/internal/tooladapter/supported"
	"claude-memory-sync/internal/usage"
)

const (
	pathA = "projects/alpha/memory/a.md"
	pathB = "global/skills/deploy/SKILL.md"
)

var (
	converter = machinestore.New(supported.Registry())
	storeA    = layout.Note("alpha", "a.md")
	storeB    = layout.Skill("deploy")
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

func tokensJSON(t *testing.T, since string, tokens map[string]map[string]usage.Tokens) map[string]string {
	t.Helper()
	data, err := usage.File{Version: usage.FormatVersion, Since: since, Tokens: tokens}.Marshal()
	require.NoError(t, err)
	return map[string]string{usage.FileName: string(data)}
}

func TestLoad(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

	t.Run("no clients directory", func(t *testing.T) {
		totals, err := usage.Load(t.Context(), t.TempDir(), converter, now, 90)
		require.NoError(t, err)
		assert.Empty(t, totals.Since)
		assert.Empty(t, totals.Paths)
		assert.NotNil(t, totals.Projects)
		assert.Empty(t, totals.Projects)
	})

	t.Run("two clients summed", func(t *testing.T) {
		reposDir := t.TempDir()
		newClientRepo(t, reposDir, "one", usageJSON(t, "2026-01-01", map[string]map[string]int{pathA: {"2026-05-01": 2, "2026-05-02": 1}}))
		newClientRepo(t, reposDir, "two", usageJSON(t, "2026-01-01", map[string]map[string]int{pathA: {"2026-05-03": 4}, pathB: {"2026-05-04": 1}}))

		totals, err := usage.Load(t.Context(), reposDir, converter, now, 90)
		require.NoError(t, err)
		assert.Equal(t, usage.PathUsage{Uses: 7, LastUsed: "2026-05-03"}, totals.Paths[storeA])
		assert.Equal(t, usage.PathUsage{Uses: 1, LastUsed: "2026-05-04"}, totals.Paths[storeB])
	})

	t.Run("window boundary", func(t *testing.T) {
		reposDir := t.TempDir()
		newClientRepo(t, reposDir, "one", usageJSON(t, "2026-01-01", map[string]map[string]int{pathA: {"2026-03-04": 5, "2026-03-03": 3}}))

		totals, err := usage.Load(t.Context(), reposDir, converter, now, 90)
		require.NoError(t, err)
		assert.Equal(t, 5, totals.Paths[storeA].Uses)
	})

	t.Run("last used beyond the window is still reported", func(t *testing.T) {
		reposDir := t.TempDir()
		newClientRepo(t, reposDir, "one", usageJSON(t, "2025-01-01", map[string]map[string]int{pathA: {"2026-01-10": 2}}))

		totals, err := usage.Load(t.Context(), reposDir, converter, now, 90)
		require.NoError(t, err)
		assert.Equal(t, usage.PathUsage{Uses: 0, LastUsed: "2026-01-10"}, totals.Paths[storeA])
	})

	t.Run("client without file or branch contributes nothing", func(t *testing.T) {
		reposDir := t.TempDir()
		newClientRepo(t, reposDir, "empty", nil)
		newClientRepo(t, reposDir, "nofile", map[string]string{"other.txt": "x"})
		newClientRepo(t, reposDir, "one", usageJSON(t, "2026-02-01", map[string]map[string]int{pathA: {"2026-05-01": 1}}))

		totals, err := usage.Load(t.Context(), reposDir, converter, now, 90)
		require.NoError(t, err)
		assert.Equal(t, "2026-02-01", totals.Since)
		assert.Equal(t, 1, totals.Paths[storeA].Uses)
	})

	t.Run("since is the latest among clients", func(t *testing.T) {
		reposDir := t.TempDir()
		newClientRepo(t, reposDir, "one", usageJSON(t, "2026-01-01", nil))
		newClientRepo(t, reposDir, "two", usageJSON(t, "2026-03-15", nil))

		totals, err := usage.Load(t.Context(), reposDir, converter, now, 90)
		require.NoError(t, err)
		assert.Equal(t, "2026-03-15", totals.Since)
	})

	t.Run("malformed file skipped without failing the load", func(t *testing.T) {
		reposDir := t.TempDir()
		newClientRepo(t, reposDir, "bad", map[string]string{usage.FileName: "not json"})
		newClientRepo(t, reposDir, "one", usageJSON(t, "2026-01-01", map[string]map[string]int{pathA: {"2026-05-01": 1}}))

		totals, err := usage.Load(t.Context(), reposDir, converter, now, 90)
		require.NoError(t, err)
		assert.Equal(t, "2026-01-01", totals.Since)
		assert.Equal(t, 1, totals.Paths[storeA].Uses)
	})
}

func TestLoadTranslatesKeys(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

	t.Run("a skill key and a note key become store paths", func(t *testing.T) {
		reposDir := t.TempDir()
		newClientRepo(t, reposDir, "one", usageJSON(t, "2026-01-01", map[string]map[string]int{pathA: {"2026-05-01": 1}, pathB: {"2026-05-02": 2}}))

		totals, err := usage.Load(t.Context(), reposDir, converter, now, 90)
		require.NoError(t, err)
		assert.Equal(t, map[string]usage.PathUsage{
			storeA: {Uses: 1, LastUsed: "2026-05-01"},
			storeB: {Uses: 2, LastUsed: "2026-05-02"},
		}, totals.Paths)
	})

	t.Run("a key that does not translate is dropped", func(t *testing.T) {
		reposDir := t.TempDir()
		newClientRepo(t, reposDir, "one", usageJSON(t, "2026-01-01", map[string]map[string]int{"projects/alpha/memory/MEMORY.md": {"2026-05-01": 1}, pathA: {"2026-05-01": 1}}))

		totals, err := usage.Load(t.Context(), reposDir, converter, now, 90)
		require.NoError(t, err)
		assert.Equal(t, map[string]usage.PathUsage{storeA: {Uses: 1, LastUsed: "2026-05-01"}}, totals.Paths)
	})

	t.Run("two machines sum onto the same store key", func(t *testing.T) {
		reposDir := t.TempDir()
		newClientRepo(t, reposDir, "one", usageJSON(t, "2026-01-01", map[string]map[string]int{pathB: {"2026-05-01": 2}}))
		newClientRepo(t, reposDir, "two", usageJSON(t, "2026-01-01", map[string]map[string]int{pathB: {"2026-05-03": 3}}))

		totals, err := usage.Load(t.Context(), reposDir, converter, now, 90)
		require.NoError(t, err)
		assert.Equal(t, map[string]usage.PathUsage{storeB: {Uses: 5, LastUsed: "2026-05-03"}}, totals.Paths)
	})
}

func TestLoadTokens(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

	t.Run("two clients summed per project", func(t *testing.T) {
		reposDir := t.TempDir()
		newClientRepo(t, reposDir, "one", tokensJSON(t, "2026-01-01", map[string]map[string]usage.Tokens{
			"HOME-dev-app": {"2026-05-01": {Sessions: 1, Requests: 2, Input: 10, Output: 5}, "2026-05-02": {Requests: 1, Input: 1}},
			"HOME-dev-lib": {"2026-05-03": {Requests: 4, CacheRead: 9}},
		}))
		newClientRepo(t, reposDir, "two", tokensJSON(t, "2026-01-01", map[string]map[string]usage.Tokens{
			"HOME-dev-app": {"2026-05-04": {Sessions: 2, Requests: 3, CacheWrite: 7, StartContext: 8}},
		}))

		totals, err := usage.Load(t.Context(), reposDir, converter, now, 90)
		require.NoError(t, err)
		assert.Equal(t, usage.Tokens{Sessions: 3, Requests: 6, Input: 11, CacheWrite: 7, Output: 5, StartContext: 8}, totals.Projects["HOME-dev-app"])
		assert.Equal(t, usage.Tokens{Requests: 4, CacheRead: 9}, totals.Projects["HOME-dev-lib"])
	})

	t.Run("days at or before the cutoff ignored", func(t *testing.T) {
		reposDir := t.TempDir()
		newClientRepo(t, reposDir, "one", tokensJSON(t, "2026-01-01", map[string]map[string]usage.Tokens{
			"HOME-dev-app": {"2026-03-04": {Requests: 5}, "2026-03-03": {Requests: 3}},
			"HOME-dev-lib": {"2026-03-03": {Requests: 2}},
		}))

		totals, err := usage.Load(t.Context(), reposDir, converter, now, 90)
		require.NoError(t, err)
		assert.Equal(t, usage.Tokens{Requests: 5}, totals.Projects["HOME-dev-app"])
		assert.NotContains(t, totals.Projects, "HOME-dev-lib")
	})

	t.Run("client without tokens leaves projects empty", func(t *testing.T) {
		reposDir := t.TempDir()
		newClientRepo(t, reposDir, "one", usageJSON(t, "2026-01-01", map[string]map[string]int{pathA: {"2026-05-01": 1}}))

		totals, err := usage.Load(t.Context(), reposDir, converter, now, 90)
		require.NoError(t, err)
		assert.Empty(t, totals.Projects)
	})
}

func TestSourceLoad(t *testing.T) {
	t.Run("loads from its repos dir", func(t *testing.T) {
		reposDir := t.TempDir()
		newClientRepo(t, reposDir, "one", usageJSON(t, "2026-01-01", map[string]map[string]int{pathA: {"2026-05-01": 1}}))

		totals, err := usage.Source{ReposDir: reposDir, Converter: converter}.Load(t.Context(), time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), 90)
		require.NoError(t, err)
		assert.Equal(t, 1, totals.Paths[storeA].Uses)
	})
}

func TestTotalsCovers(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

	t.Run("a since day at or before the window start covers it", func(t *testing.T) {
		onStart := usage.Totals{Since: "2026-03-03"}
		earlier := usage.Totals{Since: "2026-01-01"}
		assert.True(t, onStart.Covers(now, 90))
		assert.True(t, earlier.Covers(now, 90))
	})

	t.Run("a later since day does not cover it", func(t *testing.T) {
		later := usage.Totals{Since: "2026-03-04"}
		assert.False(t, later.Covers(now, 90))
	})

	t.Run("no since day covers nothing", func(t *testing.T) {
		empty := usage.Totals{}
		assert.False(t, empty.Covers(now, 90))
	})
}
