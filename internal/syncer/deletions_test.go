package syncer

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/deletions"
	"claude-memory-sync/internal/domain"
)

const (
	notePath      = "roots/notes/a.md"
	otherNotePath = "roots/notes/b.md"
	claudeMDPath  = "global/CLAUDE.md"
)

func notesConfig(cfg Config, notesDir string) string {
	return claudeConfig(cfg, "local", defaultIncludes, defaultIncludes) + "  notes:\n    path: " + notesDir + "\n    send:\n      include: [\"*.md\"]\n    receive:\n      include: []\n"
}

func clientDeletionPaths(t *testing.T, clientDir string) []string {
	t.Helper()
	file, err := deletions.Parse([]byte(runGit(t, "", "--git-dir", clientDir, "show", "main:"+deletions.FileName)))
	require.NoError(t, err)
	paths := make([]string, 0, len(file.Deleted))
	for _, record := range file.Deleted {
		paths = append(paths, record.Path)
	}
	return paths
}

func errorPathAttr(err error) string {
	for _, attr := range domain.ErrorAttrs(err) {
		if attr.Key == "path" {
			return attr.Value.String()
		}
	}
	return ""
}

func sentSet(t *testing.T, cfg Config) map[string]bool {
	t.Helper()
	set, err := loadPathSet(filepath.Join(cfg.StateDir, sentPathsFile))
	require.NoError(t, err)
	return set
}

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return &logs
}

func TestDeletionRecords(t *testing.T) {
	ctx := context.Background()

	t.Run("a deleted file is recorded and removed from the client repo", func(t *testing.T) {
		cfg, base := newTestConfig(t, "alpha-pc", "-home-alice")
		clientDir := clientBareDir(base, "alpha-pc")
		writeClaudeMD(t, cfg.ClaudeDir, "hello")
		writeFile(t, filepath.Join(cfg.ClaudeDir, "rules", "keep.md"), "keep")
		agent := New(cfg)
		require.NoError(t, agent.RunCycle(ctx))
		assert.NotContains(t, bareLsTree(t, clientDir), deletions.FileName)

		require.NoError(t, os.Remove(filepath.Join(cfg.ClaudeDir, "CLAUDE.md")))
		require.NoError(t, agent.RunCycle(ctx))

		assert.Equal(t, []string{claudeMDPath}, clientDeletionPaths(t, clientDir))
		assert.NotContains(t, bareLsTree(t, clientDir), claudeMDPath)
		assert.NotContains(t, sentSet(t, cfg), claudeMDPath)
	})

	t.Run("a fresh state dir with an existing client repo copies the machine and records nothing", func(t *testing.T) {
		cfg, base := newTestConfig(t, "alpha-pc", "-home-alice")
		clientDir := clientBareDir(base, "alpha-pc")
		seedBareFile(t, clientDir, "global/rules/a.md", "a")
		old := deletions.File{Version: deletions.FormatVersion}.Add([]string{"global/rules/x.md"}, time.Now().Add(-time.Hour))
		content, err := old.Marshal()
		require.NoError(t, err)
		seedBareFile(t, clientDir, deletions.FileName, string(content))

		require.NoError(t, New(cfg).RunCycle(ctx))

		tree := bareLsTree(t, clientDir)
		assert.NotContains(t, tree, "global/rules/a.md")
		assert.Contains(t, tree, deletions.FileName)
		assert.Equal(t, []string{"global/rules/x.md"}, clientDeletionPaths(t, clientDir))
	})

	t.Run("the first run after an upgrade removes absent staged files without a record", func(t *testing.T) {
		cfg, base := newTestConfig(t, "alpha-pc", "-home-alice")
		clientDir := clientBareDir(base, "alpha-pc")
		writeClaudeMD(t, cfg.ClaudeDir, "hello")
		agent := New(cfg)
		require.NoError(t, agent.RunCycle(ctx))
		require.NoError(t, os.Remove(filepath.Join(cfg.StateDir, sentPathsFile)))
		require.NoError(t, os.Remove(filepath.Join(cfg.ClaudeDir, "CLAUDE.md")))

		require.NoError(t, agent.RunCycle(ctx))

		assert.NotContains(t, bareLsTree(t, clientDir), claudeMDPath)
		assert.NotContains(t, bareLsTree(t, clientDir), deletions.FileName)
	})

	t.Run("a narrowed list records nothing and drops the path from the sent list", func(t *testing.T) {
		cfg, base := newTestConfig(t, "alpha-pc", "-home-alice")
		clientDir := clientBareDir(base, "alpha-pc")
		writeClaudeMD(t, cfg.ClaudeDir, "hello")
		writeFile(t, filepath.Join(cfg.ClaudeDir, "rules", "keep.md"), "keep")
		agent := New(cfg)
		require.NoError(t, agent.RunCycle(ctx))

		writeConfig(t, cfg, claudeConfig(cfg, "local", "[rules/*.md]", defaultIncludes))
		require.NoError(t, agent.RunCycle(ctx))

		assert.NotContains(t, bareLsTree(t, clientDir), deletions.FileName)
		assert.NotContains(t, sentSet(t, cfg), claudeMDPath)
		assert.Contains(t, sentSet(t, cfg), "global/rules/keep.md")
	})

	t.Run("a root removed from the config records nothing", func(t *testing.T) {
		cfg, base := newTestConfig(t, "alpha-pc", "-home-alice")
		clientDir := clientBareDir(base, "alpha-pc")
		notesDir := t.TempDir()
		writeClaudeMD(t, cfg.ClaudeDir, "hello")
		writeFile(t, filepath.Join(notesDir, "a.md"), "a")
		writeConfig(t, cfg, notesConfig(cfg, notesDir))
		agent := New(cfg)
		require.NoError(t, agent.RunCycle(ctx))
		require.Contains(t, sentSet(t, cfg), notePath)

		writeConfig(t, cfg, claudeConfig(cfg, "local", defaultIncludes, defaultIncludes))
		require.NoError(t, agent.RunCycle(ctx))

		assert.NotContains(t, bareLsTree(t, clientDir), deletions.FileName)
		assert.NotContains(t, sentSet(t, cfg), notePath)
	})

	t.Run("a missing root directory records nothing and keeps the sent paths until it is back", func(t *testing.T) {
		cfg, base := newTestConfig(t, "alpha-pc", "-home-alice")
		clientDir := clientBareDir(base, "alpha-pc")
		notesDir := filepath.Join(t.TempDir(), "notes")
		writeClaudeMD(t, cfg.ClaudeDir, "hello")
		writeFile(t, filepath.Join(notesDir, "a.md"), "a")
		writeFile(t, filepath.Join(notesDir, "b.md"), "b")
		writeConfig(t, cfg, notesConfig(cfg, notesDir))
		agent := New(cfg)
		require.NoError(t, agent.RunCycle(ctx))
		require.NoError(t, os.RemoveAll(notesDir))
		logs := captureLogs(t)

		require.NoError(t, agent.RunCycle(ctx))

		assert.NotContains(t, bareLsTree(t, clientDir), deletions.FileName)
		assert.Contains(t, sentSet(t, cfg), notePath)
		assert.Contains(t, sentSet(t, cfg), otherNotePath)
		assert.Contains(t, logs.String(), "sync root unavailable")
		assert.Contains(t, logs.String(), "root=notes")

		writeFile(t, filepath.Join(notesDir, "b.md"), "b")
		require.NoError(t, agent.RunCycle(ctx))

		assert.Equal(t, []string{notePath}, clientDeletionPaths(t, clientDir))
		assert.NotContains(t, sentSet(t, cfg), notePath)
	})

	t.Run("a root that sends no file while the sent list had some records nothing", func(t *testing.T) {
		cfg, base := newTestConfig(t, "alpha-pc", "-home-alice")
		clientDir := clientBareDir(base, "alpha-pc")
		notesDir := t.TempDir()
		writeClaudeMD(t, cfg.ClaudeDir, "hello")
		writeFile(t, filepath.Join(notesDir, "a.md"), "a")
		writeConfig(t, cfg, notesConfig(cfg, notesDir))
		agent := New(cfg)
		require.NoError(t, agent.RunCycle(ctx))
		require.NoError(t, os.Remove(filepath.Join(notesDir, "a.md")))
		logs := captureLogs(t)

		require.NoError(t, agent.RunCycle(ctx))

		assert.NotContains(t, bareLsTree(t, clientDir), deletions.FileName)
		assert.Contains(t, sentSet(t, cfg), notePath)
		assert.Contains(t, logs.String(), "sync root unavailable")
	})

	t.Run("a deletion in a plain root is recorded under the roots namespace", func(t *testing.T) {
		cfg, base := newTestConfig(t, "alpha-pc", "-home-alice")
		clientDir := clientBareDir(base, "alpha-pc")
		notesDir := t.TempDir()
		writeFile(t, filepath.Join(notesDir, "a.md"), "a")
		writeFile(t, filepath.Join(notesDir, "b.md"), "b")
		writeConfig(t, cfg, notesConfig(cfg, notesDir))
		agent := New(cfg)
		require.NoError(t, agent.RunCycle(ctx))
		require.NoError(t, os.Remove(filepath.Join(notesDir, "a.md")))

		require.NoError(t, agent.RunCycle(ctx))

		assert.Equal(t, []string{notePath}, clientDeletionPaths(t, clientDir))
		assert.NotContains(t, bareLsTree(t, clientDir), notePath)
	})

	t.Run("a re-created file cancels its record", func(t *testing.T) {
		cfg, base := newTestConfig(t, "alpha-pc", "-home-alice")
		clientDir := clientBareDir(base, "alpha-pc")
		writeClaudeMD(t, cfg.ClaudeDir, "hello")
		writeFile(t, filepath.Join(cfg.ClaudeDir, "rules", "keep.md"), "keep")
		agent := New(cfg)
		require.NoError(t, agent.RunCycle(ctx))
		require.NoError(t, os.Remove(filepath.Join(cfg.ClaudeDir, "CLAUDE.md")))
		require.NoError(t, agent.RunCycle(ctx))
		require.Equal(t, []string{claudeMDPath}, clientDeletionPaths(t, clientDir))

		writeClaudeMD(t, cfg.ClaudeDir, "back")
		require.NoError(t, agent.RunCycle(ctx))

		assert.Empty(t, clientDeletionPaths(t, clientDir))
		assert.Contains(t, bareLsTree(t, clientDir), claudeMDPath)
	})

	t.Run("records older than the retention are pruned", func(t *testing.T) {
		cfg, base := newTestConfig(t, "alpha-pc", "-home-alice")
		clientDir := clientBareDir(base, "alpha-pc")
		writeClaudeMD(t, cfg.ClaudeDir, "hello")
		agent := New(cfg)
		require.NoError(t, agent.RunCycle(ctx))
		now := time.Now()
		file := deletions.File{Version: deletions.FormatVersion}.
			Add([]string{"global/rules/old.md"}, now.Add(-deletionRetention-time.Hour)).
			Add([]string{"global/rules/recent.md"}, now.Add(-time.Hour))
		content, err := file.Marshal()
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(stagingDir(cfg), deletions.FileName), content, 0o600))

		require.NoError(t, agent.RunCycle(ctx))

		assert.Equal(t, []string{"global/rules/recent.md"}, clientDeletionPaths(t, clientDir))
	})

	t.Run("a failed push leaves the sent list unchanged and the deletion is detected again", func(t *testing.T) {
		cfg, base := newTestConfig(t, "alpha-pc", "-home-alice")
		clientDir := clientBareDir(base, "alpha-pc")
		writeClaudeMD(t, cfg.ClaudeDir, "hello")
		writeFile(t, filepath.Join(cfg.ClaudeDir, "rules", "keep.md"), "keep")
		agent := New(cfg)
		require.NoError(t, agent.RunCycle(ctx))
		require.NoError(t, os.Remove(filepath.Join(cfg.ClaudeDir, "CLAUDE.md")))
		hookPath := filepath.Join(clientDir, "hooks", "pre-receive")
		require.NoError(t, os.WriteFile(hookPath, []byte("#!/bin/sh\nexit 1\n"), 0o755))

		require.Error(t, agent.RunCycle(ctx))

		assert.Contains(t, sentSet(t, cfg), claudeMDPath)
		require.NoError(t, os.Remove(hookPath))
		require.NoError(t, agent.RunCycle(ctx))
		assert.Equal(t, []string{claudeMDPath}, clientDeletionPaths(t, clientDir))
		assert.NotContains(t, sentSet(t, cfg), claudeMDPath)
	})

	t.Run("a corrupt sent list fails the cycle and pushes nothing", func(t *testing.T) {
		cfg, base := newTestConfig(t, "alpha-pc", "-home-alice")
		writeClaudeMD(t, cfg.ClaudeDir, "hello")
		path := filepath.Join(cfg.StateDir, sentPathsFile)
		require.NoError(t, os.WriteFile(path, []byte("{not json"), 0o600))

		err := New(cfg).RunCycle(ctx)

		require.ErrorIs(t, err, domain.ErrInternal)
		assert.Equal(t, path, errorPathAttr(err))
		assert.Empty(t, runGit(t, "", "--git-dir", clientBareDir(base, "alpha-pc"), "for-each-ref"))
	})

	t.Run("an unparseable staged deletions file fails the cycle", func(t *testing.T) {
		cfg, base := newTestConfig(t, "alpha-pc", "-home-alice")
		clientDir := clientBareDir(base, "alpha-pc")
		writeClaudeMD(t, cfg.ClaudeDir, "hello")
		agent := New(cfg)
		require.NoError(t, agent.RunCycle(ctx))
		path := filepath.Join(stagingDir(cfg), deletions.FileName)
		require.NoError(t, os.WriteFile(path, []byte("{not json"), 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(cfg.ClaudeDir, "CLAUDE.md"), []byte("changed"), 0o600))

		err := agent.RunCycle(ctx)

		require.ErrorIs(t, err, domain.ErrInternal)
		assert.Equal(t, path, errorPathAttr(err))
		assert.Equal(t, "hello", runGit(t, "", "--git-dir", clientDir, "show", "main:"+claudeMDPath))
	})

	t.Run("deletions.json is never a synced path and never reaches the machine", func(t *testing.T) {
		cfg, base := newTestConfig(t, "alpha-pc", "-home-alice")
		writeClaudeMD(t, cfg.ClaudeDir, "hello")
		seedBareFile(t, canonicalBareDir(base), deletions.FileName, "{}")

		require.NoError(t, New(cfg).RunCycle(ctx))

		assert.NoFileExists(t, filepath.Join(cfg.ClaudeDir, deletions.FileName))
		assert.NoFileExists(t, filepath.Join(cfg.ClaudeDir, "global", deletions.FileName))
		assert.NotContains(t, sentSet(t, cfg), deletions.FileName)
	})
}
