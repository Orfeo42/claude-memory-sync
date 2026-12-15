package syncer

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/manifest"
	"claude-memory-sync/internal/synclist"
)

func TestRunCycleUpSync(t *testing.T) {
	t.Run("first cycle pushes the whole whitelist", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-orfeo42")
		writeClaudeMD(t, cfg.ClaudeDir, "hello")

		agent := New(cfg)
		require.NoError(t, agent.RunCycle(context.Background()))

		clientDir := clientBareDir(base, "host-a")
		assert.Equal(t, 1, bareCommitCount(t, clientDir))
		assert.Contains(t, bareLsTree(t, clientDir), "global/CLAUDE.md")
	})

	t.Run("second unchanged cycle produces no new commit", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-orfeo42")
		writeClaudeMD(t, cfg.ClaudeDir, "hello")

		agent := New(cfg)
		require.NoError(t, agent.RunCycle(context.Background()))
		require.NoError(t, agent.RunCycle(context.Background()))

		clientDir := clientBareDir(base, "host-a")
		assert.Equal(t, 1, bareCommitCount(t, clientDir))
	})

	t.Run("editing local file produces a new commit with the changed path", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-orfeo42")
		writeClaudeMD(t, cfg.ClaudeDir, "hello")

		agent := New(cfg)
		require.NoError(t, agent.RunCycle(context.Background()))

		writeClaudeMD(t, cfg.ClaudeDir, "hello updated")
		require.NoError(t, agent.RunCycle(context.Background()))

		clientDir := clientBareDir(base, "host-a")
		assert.Equal(t, 2, bareCommitCount(t, clientDir))
		assert.Contains(t, bareHeadDiffPaths(t, clientDir), "global/CLAUDE.md")
	})

	t.Run("deleting local file removes it from client tree", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-orfeo42")
		writeClaudeMD(t, cfg.ClaudeDir, "hello")

		agent := New(cfg)
		require.NoError(t, agent.RunCycle(context.Background()))

		require.NoError(t, os.Remove(filepath.Join(cfg.ClaudeDir, "CLAUDE.md")))
		require.NoError(t, agent.RunCycle(context.Background()))

		clientDir := clientBareDir(base, "host-a")
		assert.NotContains(t, bareLsTree(t, clientDir), "global/CLAUDE.md")
	})
}

func TestRunCycleDownSync(t *testing.T) {
	t.Run("applies canonical file to mapped local path", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-orfeo42")

		seedBareFile(t, canonicalBareDir(base), "global/rules/example.md", "rule content")

		agent := New(cfg)
		require.NoError(t, agent.RunCycle(context.Background()))

		content, err := os.ReadFile(filepath.Join(cfg.ClaudeDir, "rules", "example.md"))
		require.NoError(t, err)
		assert.Equal(t, "rule content", string(content))
	})

	t.Run("propagates canonical delete to local", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-orfeo42")

		seedBareFile(t, canonicalBareDir(base), "global/rules/example.md", "rule content")

		agent := New(cfg)
		require.NoError(t, agent.RunCycle(context.Background()))

		localPath := filepath.Join(cfg.ClaudeDir, "rules", "example.md")
		require.FileExists(t, localPath)

		removeBareFile(t, canonicalBareDir(base), "global/rules/example.md")
		require.NoError(t, agent.RunCycle(context.Background()))

		_, statErr := os.Stat(localPath)
		assert.True(t, os.IsNotExist(statErr))
	})

	t.Run("local wins when both local and canonical changed", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-orfeo42")

		seedBareFile(t, canonicalBareDir(base), "global/rules/example.md", "rule content")

		agent := New(cfg)
		require.NoError(t, agent.RunCycle(context.Background()))

		localPath := filepath.Join(cfg.ClaudeDir, "rules", "example.md")
		require.NoError(t, os.WriteFile(localPath, []byte("local edit"), 0o644))
		seedBareFile(t, canonicalBareDir(base), "global/rules/example.md", "remote edit")

		require.NoError(t, agent.RunCycle(context.Background()))

		content, err := os.ReadFile(localPath)
		require.NoError(t, err)
		assert.Equal(t, "local edit", string(content))
	})
}

func TestRunCycleEmptyCanonical(t *testing.T) {
	t.Run("succeeds with nothing applied when canonical has no commits yet", func(t *testing.T) {
		cfg, _ := newTestConfig(t, "host-a", "-home-orfeo42")
		writeClaudeMD(t, cfg.ClaudeDir, "hello")

		agent := New(cfg)
		require.NoError(t, agent.RunCycle(context.Background()))

		entries, err := os.ReadDir(cfg.ClaudeDir)
		require.NoError(t, err)
		assert.Len(t, entries, 1)
		assert.Equal(t, "CLAUDE.md", entries[0].Name())
	})
}

func advanceMarker(t *testing.T, clientDir string) {
	t.Helper()
	sha := strings.TrimSpace(runGit(t, "", "--git-dir", clientDir, "rev-parse", "main"))
	runGit(t, "", "--git-dir", clientDir, "update-ref", intakeMarkerRef, sha)
}

func writeRule(t *testing.T, claudeDir, content string) string {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Join(claudeDir, "rules"), 0o750))
	path := filepath.Join(claudeDir, "rules", "example.md")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

func TestRunCycleCanonicalAuthority(t *testing.T) {
	ctx := context.Background()

	t.Run("processed local-only file absent from canonical is deleted", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-alice")
		localFile := writeRule(t, cfg.ClaudeDir, "mine")
		agent := New(cfg)
		require.NoError(t, agent.RunCycle(ctx))

		seedBareFile(t, canonicalBareDir(base), "global/rules/other.md", "other")
		advanceMarker(t, clientBareDir(base, "host-a"))
		require.NoError(t, agent.RunCycle(ctx))

		assert.NoFileExists(t, localFile)
	})

	t.Run("processed file takes the canonical content", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-alice")
		localFile := writeRule(t, cfg.ClaudeDir, "mine")
		agent := New(cfg)
		require.NoError(t, agent.RunCycle(ctx))

		seedBareFile(t, canonicalBareDir(base), "global/rules/example.md", "merged")
		advanceMarker(t, clientBareDir(base, "host-a"))
		require.NoError(t, agent.RunCycle(ctx))

		content, err := os.ReadFile(localFile)
		require.NoError(t, err)
		assert.Equal(t, "merged", string(content))
	})

	t.Run("file changed after the marker keeps local wins", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-alice")
		localFile := writeRule(t, cfg.ClaudeDir, "mine")
		agent := New(cfg)
		require.NoError(t, agent.RunCycle(ctx))
		advanceMarker(t, clientBareDir(base, "host-a"))

		writeRule(t, cfg.ClaudeDir, "edited after intake")
		seedBareFile(t, canonicalBareDir(base), "global/rules/example.md", "merged")
		require.NoError(t, agent.RunCycle(ctx))

		content, err := os.ReadFile(localFile)
		require.NoError(t, err)
		assert.Equal(t, "edited after intake", string(content))
	})

	t.Run("without a marker ref local wins as before", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-alice")
		localFile := writeRule(t, cfg.ClaudeDir, "mine")
		agent := New(cfg)
		require.NoError(t, agent.RunCycle(ctx))

		seedBareFile(t, canonicalBareDir(base), "global/rules/other.md", "other")
		require.NoError(t, agent.RunCycle(ctx))

		content, err := os.ReadFile(localFile)
		require.NoError(t, err)
		assert.Equal(t, "mine", string(content))
	})

	t.Run("file deleted locally is not re-created from canonical", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-alice")
		seedBareFile(t, canonicalBareDir(base), "global/rules/example.md", "canonical")
		agent := New(cfg)
		require.NoError(t, agent.RunCycle(ctx))
		localFile := filepath.Join(cfg.ClaudeDir, "rules", "example.md")
		require.FileExists(t, localFile)
		require.NoError(t, agent.RunCycle(ctx))
		advanceMarker(t, clientBareDir(base, "host-a"))

		require.NoError(t, os.Remove(localFile))
		require.NoError(t, agent.RunCycle(ctx))

		assert.NoFileExists(t, localFile)
	})

	t.Run("processed file is kept when canonical has no commits", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-alice")
		localFile := writeRule(t, cfg.ClaudeDir, "mine")
		agent := New(cfg)
		require.NoError(t, agent.RunCycle(ctx))

		advanceMarker(t, clientBareDir(base, "host-a"))
		require.NoError(t, agent.RunCycle(ctx))

		content, err := os.ReadFile(localFile)
		require.NoError(t, err)
		assert.Equal(t, "mine", string(content))
	})
}

func TestSettleProcessed(t *testing.T) {
	const (
		a      = "global/rules/a.md"
		b      = "global/rules/b.md"
		c      = "global/rules/c.md"
		prefix = "-home-alice"
	)
	entry := func(path string) manifest.Entry { return manifest.Entry{Path: path, SHA256: path} }
	roots := newRootSet(t, claudeClient("/claude"), prefix)

	t.Run("both changed, present locally, not pending, in canonical becomes remote only", func(t *testing.T) {
		diff := map[string]manifest.ChangeType{a: manifest.BothChanged}
		settleProcessed(diff, manifest.Manifest{entry(a)}, manifest.Manifest{entry(a)}, map[string]bool{}, roots)
		assert.Equal(t, manifest.RemoteOnlyChange, diff[a])
	})

	t.Run("local only, not pending, absent from canonical becomes remote delete", func(t *testing.T) {
		diff := map[string]manifest.ChangeType{a: manifest.LocalOnlyChange}
		settleProcessed(diff, manifest.Manifest{entry(a)}, manifest.Manifest{}, map[string]bool{}, roots)
		assert.Equal(t, manifest.RemoteDelete, diff[a])
	})

	t.Run("pending paths keep local wins", func(t *testing.T) {
		diff := map[string]manifest.ChangeType{a: manifest.BothChanged, b: manifest.LocalOnlyChange}
		local := manifest.Manifest{entry(a), entry(b)}
		settleProcessed(diff, local, manifest.Manifest{entry(a)}, map[string]bool{a: true, b: true}, roots)
		assert.Equal(t, manifest.BothChanged, diff[a])
		assert.Equal(t, manifest.LocalOnlyChange, diff[b])
	})

	t.Run("paths missing locally are untouched", func(t *testing.T) {
		diff := map[string]manifest.ChangeType{a: manifest.LocalDelete, b: manifest.BothChanged}
		settleProcessed(diff, manifest.Manifest{}, manifest.Manifest{entry(a), entry(b)}, map[string]bool{}, roots)
		assert.Equal(t, manifest.LocalDelete, diff[a])
		assert.Equal(t, manifest.BothChanged, diff[b])
	})

	t.Run("remote and unchanged kinds are untouched", func(t *testing.T) {
		diff := map[string]manifest.ChangeType{
			a: manifest.RemoteOnlyChange,
			b: manifest.RemoteDelete,
			c: manifest.Unchanged,
		}
		local := manifest.Manifest{entry(a), entry(b), entry(c)}
		settleProcessed(diff, local, manifest.Manifest{entry(a), entry(c)}, map[string]bool{}, roots)
		assert.Equal(t, manifest.RemoteOnlyChange, diff[a])
		assert.Equal(t, manifest.RemoteDelete, diff[b])
		assert.Equal(t, manifest.Unchanged, diff[c])
	})

	t.Run("paths the machine does not send are untouched", func(t *testing.T) {
		diff := map[string]manifest.ChangeType{a: manifest.LocalOnlyChange, b: manifest.BothChanged}
		noSendClient := claudeClient("/claude")
		noSendRoot := noSendClient.Roots[synclist.DefaultRootName]
		noSendRoot.Send = synclist.Rules{Include: []string{"CLAUDE.md"}, Exclude: []string{}}
		noSendClient.Roots[synclist.DefaultRootName] = noSendRoot
		local := manifest.Manifest{entry(a), entry(b)}
		settleProcessed(diff, local, manifest.Manifest{entry(b)}, map[string]bool{}, newRootSet(t, noSendClient, prefix))
		assert.Equal(t, manifest.LocalOnlyChange, diff[a])
		assert.Equal(t, manifest.BothChanged, diff[b])
	})
}

func TestApplyCanonicalChangeRemoteWins(t *testing.T) {
	const path = "global/rules/a.md"

	newConflict := func(t *testing.T) (*Agent, rootSet, string) {
		t.Helper()
		cfg, _ := newTestConfig(t, "host-a", "-home-alice")
		client := claudeClient(cfg.ClaudeDir)
		client.Conflict = synclist.ConflictRemote
		return New(cfg), newRootSet(t, client, "-home-alice"), filepath.Join(cfg.ClaudeDir, "rules", "a.md")
	}

	t.Run("a file changed during the cycle is skipped without the remote wins line", func(t *testing.T) {
		agent, roots, local := newConflict(t)
		writeFile(t, local, "edited during the cycle")
		localMap := map[string]manifest.Entry{path: {Path: path, SHA256: "stale"}}
		remoteMap := map[string]manifest.Entry{path: {Path: path}}
		var logs bytes.Buffer
		previous := slog.Default()
		slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
		t.Cleanup(func() { slog.SetDefault(previous) })

		require.NoError(t, agent.applyCanonicalChange(context.Background(), path, manifest.BothChanged, localMap, remoteMap, roots))

		assert.Contains(t, logs.String(), "changed during cycle")
		assert.NotContains(t, logs.String(), "remote wins")
		assert.Equal(t, "edited during the cycle", readFile(t, local))
	})

	t.Run("a skipped delete is not reported as a deletion", func(t *testing.T) {
		agent, roots, local := newConflict(t)
		writeFile(t, local, "edited during the cycle")
		localMap := map[string]manifest.Entry{path: {Path: path, SHA256: "stale"}}
		var logs bytes.Buffer
		previous := slog.Default()
		slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
		t.Cleanup(func() { slog.SetDefault(previous) })

		require.NoError(t, agent.applyCanonicalChange(context.Background(), path, manifest.BothChanged, localMap, map[string]manifest.Entry{}, roots))

		assert.NotContains(t, logs.String(), "remote wins")
		assert.FileExists(t, local)
	})
}
