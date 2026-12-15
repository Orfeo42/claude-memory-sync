package syncer

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"claude-memory-sync/internal/manifest"
	"claude-memory-sync/internal/synclist"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEnsureStagingRepo(t *testing.T) {
	t.Run("initializes a new staging repo with remote and auth header", func(t *testing.T) {
		cfg, _ := newTestConfig(t, "host-a", "-home-testhost")

		require.NoError(t, ensureStagingRepo(context.Background(), cfg))

		dir := stagingDir(cfg)
		assert.DirExists(t, filepath.Join(dir, ".git"))

		remote := runGit(t, dir, "remote", "get-url", "origin")
		assert.Equal(t, clientRemoteURL(cfg)+"\n", remote)

		header := runGit(t, dir, "config", "http.extraHeader")
		assert.Equal(t, "Authorization: Bearer test-token\n", header)
	})

	t.Run("is idempotent and refreshes remote url on an existing repo", func(t *testing.T) {
		cfg, _ := newTestConfig(t, "host-a", "-home-orfeo42")

		require.NoError(t, ensureStagingRepo(context.Background(), cfg))
		cfg.Token = "rotated-token"
		require.NoError(t, ensureStagingRepo(context.Background(), cfg))

		dir := stagingDir(cfg)
		header := runGit(t, dir, "config", "http.extraHeader")
		assert.Equal(t, "Authorization: Bearer rotated-token\n", header)
	})
}

func TestEnsureStagingRepoAdoptsRemoteHistory(t *testing.T) {
	t.Run("a staging repo recreated after state loss continues the client history", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-lost", "-home-alice")
		require.NoError(t, ensureStagingRepo(context.Background(), cfg))
		dir := stagingDir(cfg)
		require.NoError(t, os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte("one"), 0o644))
		require.NoError(t, commitAndPush(context.Background(), dir))

		require.NoError(t, os.RemoveAll(dir))
		require.NoError(t, ensureStagingRepo(context.Background(), cfg))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte("two"), 0o644))
		require.NoError(t, commitAndPush(context.Background(), dir))

		clientDir := clientBareDir(base, "host-lost")
		assert.Equal(t, 2, bareCommitCount(t, clientDir))
		assert.Equal(t, "two", runGit(t, "", "--git-dir", clientDir, "show", "main:CLAUDE.md"))
	})

	t.Run("a staging repo with an unrelated unpushed commit is moved onto the client history", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-fork", "-home-alice")
		clientDir := clientBareDir(base, "host-fork")
		seedBareFile(t, clientDir, "CLAUDE.md", "server")

		dir := stagingDir(cfg)
		require.NoError(t, os.MkdirAll(dir, 0o750))
		runGit(t, dir, "init", "-b", "main")
		runGit(t, dir, "config", "user.name", "t")
		runGit(t, dir, "config", "user.email", "t@t.local")
		runGit(t, dir, "remote", "add", "origin", clientRemoteURL(cfg))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte("local"), 0o644))
		runGit(t, dir, "add", "-A")
		runGit(t, dir, "commit", "-m", "unrelated")

		require.NoError(t, ensureStagingRepo(context.Background(), cfg))
		require.NoError(t, commitAndPush(context.Background(), dir))

		assert.Equal(t, 2, bareCommitCount(t, clientDir))
		assert.Equal(t, "local", runGit(t, "", "--git-dir", clientDir, "show", "main:CLAUDE.md"))
	})

	t.Run("an empty remote leaves a new staging repo unborn", func(t *testing.T) {
		cfg, _ := newTestConfig(t, "host-new", "-home-alice")
		require.NoError(t, ensureStagingRepo(context.Background(), cfg))

		assert.False(t, refExists(context.Background(), stagingDir(cfg), "main"))
	})
}

func TestSyncWorktree(t *testing.T) {
	t.Run("writes local files into the staging directory", func(t *testing.T) {
		dir := t.TempDir()
		srcDir := t.TempDir()
		srcPath := filepath.Join(srcDir, "CLAUDE.md")
		require.NoError(t, os.WriteFile(srcPath, []byte("hello"), 0o644))

		local := manifest.Manifest{{Path: "global/CLAUDE.md", SHA256: "h1", Size: 5}}
		localPaths := map[string]string{"global/CLAUDE.md": srcPath}

		require.NoError(t, syncWorktree(dir, local, localPaths, nil))

		content, err := os.ReadFile(filepath.Join(dir, "global", "CLAUDE.md"))
		require.NoError(t, err)
		assert.Equal(t, "hello", string(content))
	})

	t.Run("removes staging files no longer present in local manifest", func(t *testing.T) {
		dir := t.TempDir()
		stalePath := filepath.Join(dir, "global", "stale.md")
		require.NoError(t, os.MkdirAll(filepath.Dir(stalePath), 0o750))
		require.NoError(t, os.WriteFile(stalePath, []byte("old"), 0o644))

		require.NoError(t, syncWorktree(dir, manifest.Manifest{}, map[string]string{}, nil))

		_, statErr := os.Stat(stalePath)
		assert.True(t, os.IsNotExist(statErr))
	})

	t.Run("keeps the sync.yaml at the staging root", func(t *testing.T) {
		dir := t.TempDir()
		keepPath := filepath.Join(dir, synclist.FileName)
		require.NoError(t, os.WriteFile(keepPath, []byte("send: {}"), 0o644))

		require.NoError(t, syncWorktree(dir, manifest.Manifest{}, map[string]string{}, nil))

		assert.FileExists(t, keepPath)
	})

	t.Run("leaves the top-level .git directory untouched", func(t *testing.T) {
		dir := t.TempDir()
		gitDir := filepath.Join(dir, ".git")
		require.NoError(t, os.MkdirAll(gitDir, 0o750))
		keepPath := filepath.Join(gitDir, "HEAD")
		require.NoError(t, os.WriteFile(keepPath, []byte("ref: refs/heads/main"), 0o644))

		require.NoError(t, syncWorktree(dir, manifest.Manifest{}, map[string]string{}, nil))

		assert.FileExists(t, keepPath)
	})
}

func TestCommitAndPush(t *testing.T) {
	t.Run("does nothing when there are no staged changes", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-orfeo42")
		require.NoError(t, ensureStagingRepo(context.Background(), cfg))

		require.NoError(t, commitAndPush(context.Background(), stagingDir(cfg)))

		clientDir := clientBareDir(base, "host-a")
		out := runGit(t, "", "--git-dir", clientDir, "rev-list", "--all")
		assert.Empty(t, out)
	})

	t.Run("commits and pushes staged changes", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-b", "-home-orfeo42")
		require.NoError(t, ensureStagingRepo(context.Background(), cfg))

		dir := stagingDir(cfg)
		require.NoError(t, os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte("hello"), 0o644))

		require.NoError(t, commitAndPush(context.Background(), dir))

		clientDir := clientBareDir(base, "host-b")
		assert.Equal(t, 1, bareCommitCount(t, clientDir))
		assert.Contains(t, bareLsTree(t, clientDir), "CLAUDE.md")
	})

	t.Run("retries a previously rejected push when nothing new is staged", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-c", "-home-orfeo42")
		require.NoError(t, ensureStagingRepo(context.Background(), cfg))

		clientDir := clientBareDir(base, "host-c")
		hookPath := filepath.Join(clientDir, "hooks", "pre-receive")
		require.NoError(t, os.WriteFile(hookPath, []byte("#!/bin/sh\nexit 1\n"), 0o755))

		dir := stagingDir(cfg)
		require.NoError(t, os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte("hello"), 0o644))
		require.Error(t, commitAndPush(context.Background(), dir))
		assert.Empty(t, runGit(t, "", "--git-dir", clientDir, "rev-list", "--all"))

		require.NoError(t, os.Remove(hookPath))

		require.NoError(t, commitAndPush(context.Background(), dir))
		assert.Equal(t, 1, bareCommitCount(t, clientDir))
		assert.Contains(t, bareLsTree(t, clientDir), "CLAUDE.md")
	})
}

func TestProcessedState(t *testing.T) {
	ctx := context.Background()

	newPushed := func(t *testing.T) (string, string) {
		t.Helper()
		cfg, base := newTestConfig(t, "host-a", "-home-alice")
		require.NoError(t, ensureStagingRepo(ctx, cfg))
		dir := stagingDir(cfg)
		require.NoError(t, os.WriteFile(filepath.Join(dir, "keep.md"), []byte("1"), 0o644))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "change.md"), []byte("1"), 0o644))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "drop.md"), []byte("1"), 0o644))
		require.NoError(t, commitAndPush(ctx, dir))
		return dir, clientBareDir(base, "host-a")
	}

	t.Run("no marker ref is unknown", func(t *testing.T) {
		dir, _ := newPushed(t)

		state, err := processedState(ctx, dir)
		require.NoError(t, err)
		assert.False(t, state.known)
	})

	t.Run("marker at head has no pending paths", func(t *testing.T) {
		dir, clientDir := newPushed(t)
		advanceMarker(t, clientDir)

		state, err := processedState(ctx, dir)
		require.NoError(t, err)
		assert.True(t, state.known)
		assert.Empty(t, state.pending)
	})

	t.Run("marker behind head lists changed, added and deleted paths", func(t *testing.T) {
		dir, clientDir := newPushed(t)
		advanceMarker(t, clientDir)
		require.NoError(t, os.WriteFile(filepath.Join(dir, "change.md"), []byte("2"), 0o644))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "new.md"), []byte("1"), 0o644))
		require.NoError(t, os.Remove(filepath.Join(dir, "drop.md")))
		require.NoError(t, commitAndPush(ctx, dir))

		state, err := processedState(ctx, dir)
		require.NoError(t, err)
		assert.True(t, state.known)
		assert.Equal(t, map[string]bool{"change.md": true, "new.md": true, "drop.md": true}, state.pending)
	})
}
