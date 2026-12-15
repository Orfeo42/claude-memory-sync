package syncer

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/synclist"
)

func writeConfig(t *testing.T, cfg Config, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(cfg.ConfigPath), 0o700))
	require.NoError(t, os.WriteFile(cfg.ConfigPath, []byte(content), 0o600))
}

func TestRunCycleConfig(t *testing.T) {
	ctx := context.Background()

	t.Run("missing file is created with the defaults", func(t *testing.T) {
		cfg, _ := newTestConfig(t, "host-a", "-home-alice")

		require.NoError(t, New(cfg).RunCycle(ctx))

		want, err := synclist.DefaultClient().Marshal()
		require.NoError(t, err)
		got, err := os.ReadFile(cfg.ConfigPath)
		require.NoError(t, err)
		assert.Equal(t, string(want), string(got))
		info, err := os.Stat(cfg.ConfigPath)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
		dirInfo, err := os.Stat(filepath.Dir(cfg.ConfigPath))
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o700), dirInfo.Mode().Perm())
	})

	t.Run("an existing file is not overwritten", func(t *testing.T) {
		cfg, _ := newTestConfig(t, "host-a", "-home-alice")
		writeConfig(t, cfg, "conflict: remote\n")

		require.NoError(t, New(cfg).RunCycle(ctx))
		require.NoError(t, New(cfg).RunCycle(ctx))

		got, err := os.ReadFile(cfg.ConfigPath)
		require.NoError(t, err)
		assert.Equal(t, "conflict: remote\n", string(got))
	})

	t.Run("an invalid file fails the cycle before any git work", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-alice")
		writeClaudeMD(t, cfg.ClaudeDir, "hello")
		writeConfig(t, cfg, "conflict: sideways\n")

		err := New(cfg).RunCycle(ctx)

		require.Error(t, err)
		assert.NoDirExists(t, stagingDir(cfg))
		assert.NoDirExists(t, mirrorDir(cfg))
		assert.Empty(t, bareLsTreeOrEmpty(t, clientBareDir(base, "host-a")))
	})

	t.Run("an edit between two cycles takes effect", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-alice")
		writeClaudeMD(t, cfg.ClaudeDir, "hello")
		writeConfig(t, cfg, "send:\n  include: []\n")
		agent := New(cfg)
		require.NoError(t, agent.RunCycle(ctx))
		assert.NotContains(t, bareLsTreeOrEmpty(t, clientBareDir(base, "host-a")), "global/CLAUDE.md")

		writeConfig(t, cfg, "send:\n  include: [CLAUDE.md]\n")
		require.NoError(t, agent.RunCycle(ctx))

		assert.Contains(t, bareLsTreeOrEmpty(t, clientBareDir(base, "host-a")), "global/CLAUDE.md")
	})
}

func bareLsTreeOrEmpty(t *testing.T, gitDir string) []string {
	t.Helper()
	if _, err := os.Stat(filepath.Join(gitDir, "refs", "heads", "main")); err != nil {
		if _, packErr := os.Stat(filepath.Join(gitDir, "packed-refs")); packErr != nil {
			return nil
		}
	}
	return bareLsTree(t, gitDir)
}

func TestRunCycleUpSyncList(t *testing.T) {
	ctx := context.Background()

	t.Run("writes the effective sync.yaml and keeps it across cycles", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-alice")
		writeClaudeMD(t, cfg.ClaudeDir, "hello")
		agent := New(cfg)

		require.NoError(t, agent.RunCycle(ctx))
		require.NoError(t, agent.RunCycle(ctx))

		want, err := synclist.DefaultClient().Marshal()
		require.NoError(t, err)
		got, err := os.ReadFile(filepath.Join(stagingDir(cfg), synclist.FileName))
		require.NoError(t, err)
		assert.Equal(t, string(want), string(got))
		assert.Equal(t, 1, bareCommitCount(t, clientBareDir(base, "host-a")))
		assert.Contains(t, bareLsTree(t, clientBareDir(base, "host-a")), synclist.FileName)
	})

	t.Run("a path only in send is pushed and not applied from canonical", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-alice")
		writeConfig(t, cfg, "send:\n  include: [CLAUDE.md]\nreceive:\n  include: [agents]\n")
		writeClaudeMD(t, cfg.ClaudeDir, "hello")
		seedBareFile(t, canonicalBareDir(base), "global/CLAUDE.md", "canonical claude")
		seedBareFile(t, canonicalBareDir(base), "global/agents/a.md", "agent")

		require.NoError(t, New(cfg).RunCycle(ctx))

		assert.Contains(t, bareLsTree(t, clientBareDir(base, "host-a")), "global/CLAUDE.md")
		content, err := os.ReadFile(filepath.Join(cfg.ClaudeDir, "CLAUDE.md"))
		require.NoError(t, err)
		assert.Equal(t, "hello", string(content))
	})

	t.Run("a path only in receive is applied and not pushed", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-alice")
		writeConfig(t, cfg, "send:\n  include: [CLAUDE.md]\nreceive:\n  include: [agents]\n")
		writeClaudeMD(t, cfg.ClaudeDir, "hello")
		seedBareFile(t, canonicalBareDir(base), "global/agents/a.md", "agent")

		require.NoError(t, New(cfg).RunCycle(ctx))

		content, err := os.ReadFile(filepath.Join(cfg.ClaudeDir, "agents", "a.md"))
		require.NoError(t, err)
		assert.Equal(t, "agent", string(content))
		assert.NotContains(t, bareLsTree(t, clientBareDir(base, "host-a")), "global/agents/a.md")
	})

	t.Run("a file outside the old whitelist is synced when listed", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-alice")
		writeConfig(t, cfg, "send:\n  include: [commands]\nreceive:\n  include: [commands]\n")
		writeFile(t, filepath.Join(cfg.ClaudeDir, "commands", "x.md"), "cmd")
		seedBareFile(t, canonicalBareDir(base), "global/commands/y.md", "other")

		require.NoError(t, New(cfg).RunCycle(ctx))

		assert.Contains(t, bareLsTree(t, clientBareDir(base, "host-a")), "global/commands/x.md")
		assert.FileExists(t, filepath.Join(cfg.ClaudeDir, "commands", "y.md"))
	})
}

func TestRunCycleServerList(t *testing.T) {
	ctx := context.Background()

	t.Run("a path excluded by the server list is neither deleted nor overwritten", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-alice")
		seedBareFile(t, canonicalBareDir(base), "global/rules/a.md", "a")
		seedBareFile(t, canonicalBareDir(base), "global/rules/b.md", "b")
		agent := New(cfg)
		require.NoError(t, agent.RunCycle(ctx))
		localA := filepath.Join(cfg.ClaudeDir, "rules", "a.md")
		localB := filepath.Join(cfg.ClaudeDir, "rules", "b.md")
		require.FileExists(t, localA)
		require.FileExists(t, localB)

		seedBareFile(t, canonicalBareDir(base), synclist.FileName, "include: [global/rules/b.md]\n")
		removeBareFile(t, canonicalBareDir(base), "global/rules/a.md")
		seedBareFile(t, canonicalBareDir(base), "global/rules/b.md", "b changed")
		require.NoError(t, agent.RunCycle(ctx))

		assert.FileExists(t, localA)
		content, err := os.ReadFile(localB)
		require.NoError(t, err)
		assert.Equal(t, "b changed", string(content))
	})

	t.Run("a canonical change outside the server list does not overwrite", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-alice")
		seedBareFile(t, canonicalBareDir(base), "global/rules/a.md", "a")
		agent := New(cfg)
		require.NoError(t, agent.RunCycle(ctx))

		seedBareFile(t, canonicalBareDir(base), synclist.FileName, "include: [global/agents]\n")
		seedBareFile(t, canonicalBareDir(base), "global/rules/a.md", "a changed")
		require.NoError(t, agent.RunCycle(ctx))

		content, err := os.ReadFile(filepath.Join(cfg.ClaudeDir, "rules", "a.md"))
		require.NoError(t, err)
		assert.Equal(t, "a", string(content))
	})

	t.Run("without a server file every canonical path counts", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-alice")
		seedBareFile(t, canonicalBareDir(base), "global/rules/a.md", "a")

		require.NoError(t, New(cfg).RunCycle(ctx))

		assert.FileExists(t, filepath.Join(cfg.ClaudeDir, "rules", "a.md"))
	})

	t.Run("the root sync.yaml never reaches the claude dir", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-alice")
		seedBareFile(t, canonicalBareDir(base), "global/rules/a.md", "a")
		seedBareFile(t, canonicalBareDir(base), synclist.FileName, "include: [global/rules]\n")

		require.NoError(t, New(cfg).RunCycle(ctx))

		assert.NoFileExists(t, filepath.Join(cfg.ClaudeDir, synclist.FileName))
		assert.NoFileExists(t, filepath.Join(cfg.ClaudeDir, "global", synclist.FileName))
	})

	t.Run("an invalid server file fails the cycle and applies nothing", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-alice")
		seedBareFile(t, canonicalBareDir(base), "global/rules/a.md", "a")
		seedBareFile(t, canonicalBareDir(base), synclist.FileName, "bogus: true\n")

		err := New(cfg).RunCycle(ctx)

		require.Error(t, err)
		assert.NoFileExists(t, filepath.Join(cfg.ClaudeDir, "rules", "a.md"))
	})
}

func TestRunCycleSettleScope(t *testing.T) {
	ctx := context.Background()

	t.Run("a local-only file the machine does not send is kept", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-alice")
		writeConfig(t, cfg, "send:\n  include: []\n")
		localFile := writeRule(t, cfg.ClaudeDir, "mine")
		agent := New(cfg)
		require.NoError(t, agent.RunCycle(ctx))

		seedBareFile(t, canonicalBareDir(base), "global/rules/other.md", "other")
		advanceMarker(t, clientBareDir(base, "host-a"))
		require.NoError(t, agent.RunCycle(ctx))

		content, err := os.ReadFile(localFile)
		require.NoError(t, err)
		assert.Equal(t, "mine", string(content))
	})

	t.Run("a local-only file the machine sends is deleted", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-alice")
		localFile := writeRule(t, cfg.ClaudeDir, "mine")
		agent := New(cfg)
		require.NoError(t, agent.RunCycle(ctx))

		seedBareFile(t, canonicalBareDir(base), "global/rules/other.md", "other")
		advanceMarker(t, clientBareDir(base, "host-a"))
		require.NoError(t, agent.RunCycle(ctx))

		assert.NoFileExists(t, localFile)
	})
}

func TestRunCycleConflict(t *testing.T) {
	ctx := context.Background()

	bothChanged := func(t *testing.T, conflict string) (Config, string, string) {
		t.Helper()
		cfg, base := newTestConfig(t, "host-a", "-home-alice")
		writeConfig(t, cfg, "conflict: "+conflict+"\n")
		seedBareFile(t, canonicalBareDir(base), "global/rules/example.md", "base")
		agent := New(cfg)
		require.NoError(t, agent.RunCycle(ctx))

		localFile := filepath.Join(cfg.ClaudeDir, "rules", "example.md")
		require.NoError(t, os.WriteFile(localFile, []byte("local edit"), 0o600))
		seedBareFile(t, canonicalBareDir(base), "global/rules/example.md", "remote edit")
		return cfg, base, localFile
	}

	t.Run("local keeps the local file", func(t *testing.T) {
		cfg, _, localFile := bothChanged(t, "local")

		require.NoError(t, New(cfg).RunCycle(ctx))

		content, err := os.ReadFile(localFile)
		require.NoError(t, err)
		assert.Equal(t, "local edit", string(content))
	})

	t.Run("remote replaces the local file", func(t *testing.T) {
		cfg, _, localFile := bothChanged(t, "remote")

		require.NoError(t, New(cfg).RunCycle(ctx))

		content, err := os.ReadFile(localFile)
		require.NoError(t, err)
		assert.Equal(t, "remote edit", string(content))
	})

	t.Run("remote deletes the local file when canonical removed it", func(t *testing.T) {
		cfg, base, localFile := bothChanged(t, "remote")
		removeBareFile(t, canonicalBareDir(base), "global/rules/example.md")

		require.NoError(t, New(cfg).RunCycle(ctx))

		assert.NoFileExists(t, localFile)
	})
}
