package syncer

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/synclist"
)

const (
	testIndex = "# Topics\n\n- keycloak: realms and clients\n"
	testPage  = "# keycloak\n\nParent: [[security]]\n\n- see [[projects/HOME-dev-app/memory/auth.md]] and [[projects/HOME-dev-lib/memory/sub/x.md]]\n- also [[archive/projects/HOME-dev-app/memory/old.md]] and [[projects/OTHER/memory/y.md]]\n"
)

func seedKnowledgeCanonical(t *testing.T, base string) {
	t.Helper()
	canonical := canonicalBareDir(base)
	seedBareFile(t, canonical, "topics/INDEX.md", testIndex)
	seedBareFile(t, canonical, "topics/keycloak.md", testPage)
}

func newKnowledgeAgent(t *testing.T) (*Agent, string, string) {
	t.Helper()
	cfg, base := newTestConfig(t, "host-a", "-home-alice")
	seedKnowledgeCanonical(t, base)
	cfg.KnowledgeMirror = true
	return New(cfg), cfg.ClaudeDir, base
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(data)
}

func TestSyncKnowledge(t *testing.T) {
	ctx := context.Background()

	t.Run("first sync writes protocol, index and pages", func(t *testing.T) {
		agent, claudeDir, _ := newKnowledgeAgent(t)
		require.NoError(t, agent.RunCycle(ctx))

		root := filepath.Join(claudeDir, "knowledge")
		assert.Equal(t, string(knowledgeProtocol), readFile(t, filepath.Join(root, "PROTOCOL.md")))
		assert.Equal(t, testIndex, readFile(t, filepath.Join(root, "INDEX.md")))
		assert.FileExists(t, filepath.Join(root, "topics", "keycloak.md"))
	})

	t.Run("note links point at this machine, other links stay", func(t *testing.T) {
		agent, claudeDir, _ := newKnowledgeAgent(t)
		require.NoError(t, agent.RunCycle(ctx))

		page := readFile(t, filepath.Join(claudeDir, "knowledge", "topics", "keycloak.md"))
		assert.Contains(t, page, filepath.Join(claudeDir, "projects", "-home-alice-dev-app", "memory", "auth.md"))
		assert.Contains(t, page, filepath.Join(claudeDir, "projects", "-home-alice-dev-lib", "memory", "sub", "x.md"))
		assert.NotContains(t, page, "[[projects/HOME-dev-app")
		assert.Contains(t, page, "Parent: [[security]]")
		assert.Contains(t, page, "[[archive/projects/HOME-dev-app/memory/old.md]]")
		assert.Contains(t, page, "[[projects/OTHER/memory/y.md]]")
	})

	t.Run("unchanged second cycle rewrites nothing", func(t *testing.T) {
		agent, claudeDir, _ := newKnowledgeAgent(t)
		require.NoError(t, agent.RunCycle(ctx))

		page := filepath.Join(claudeDir, "knowledge", "topics", "keycloak.md")
		old := time.Now().Add(-time.Hour)
		require.NoError(t, os.Chtimes(page, old, old))

		require.NoError(t, agent.RunCycle(ctx))
		info, err := os.Stat(page)
		require.NoError(t, err)
		assert.True(t, info.ModTime().Equal(old))
	})

	t.Run("edited page is restored", func(t *testing.T) {
		agent, claudeDir, _ := newKnowledgeAgent(t)
		require.NoError(t, agent.RunCycle(ctx))

		page := filepath.Join(claudeDir, "knowledge", "topics", "keycloak.md")
		want := readFile(t, page)
		require.NoError(t, os.WriteFile(page, []byte("tampered"), 0o600))
		require.NoError(t, agent.RunCycle(ctx))

		assert.Equal(t, want, readFile(t, page))
	})

	t.Run("added files, stale topics and empty dirs are removed", func(t *testing.T) {
		agent, claudeDir, base := newKnowledgeAgent(t)
		require.NoError(t, agent.RunCycle(ctx))

		root := filepath.Join(claudeDir, "knowledge")
		require.NoError(t, os.WriteFile(filepath.Join(root, "notes.txt"), []byte("x"), 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(root, "topics", "extra.md"), []byte("x"), 0o600))
		require.NoError(t, os.MkdirAll(filepath.Join(root, "empty", "deeper"), 0o750))
		removeBareFile(t, canonicalBareDir(base), "topics/keycloak.md")
		require.NoError(t, agent.RunCycle(ctx))

		assert.NoFileExists(t, filepath.Join(root, "notes.txt"))
		assert.NoFileExists(t, filepath.Join(root, "topics", "extra.md"))
		assert.NoFileExists(t, filepath.Join(root, "topics", "keycloak.md"))
		assert.NoDirExists(t, filepath.Join(root, "empty"))
		assert.NoDirExists(t, filepath.Join(root, "topics"))
		assert.FileExists(t, filepath.Join(root, "INDEX.md"))
	})

	t.Run("symlinks are removed and never written through", func(t *testing.T) {
		agent, claudeDir, _ := newKnowledgeAgent(t)
		require.NoError(t, agent.RunCycle(ctx))

		outside := t.TempDir()
		secret := filepath.Join(outside, "secret.md")
		require.NoError(t, os.WriteFile(secret, []byte("keep"), 0o600))

		root := filepath.Join(claudeDir, "knowledge")
		require.NoError(t, os.Remove(filepath.Join(root, "INDEX.md")))
		require.NoError(t, os.Symlink(secret, filepath.Join(root, "INDEX.md")))
		require.NoError(t, os.Symlink(outside, filepath.Join(root, "linked")))
		require.NoError(t, os.RemoveAll(filepath.Join(root, "topics")))
		require.NoError(t, os.Symlink(outside, filepath.Join(root, "topics")))
		require.NoError(t, agent.RunCycle(ctx))

		assert.Equal(t, "keep", readFile(t, secret))
		assert.Equal(t, testIndex, readFile(t, filepath.Join(root, "INDEX.md")))
		assert.NoFileExists(t, filepath.Join(root, "linked"))
		assert.FileExists(t, filepath.Join(root, "topics", "keycloak.md"))
		assert.NoFileExists(t, filepath.Join(outside, "keycloak.md"))
		entries, err := os.ReadDir(outside)
		require.NoError(t, err)
		assert.Len(t, entries, 1)
	})

	t.Run("missing index leaves the folder as it is", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-alice")
		seedBareFile(t, canonicalBareDir(base), "global/rules/example.md", "rule")
		root := filepath.Join(cfg.ClaudeDir, "knowledge")
		require.NoError(t, os.MkdirAll(root, 0o750))
		keep := filepath.Join(root, "old.md")
		require.NoError(t, os.WriteFile(keep, []byte("old"), 0o600))

		require.NoError(t, New(cfg).RunCycle(ctx))

		assert.Equal(t, "old", readFile(t, keep))
		assert.NoFileExists(t, filepath.Join(root, "PROTOCOL.md"))
	})

	t.Run("missing index and missing folder writes nothing", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-alice")
		seedBareFile(t, canonicalBareDir(base), "global/rules/example.md", "rule")

		require.NoError(t, New(cfg).RunCycle(ctx))

		assert.NoDirExists(t, filepath.Join(cfg.ClaudeDir, "knowledge"))
	})

	t.Run("knowledge folder is never scanned or pushed", func(t *testing.T) {
		agent, claudeDir, base := newKnowledgeAgent(t)
		writeClaudeMD(t, claudeDir, "hello")
		require.NoError(t, agent.RunCycle(ctx))
		require.NoError(t, agent.RunCycle(ctx))

		scanned, err := scanLocal(newRootSet(t, claudeClient(claudeDir), agent.cfg.SlugPrefix))
		require.NoError(t, err)
		for path := range scanned.send.Map() {
			assert.NotContains(t, path, "knowledge")
			assert.NotContains(t, path, "keycloak")
		}
		tree := bareLsTree(t, clientBareDir(base, "host-a"))
		assert.Equal(t, []string{"global/CLAUDE.md", synclist.FileName, "usage.json"}, tree)
	})
}

func TestRunCycleKnowledgeError(t *testing.T) {
	t.Run("knowledge error is joined with usage error and sync still runs", func(t *testing.T) {
		agent, claudeDir, base := newKnowledgeAgent(t)
		writeClaudeMD(t, claudeDir, "hello")
		bad := writeSessionLog(t, claudeDir, "s.jsonl", "t1")
		require.NoError(t, os.Chmod(bad, 0))
		require.NoError(t, os.MkdirAll(filepath.Join(claudeDir, "knowledge"), 0o750))
		require.NoError(t, os.Chmod(filepath.Join(claudeDir, "knowledge"), 0o500))
		t.Cleanup(func() { _ = os.Chmod(filepath.Join(claudeDir, "knowledge"), 0o750) })

		err := agent.RunCycle(context.Background())
		require.Error(t, err)

		require.ErrorContains(t, err, "scan usage logs")
		require.ErrorContains(t, err, "knowledge")
		assert.Contains(t, bareLsTree(t, clientBareDir(base, "host-a")), "global/CLAUDE.md")
	})
}

func TestRemoveKnowledgeWhenMirrorOff(t *testing.T) {
	ctx := context.Background()

	newOffAgent := func(t *testing.T) (*Agent, string) {
		t.Helper()
		cfg, base := newTestConfig(t, "host-a", "-home-alice")
		seedKnowledgeCanonical(t, base)
		return New(cfg), cfg.ClaudeDir
	}

	t.Run("removes a folder the agent made", func(t *testing.T) {
		agent, claudeDir := newOffAgent(t)
		dir := filepath.Join(claudeDir, "knowledge")
		require.NoError(t, os.MkdirAll(filepath.Join(dir, "topics"), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "PROTOCOL.md"), knowledgeProtocol, 0o644))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "topics", "keycloak.md"), []byte(testPage), 0o644))

		require.NoError(t, agent.RunCycle(ctx))

		assert.NoDirExists(t, dir)
	})

	t.Run("leaves a folder without PROTOCOL.md", func(t *testing.T) {
		agent, claudeDir := newOffAgent(t)
		dir := filepath.Join(claudeDir, "knowledge")
		require.NoError(t, os.MkdirAll(dir, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "notes.md"), []byte("mine"), 0o644))

		require.NoError(t, agent.RunCycle(ctx))

		assert.Equal(t, "mine", readFile(t, filepath.Join(dir, "notes.md")))
	})

	t.Run("leaves a folder whose PROTOCOL.md differs", func(t *testing.T) {
		agent, claudeDir := newOffAgent(t)
		dir := filepath.Join(claudeDir, "knowledge")
		require.NoError(t, os.MkdirAll(dir, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "PROTOCOL.md"), []byte("mine"), 0o644))

		require.NoError(t, agent.RunCycle(ctx))

		assert.Equal(t, "mine", readFile(t, filepath.Join(dir, "PROTOCOL.md")))
	})

	t.Run("no folder is not an error", func(t *testing.T) {
		agent, claudeDir := newOffAgent(t)

		require.NoError(t, agent.RunCycle(ctx))

		assert.NoDirExists(t, filepath.Join(claudeDir, "knowledge"))
	})

	t.Run("a symlink named knowledge is not followed", func(t *testing.T) {
		agent, claudeDir := newOffAgent(t)
		target := filepath.Join(t.TempDir(), "elsewhere")
		require.NoError(t, os.MkdirAll(target, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(target, "PROTOCOL.md"), knowledgeProtocol, 0o644))
		link := filepath.Join(claudeDir, "knowledge")
		require.NoError(t, os.Symlink(target, link))

		require.NoError(t, agent.RunCycle(ctx))

		info, err := os.Lstat(link)
		require.NoError(t, err)
		assert.NotZero(t, info.Mode()&os.ModeSymlink)
		assert.FileExists(t, filepath.Join(target, "PROTOCOL.md"))
	})
}
