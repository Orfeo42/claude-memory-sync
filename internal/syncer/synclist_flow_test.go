package syncer

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/synclist"
	"claude-memory-sync/internal/usage"
)

func writeConfig(t *testing.T, cfg Config, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(cfg.ConfigPath), 0o700))
	require.NoError(t, os.WriteFile(cfg.ConfigPath, []byte(content), 0o600))
}

const defaultIncludes = "[CLAUDE.md, rules/*.md, skills, agents, projects/*/memory]"

func claudeConfig(cfg Config, conflict, send, receive string) string {
	return "conflict: " + conflict + "\nroots:\n  claude:\n    path: " + cfg.ClaudeDir + "\n    kind: claude\n    send:\n      include: " + send + "\n    receive:\n      include: " + receive + "\n"
}

func TestRunCycleConfig(t *testing.T) {
	ctx := context.Background()

	t.Run("missing file is created with the defaults", func(t *testing.T) {
		cfg, _ := newTestConfig(t, "host-a", "-home-alice")

		require.NoError(t, New(cfg).RunCycle(ctx))

		want, err := claudeClient(cfg.ClaudeDir).Marshal()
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
		content := claudeConfig(cfg, "remote", defaultIncludes, defaultIncludes)
		writeConfig(t, cfg, content)

		require.NoError(t, New(cfg).RunCycle(ctx))
		require.NoError(t, New(cfg).RunCycle(ctx))

		got, err := os.ReadFile(cfg.ConfigPath)
		require.NoError(t, err)
		assert.Equal(t, content, string(got))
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
		writeConfig(t, cfg, claudeConfig(cfg, "local", "[]", defaultIncludes))
		agent := New(cfg)
		require.NoError(t, agent.RunCycle(ctx))
		assert.NotContains(t, bareLsTreeOrEmpty(t, clientBareDir(base, "host-a")), "global/CLAUDE.md")

		writeConfig(t, cfg, claudeConfig(cfg, "local", "[CLAUDE.md]", defaultIncludes))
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

		want, err := claudeClient(cfg.ClaudeDir).Marshal()
		require.NoError(t, err)
		got, err := os.ReadFile(filepath.Join(stagingDir(cfg), synclist.FileName))
		require.NoError(t, err)
		assert.Equal(t, string(want), string(got))
		assert.Equal(t, 1, bareCommitCount(t, clientBareDir(base, "host-a")))
		assert.Contains(t, bareLsTree(t, clientBareDir(base, "host-a")), synclist.FileName)
	})

	t.Run("a path only in send is pushed and not applied from canonical", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-alice")
		writeConfig(t, cfg, claudeConfig(cfg, "local", "[CLAUDE.md]", "[agents]"))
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
		writeConfig(t, cfg, claudeConfig(cfg, "local", "[CLAUDE.md]", "[agents]"))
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
		writeConfig(t, cfg, claudeConfig(cfg, "local", "[commands]", "[commands]"))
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
		writeConfig(t, cfg, claudeConfig(cfg, "local", "[]", defaultIncludes))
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
		writeConfig(t, cfg, claudeConfig(cfg, conflict, defaultIncludes, defaultIncludes))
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

func twoRootConfig(cfg Config, notesDir string) string {
	return "roots:\n" +
		"  claude:\n    path: " + cfg.ClaudeDir + "\n    kind: claude\n    send:\n      include: [CLAUDE.md]\n    receive:\n      include: [agents]\n" +
		"  notes:\n    path: " + notesDir + "\n    kind: plain\n    send:\n      include: [docs]\n    receive:\n      include: [docs, inbox]\n"
}

func TestRunCycleRoots(t *testing.T) {
	ctx := context.Background()

	t.Run("a claude and a plain root are sent and received end to end", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-alice")
		notesDir := t.TempDir()
		writeConfig(t, cfg, twoRootConfig(cfg, notesDir))
		writeClaudeMD(t, cfg.ClaudeDir, "hello")
		writeFile(t, filepath.Join(notesDir, "docs", "a.md"), "plain note")
		writeFile(t, filepath.Join(notesDir, "private", "p.md"), "private")
		seedBareFile(t, canonicalBareDir(base), "global/agents/a.md", "agent")
		seedBareFile(t, canonicalBareDir(base), "roots/notes/inbox/b.md", "inbound")

		require.NoError(t, New(cfg).RunCycle(ctx))

		tree := bareLsTree(t, clientBareDir(base, "host-a"))
		assert.Contains(t, tree, "global/CLAUDE.md")
		assert.Contains(t, tree, "roots/notes/docs/a.md")
		assert.NotContains(t, tree, "roots/notes/private/p.md")
		assert.NotContains(t, tree, "roots/notes/inbox/b.md")
		assert.Equal(t, "plain note", readFile(t, filepath.Join(stagingDir(cfg), "roots", "notes", "docs", "a.md")))
		assert.Equal(t, "agent", readFile(t, filepath.Join(cfg.ClaudeDir, "agents", "a.md")))
		assert.Equal(t, "inbound", readFile(t, filepath.Join(notesDir, "inbox", "b.md")))
	})

	t.Run("a canonical change to a plain file replaces the local one", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-alice")
		notesDir := t.TempDir()
		writeConfig(t, cfg, twoRootConfig(cfg, notesDir))
		seedBareFile(t, canonicalBareDir(base), "roots/notes/inbox/b.md", "v1")
		agent := New(cfg)
		require.NoError(t, agent.RunCycle(ctx))

		seedBareFile(t, canonicalBareDir(base), "roots/notes/inbox/b.md", "v2")
		require.NoError(t, agent.RunCycle(ctx))
		assert.Equal(t, "v2", readFile(t, filepath.Join(notesDir, "inbox", "b.md")))

		removeBareFile(t, canonicalBareDir(base), "roots/notes/inbox/b.md")
		require.NoError(t, agent.RunCycle(ctx))
		assert.NoFileExists(t, filepath.Join(notesDir, "inbox", "b.md"))
	})

	t.Run("a canonical path of a root this machine lacks is neither written nor logged", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-alice")
		notesDir := t.TempDir()
		writeConfig(t, cfg, twoRootConfig(cfg, notesDir))
		seedBareFile(t, canonicalBareDir(base), "roots/other/docs/x.md", "x")
		var logs bytes.Buffer
		previous := slog.Default()
		slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
		t.Cleanup(func() { slog.SetDefault(previous) })

		require.NoError(t, New(cfg).RunCycle(ctx))

		assert.NotContains(t, logs.String(), "unmappable")
		assert.NoDirExists(t, filepath.Join(notesDir, "docs"))
		assert.NoDirExists(t, filepath.Join(cfg.ClaudeDir, "roots"))
	})

	t.Run("a home relative root path expands to the home directory", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-alice")
		home := t.TempDir()
		t.Setenv("HOME", home)
		writeConfig(t, cfg, twoRootConfig(cfg, "~/notes"))
		writeFile(t, filepath.Join(home, "notes", "docs", "a.md"), "plain note")

		require.NoError(t, New(cfg).RunCycle(ctx))

		assert.Contains(t, bareLsTree(t, clientBareDir(base, "host-a")), "roots/notes/docs/a.md")
	})

	t.Run("a relative root path fails the cycle before any git work", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-alice")
		writeConfig(t, cfg, twoRootConfig(cfg, "notes/relative"))

		err := New(cfg).RunCycle(ctx)

		require.ErrorIs(t, err, domain.ErrValidation)
		assert.NoDirExists(t, stagingDir(cfg))
		assert.Empty(t, bareLsTreeOrEmpty(t, clientBareDir(base, "host-a")))
	})

	t.Run("a missing plain root directory is scanned as empty", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-alice")
		writeConfig(t, cfg, twoRootConfig(cfg, filepath.Join(t.TempDir(), "absent")))
		writeClaudeMD(t, cfg.ClaudeDir, "hello")

		require.NoError(t, New(cfg).RunCycle(ctx))

		assert.Contains(t, bareLsTree(t, clientBareDir(base, "host-a")), "global/CLAUDE.md")
	})

	t.Run("a write for a plain root cannot escape its directory", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-alice")
		notesDir := t.TempDir()
		outside := t.TempDir()
		require.NoError(t, os.Symlink(outside, filepath.Join(notesDir, "docs")))
		writeConfig(t, cfg, twoRootConfig(cfg, notesDir))
		seedBareFile(t, canonicalBareDir(base), "roots/notes/docs/x.md", "x")

		err := New(cfg).RunCycle(ctx)

		require.Error(t, err)
		assert.NoFileExists(t, filepath.Join(outside, "x.md"))
	})

	t.Run("the slug prefix applies only to the claude root", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-alice")
		notesDir := t.TempDir()
		writeConfig(t, cfg, "roots:\n  notes:\n    path: "+notesDir+"\n    kind: plain\n    send:\n      include: [projects]\n")
		writeFile(t, filepath.Join(notesDir, "projects", "C--other", "memory", "n.md"), "plain")

		require.NoError(t, New(cfg).RunCycle(ctx))

		assert.Contains(t, bareLsTree(t, clientBareDir(base, "host-a")), "roots/notes/projects/C--other/memory/n.md")
	})
}

func TestRunCycleConfigSeed(t *testing.T) {
	ctx := context.Background()

	t.Run("a created config takes the claude dir from the seed", func(t *testing.T) {
		cfg, _ := newTestConfig(t, "host-a", "-home-alice")

		require.NoError(t, New(cfg).RunCycle(ctx))

		client, err := synclist.ParseClient([]byte(readFile(t, cfg.ConfigPath)))
		require.NoError(t, err)
		assert.Equal(t, cfg.ClaudeDir, client.Roots[synclist.DefaultRootName].Path)
	})

	t.Run("an empty seed leaves the default claude path", func(t *testing.T) {
		cfg, _ := newTestConfig(t, "host-a", "-home-alice")
		t.Setenv("HOME", t.TempDir())
		cfg.ClaudeDir = ""

		require.NoError(t, New(cfg).RunCycle(ctx))

		client, err := synclist.ParseClient([]byte(readFile(t, cfg.ConfigPath)))
		require.NoError(t, err)
		assert.Equal(t, synclist.DefaultClient().Roots[synclist.DefaultRootName].Path, client.Roots[synclist.DefaultRootName].Path)
	})

	t.Run("the seed is not applied to an existing config", func(t *testing.T) {
		cfg, _ := newTestConfig(t, "host-a", "-home-alice")
		configured := t.TempDir()
		writeConfig(t, cfg, claudeConfig(Config{ClaudeDir: configured}, "local", defaultIncludes, defaultIncludes))
		writeClaudeMD(t, configured, "from configured")
		writeClaudeMD(t, cfg.ClaudeDir, "from seed")

		require.NoError(t, New(cfg).RunCycle(ctx))

		assert.Equal(t, "from configured", readFile(t, filepath.Join(stagingDir(cfg), "global", "CLAUDE.md")))
	})
}

func TestRunCycleWithoutClaudeRoot(t *testing.T) {
	ctx := context.Background()

	t.Run("usage and the knowledge mirror are skipped without error", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-alice")
		cfg.KnowledgeMirror = true
		seedKnowledgeCanonical(t, base)
		seedBareFile(t, canonicalBareDir(base), "global/rules/a.md", "a")
		notesDir := t.TempDir()
		writeConfig(t, cfg, "roots:\n  notes:\n    path: "+notesDir+"\n    kind: plain\n    send:\n      include: [docs]\n    receive:\n      include: [docs]\n")
		writeFile(t, filepath.Join(notesDir, "docs", "a.md"), "plain note")
		writeSessionLog(t, cfg.ClaudeDir, "s.jsonl", "t1")
		var logs bytes.Buffer
		previous := slog.Default()
		slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
		t.Cleanup(func() { slog.SetDefault(previous) })

		require.NoError(t, New(cfg).RunCycle(ctx))

		tree := bareLsTree(t, clientBareDir(base, "host-a"))
		assert.Contains(t, tree, "roots/notes/docs/a.md")
		assert.NotContains(t, tree, usage.FileName)
		assert.NoDirExists(t, filepath.Join(cfg.ClaudeDir, "knowledge"))
		assert.NoDirExists(t, filepath.Join(notesDir, "knowledge"))
		assert.NoFileExists(t, filepath.Join(cfg.StateDir, usageStateFile))
		assert.NotContains(t, logs.String(), "unmappable")
	})
}
