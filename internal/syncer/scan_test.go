package syncer

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/manifest"
	"claude-memory-sync/internal/synclist"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
}

func entryPaths(m manifest.Manifest) []string {
	paths := make([]string, 0, len(m))
	for _, e := range m {
		paths = append(paths, e.Path)
	}
	return paths
}

func TestScanLocal(t *testing.T) {
	t.Run("default lists give the old whitelist", func(t *testing.T) {
		claudeDir := t.TempDir()
		writeFile(t, filepath.Join(claudeDir, "CLAUDE.md"), "global claude")
		writeFile(t, filepath.Join(claudeDir, "rules", "a.md"), "rule a")
		writeFile(t, filepath.Join(claudeDir, "rules", "sub", "b.md"), "rule b")
		writeFile(t, filepath.Join(claudeDir, "skills", "x", "SKILL.md"), "skill")
		writeFile(t, filepath.Join(claudeDir, "skills", "synced", "y"), "synced")
		writeFile(t, filepath.Join(claudeDir, "agents", "a.md"), "agent")
		writeFile(t, filepath.Join(claudeDir, "projects", "-home-alice", "memory", "n.md"), "home notes")
		writeFile(t, filepath.Join(claudeDir, "projects", "-home-alice-dev-app", "memory", "sub", "a.md"), "app notes")
		writeFile(t, filepath.Join(claudeDir, "projects", "-home-alice", "session.jsonl"), "session")

		result, err := scanLocal(newRootSet(t, claudeClient(claudeDir), "-home-alice"))
		require.NoError(t, err)

		want := []string{
			"global/CLAUDE.md",
			"global/rules/a.md",
			"global/skills/x/SKILL.md",
			"global/agents/a.md",
			"projects/HOME/memory/n.md",
			"projects/HOME-dev-app/memory/sub/a.md",
		}
		assert.ElementsMatch(t, want, entryPaths(result.send))
		assert.ElementsMatch(t, want, entryPaths(result.receive))
		assert.Equal(t, filepath.Join(claudeDir, "skills", "x", "SKILL.md"), result.paths["global/skills/x/SKILL.md"])
		assert.Equal(t, filepath.Join(claudeDir, "projects", "-home-alice-dev-app", "memory", "sub", "a.md"), result.paths["projects/HOME-dev-app/memory/sub/a.md"])
	})

	t.Run("hashes the file content", func(t *testing.T) {
		claudeDir := t.TempDir()
		path := filepath.Join(claudeDir, "CLAUDE.md")
		writeFile(t, path, "global claude")

		result, err := scanLocal(newRootSet(t, claudeClient(claudeDir), "-home-alice"))
		require.NoError(t, err)

		wantSum, err := manifest.HashFile(path)
		require.NoError(t, err)
		require.Len(t, result.send, 1)
		assert.Equal(t, wantSum, result.send[0].SHA256)
	})

	t.Run("skips project slugs not matching the configured prefix", func(t *testing.T) {
		claudeDir := t.TempDir()
		writeFile(t, filepath.Join(claudeDir, "projects", "C--Users-x-project", "memory", "notes.md"), "notes")

		result, err := scanLocal(newRootSet(t, claudeClient(claudeDir), "-home-alice"))
		require.NoError(t, err)
		assert.Empty(t, result.send)
	})

	t.Run("skips symlinked files and directories", func(t *testing.T) {
		claudeDir := t.TempDir()
		external := t.TempDir()
		writeFile(t, filepath.Join(external, "real.md"), "real")
		writeFile(t, filepath.Join(external, "dir", "SKILL.md"), "skill")
		require.NoError(t, os.Symlink(filepath.Join(external, "real.md"), filepath.Join(claudeDir, "CLAUDE.md")))
		require.NoError(t, os.MkdirAll(filepath.Join(claudeDir, "rules"), 0o755))
		require.NoError(t, os.Symlink(filepath.Join(external, "real.md"), filepath.Join(claudeDir, "rules", "go.md")))
		require.NoError(t, os.Symlink(filepath.Join(external, "dir"), filepath.Join(claudeDir, "skills")))

		result, err := scanLocal(newRootSet(t, claudeClient(claudeDir), "-home-alice"))
		require.NoError(t, err)
		assert.Empty(t, result.send)
		assert.Empty(t, result.receive)
	})

	t.Run("handles a missing claude dir and empty dirs", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "absent")
		result, err := scanLocal(newRootSet(t, claudeClient(missing), "-home-alice"))
		require.NoError(t, err)
		assert.Empty(t, result.send)
		assert.Empty(t, result.paths)

		result, err = scanLocal(newRootSet(t, claudeClient(t.TempDir()), "-home-alice"))
		require.NoError(t, err)
		assert.Empty(t, result.send)
	})

	t.Run("does not walk a directory outside every include", func(t *testing.T) {
		claudeDir := t.TempDir()
		writeFile(t, filepath.Join(claudeDir, "CLAUDE.md"), "hello")
		blocked := filepath.Join(claudeDir, "paste-cache")
		writeFile(t, filepath.Join(blocked, "big.txt"), "data")
		require.NoError(t, os.Chmod(blocked, 0))
		t.Cleanup(func() { require.NoError(t, os.Chmod(blocked, 0o755)) })

		result, err := scanLocal(newRootSet(t, claudeClient(claudeDir), "-home-alice"))
		require.NoError(t, err)
		assert.Equal(t, []string{"global/CLAUDE.md"}, entryPaths(result.send))
	})

	t.Run("send and receive sets differ", func(t *testing.T) {
		claudeDir := t.TempDir()
		writeFile(t, filepath.Join(claudeDir, "CLAUDE.md"), "hello")
		writeFile(t, filepath.Join(claudeDir, "rules", "a.md"), "rule")
		writeFile(t, filepath.Join(claudeDir, "agents", "a.md"), "agent")
		client := claudeClient(claudeDir)
		root := client.Roots[synclist.DefaultRootName]
		root.Send.Include = []string{"CLAUDE.md", "rules"}
		root.Receive.Include = []string{"CLAUDE.md", "agents"}
		client.Roots[synclist.DefaultRootName] = root

		result, err := scanLocal(newRootSet(t, client, "-home-alice"))
		require.NoError(t, err)

		assert.ElementsMatch(t, []string{"global/CLAUDE.md", "global/rules/a.md"}, entryPaths(result.send))
		assert.ElementsMatch(t, []string{"global/CLAUDE.md", "global/agents/a.md"}, entryPaths(result.receive))
		assert.Contains(t, result.paths, "global/rules/a.md")
		assert.Contains(t, result.paths, "global/agents/a.md")
	})

	t.Run("a file outside the old whitelist is scanned when listed", func(t *testing.T) {
		claudeDir := t.TempDir()
		writeFile(t, filepath.Join(claudeDir, "commands", "x.md"), "cmd")
		writeFile(t, filepath.Join(claudeDir, "projects", "-home-alice", "notes", "n.md"), "n")
		client := claudeClient(claudeDir)
		root := client.Roots[synclist.DefaultRootName]
		root.Send.Include = []string{"commands", "projects/*/notes"}
		client.Roots[synclist.DefaultRootName] = root

		result, err := scanLocal(newRootSet(t, client, "-home-alice"))
		require.NoError(t, err)

		assert.ElementsMatch(t, []string{"global/commands/x.md", "projects/HOME/notes/n.md"}, entryPaths(result.send))
	})
}
