package syncer

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/synclist"
	"claude-memory-sync/internal/usage"
)

const (
	foreignRuleA = "global/rules/a.md"
	foreignRuleB = "global/rules/b.md"
)

func foreignSet(t *testing.T, cfg Config) map[string]bool {
	t.Helper()
	set, err := loadPathSet(filepath.Join(cfg.StateDir, foreignPathsFile))
	require.NoError(t, err)
	return set
}

func TestForeignPaths(t *testing.T) {
	t.Run("fresh state dir with empty local root keeps every adopted file and still down-syncs canonical", func(t *testing.T) {
		cfg, base := newTestConfig(t, "alpha-pc", "-home-alice")
		clientDir := clientBareDir(base, "alpha-pc")
		seedBareFile(t, clientDir, foreignRuleA, "a")
		seedBareFile(t, clientDir, foreignRuleB, "b")
		seedBareFile(t, canonicalBareDir(base), "global/rules/c.md", "c")

		require.NoError(t, New(cfg).RunCycle(context.Background()))

		tree := bareLsTree(t, clientDir)
		assert.Contains(t, tree, foreignRuleA)
		assert.Contains(t, tree, foreignRuleB)
		content, err := os.ReadFile(filepath.Join(cfg.ClaudeDir, "rules", "c.md"))
		require.NoError(t, err)
		assert.Equal(t, "c", string(content))
		assert.Equal(t, map[string]bool{foreignRuleA: true, foreignRuleB: true}, foreignSet(t, cfg))
	})

	t.Run("a file that arrived locally leaves the set and its deletion is pushed", func(t *testing.T) {
		cfg, base := newTestConfig(t, "alpha-pc", "-home-alice")
		clientDir := clientBareDir(base, "alpha-pc")
		seedBareFile(t, clientDir, foreignRuleA, "a")
		seedBareFile(t, canonicalBareDir(base), foreignRuleA, "a")
		agent := New(cfg)

		require.NoError(t, agent.RunCycle(context.Background()))
		require.FileExists(t, filepath.Join(cfg.ClaudeDir, "rules", "a.md"))
		assert.Contains(t, bareLsTree(t, clientDir), foreignRuleA)

		require.NoError(t, agent.RunCycle(context.Background()))
		assert.NotContains(t, foreignSet(t, cfg), foreignRuleA)

		require.NoError(t, os.Remove(filepath.Join(cfg.ClaudeDir, "rules", "a.md")))
		require.NoError(t, agent.RunCycle(context.Background()))
		assert.NotContains(t, bareLsTree(t, clientDir), foreignRuleA)
	})

	t.Run("a foreign file that never appears locally stays in the client repo", func(t *testing.T) {
		cfg, base := newTestConfig(t, "alpha-pc", "-home-alice")
		clientDir := clientBareDir(base, "alpha-pc")
		seedBareFile(t, clientDir, foreignRuleA, "a")
		agent := New(cfg)

		require.NoError(t, agent.RunCycle(context.Background()))
		require.NoError(t, agent.RunCycle(context.Background()))
		require.NoError(t, agent.RunCycle(context.Background()))

		assert.Contains(t, bareLsTree(t, clientDir), foreignRuleA)
	})

	t.Run("partial local root pushes local content and keeps absent files", func(t *testing.T) {
		cfg, base := newTestConfig(t, "alpha-pc", "-home-alice")
		clientDir := clientBareDir(base, "alpha-pc")
		seedBareFile(t, clientDir, foreignRuleA, "old a")
		seedBareFile(t, clientDir, foreignRuleB, "b")
		require.NoError(t, os.MkdirAll(filepath.Join(cfg.ClaudeDir, "rules"), 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(cfg.ClaudeDir, "rules", "a.md"), []byte("new a"), 0o600))

		require.NoError(t, New(cfg).RunCycle(context.Background()))

		assert.Equal(t, "new a", runGit(t, "", "--git-dir", clientDir, "show", "main:"+foreignRuleA))
		assert.Contains(t, bareLsTree(t, clientDir), foreignRuleB)
		assert.Equal(t, map[string]bool{foreignRuleB: true}, foreignSet(t, cfg))
	})

	t.Run("existing installation without a foreign set file pushes local deletions", func(t *testing.T) {
		cfg, base := newTestConfig(t, "alpha-pc", "-home-alice")
		writeClaudeMD(t, cfg.ClaudeDir, "hello")
		agent := New(cfg)
		require.NoError(t, agent.RunCycle(context.Background()))

		require.NoError(t, os.Remove(filepath.Join(cfg.ClaudeDir, "CLAUDE.md")))
		require.NoError(t, agent.RunCycle(context.Background()))

		assert.NotContains(t, bareLsTree(t, clientBareDir(base, "alpha-pc")), "global/CLAUDE.md")
		assert.NoFileExists(t, filepath.Join(cfg.StateDir, foreignPathsFile))
	})

	t.Run("corrupt foreign set file fails the cycle and pushes nothing", func(t *testing.T) {
		cfg, base := newTestConfig(t, "alpha-pc", "-home-alice")
		writeClaudeMD(t, cfg.ClaudeDir, "hello")
		path := filepath.Join(cfg.StateDir, foreignPathsFile)
		require.NoError(t, os.WriteFile(path, []byte("{not json"), 0o600))

		err := New(cfg).RunCycle(context.Background())

		require.ErrorIs(t, err, domain.ErrInternal)
		assert.Contains(t, err.Error(), "parse foreign paths")
		out := runGit(t, "", "--git-dir", clientBareDir(base, "alpha-pc"), "for-each-ref")
		assert.Empty(t, out)
	})

	t.Run("root files are never in the foreign set", func(t *testing.T) {
		cfg, base := newTestConfig(t, "alpha-pc", "-home-alice")
		clientDir := clientBareDir(base, "alpha-pc")
		seedBareFile(t, clientDir, usage.FileName, "{}")
		seedBareFile(t, clientDir, synclist.FileName, "send: {}")
		seedBareFile(t, clientDir, foreignRuleA, "a")

		require.NoError(t, New(cfg).RunCycle(context.Background()))

		assert.Equal(t, map[string]bool{foreignRuleA: true}, foreignSet(t, cfg))
	})
}

func TestPathSet(t *testing.T) {
	t.Run("missing file is an empty set", func(t *testing.T) {
		set, err := loadPathSet(filepath.Join(t.TempDir(), "missing.json"))
		require.NoError(t, err)
		assert.Empty(t, set)
	})

	t.Run("round-trips a saved set", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "state", "set.json")
		want := map[string]bool{foreignRuleA: true, foreignRuleB: true}

		require.NoError(t, savePathSet(path, want))

		got, err := loadPathSet(path)
		require.NoError(t, err)
		assert.Equal(t, want, got)
	})
}
