package syncer

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/syncwire"
)

func errorAttr(err error, key string) string {
	for _, attr := range domain.ErrorAttrs(err) {
		if attr.Key == key {
			return attr.Value.String()
		}
	}
	return ""
}

func pushedFile(req syncwire.PushRequest, path string) syncwire.File {
	for _, file := range req.Files {
		if file.Path == path {
			return file
		}
	}
	return syncwire.File{}
}

func TestPushContent(t *testing.T) {
	ctx := context.Background()

	t.Run("content is omitted for unchanged files on the second cycle", func(t *testing.T) {
		cfg, srv := newTestConfig(t, "-home-alice")
		writeClaudeMD(t, cfg.ClaudeDir, "hello")
		writeFile(t, filepath.Join(cfg.ClaudeDir, "rules", "a.md"), "a")
		agent := New(cfg)
		require.NoError(t, agent.RunCycle(ctx))

		writeClaudeMD(t, cfg.ClaudeDir, "changed")
		require.NoError(t, agent.RunCycle(ctx))

		log := srv.pushRequestLog()
		require.Len(t, log, 2)
		assert.NotNil(t, pushedFile(log[0], "global/rules/a.md").Content)
		assert.Nil(t, pushedFile(log[1], "global/rules/a.md").Content)
		require.NotNil(t, pushedFile(log[1], claudeMDPath).Content)
		assert.Equal(t, "changed", string(*pushedFile(log[1], claudeMDPath).Content))
		assert.Len(t, log[1].Files, 2)
	})

	t.Run("a missing content answer is retried once with the content", func(t *testing.T) {
		cfg, srv := newTestConfig(t, "-home-alice")
		writeClaudeMD(t, cfg.ClaudeDir, "hello")
		writeFile(t, filepath.Join(cfg.ClaudeDir, "rules", "a.md"), "a")
		agent := New(cfg)
		require.NoError(t, agent.RunCycle(ctx))
		srv.forgetContent()
		writeClaudeMD(t, cfg.ClaudeDir, "changed")

		require.NoError(t, agent.RunCycle(ctx))

		log := srv.pushRequestLog()
		require.Len(t, log, 3)
		assert.Nil(t, pushedFile(log[1], "global/rules/a.md").Content)
		assert.NotNil(t, pushedFile(log[2], "global/rules/a.md").Content)
		assert.Equal(t, "a", srv.pushedContent("global/rules/a.md"))
		assert.Equal(t, "changed", srv.pushedContent(claudeMDPath))
		assert.Equal(t, []string{claudeMDPath, "global/rules/a.md"}, srv.pushedPaths())
	})

	t.Run("a second missing content answer fails the cycle and keeps the sent files", func(t *testing.T) {
		cfg, srv := newTestConfig(t, "-home-alice")
		writeClaudeMD(t, cfg.ClaudeDir, "hello")
		agent := New(cfg)
		require.NoError(t, agent.RunCycle(ctx))
		before := readFile(t, filepath.Join(cfg.StateDir, sentPathsFile))
		srv.setAlwaysMissing(true)
		writeClaudeMD(t, cfg.ClaudeDir, "changed")

		err := agent.RunCycle(ctx)

		require.ErrorIs(t, err, domain.ErrConflict)
		assert.Equal(t, claudeMDPath, errorAttr(err, "paths"))
		assert.Len(t, srv.pushRequestLog(), 3)
		assert.Equal(t, before, readFile(t, filepath.Join(cfg.StateDir, sentPathsFile)))
	})

	t.Run("a rejection fails the cycle with its code and paths and keeps the sent files", func(t *testing.T) {
		cfg, srv := newTestConfig(t, "-home-alice")
		writeClaudeMD(t, cfg.ClaudeDir, "hello")
		agent := New(cfg)
		require.NoError(t, agent.RunCycle(ctx))
		before := readFile(t, filepath.Join(cfg.StateDir, sentPathsFile))
		srv.setRejection(&syncwire.Rejection{Code: syncwire.CodeSecretDetected, Paths: []string{claudeMDPath, "global/rules/a.md"}})
		writeClaudeMD(t, cfg.ClaudeDir, "changed")

		err := agent.RunCycle(ctx)

		require.ErrorIs(t, err, domain.ErrValidation)
		assert.Equal(t, string(syncwire.CodeSecretDetected), errorAttr(err, "code"))
		assert.Equal(t, claudeMDPath+",global/rules/a.md", errorAttr(err, "paths"))
		assert.Equal(t, before, readFile(t, filepath.Join(cfg.StateDir, sentPathsFile)))
	})

	t.Run("a rejected token fails the cycle", func(t *testing.T) {
		cfg, srv := newTestConfig(t, "-home-alice")
		cfg.Token = "rotated"
		writeClaudeMD(t, cfg.ClaudeDir, "hello")

		err := New(cfg).RunCycle(ctx)

		require.ErrorIs(t, err, domain.ErrUnauthorized)
		assert.Empty(t, srv.pushedPaths())
		assert.NoFileExists(t, filepath.Join(cfg.StateDir, sentPathsFile))
	})

	t.Run("an unexpected status is an upstream error", func(t *testing.T) {
		cfg, srv := newTestConfig(t, "-home-alice")
		srv.setStatus(http.StatusBadGateway)

		err := New(cfg).RunCycle(ctx)

		require.ErrorIs(t, err, domain.ErrUpstream)
	})

	t.Run("an unreachable server is an upstream error", func(t *testing.T) {
		cfg, srv := newTestConfig(t, "-home-alice")
		srv.server.Close()

		err := New(cfg).RunCycle(ctx)

		require.ErrorIs(t, err, domain.ErrUpstream)
	})

	t.Run("an identical cycle sends no push request", func(t *testing.T) {
		cfg, srv := newTestConfig(t, "-home-alice")
		writeClaudeMD(t, cfg.ClaudeDir, "hello")
		agent := New(cfg)

		require.NoError(t, agent.RunCycle(ctx))
		require.NoError(t, agent.RunCycle(ctx))

		pushes := 0
		manifests := 0
		for _, req := range srv.recorded() {
			if req.path == syncwire.PathPush {
				pushes++
			}
			if req.path == syncwire.PathManifest {
				manifests++
			}
		}
		assert.Equal(t, 1, pushes)
		assert.Equal(t, 2, manifests)
	})

	t.Run("a push after a missing digest file is sent again", func(t *testing.T) {
		cfg, srv := newTestConfig(t, "-home-alice")
		writeClaudeMD(t, cfg.ClaudeDir, "hello")
		agent := New(cfg)
		require.NoError(t, agent.RunCycle(ctx))
		require.NoError(t, os.Remove(filepath.Join(cfg.StateDir, pushDigestFile)))

		require.NoError(t, agent.RunCycle(ctx))

		assert.Len(t, srv.pushRequestLog(), 2)
	})
}

func TestDownloadContent(t *testing.T) {
	ctx := context.Background()

	t.Run("content with a wrong hash is rejected and not written", func(t *testing.T) {
		cfg, srv := newTestConfig(t, "-home-alice")
		srv.seed("global/rules/a.md", "good")
		srv.setWrongContent("global/rules/a.md", "evil")

		err := New(cfg).RunCycle(ctx)

		require.ErrorIs(t, err, domain.ErrUpstream)
		assert.Equal(t, "global/rules/a.md", errorAttr(err, "path"))
		assert.NoFileExists(t, filepath.Join(cfg.ClaudeDir, "rules", "a.md"))
	})

	t.Run("contents are fetched in chunks of at most the maximum", func(t *testing.T) {
		cfg, srv := newTestConfig(t, "-home-alice")
		const extra = 10
		for i := range syncwire.MaxFilesPerGet + extra {
			srv.seed(fmt.Sprintf("global/rules/r%04d.md", i), "x")
		}

		require.NoError(t, New(cfg).RunCycle(ctx))

		calls := srv.downloaded()
		require.Len(t, calls, 2)
		assert.Len(t, calls[0], syncwire.MaxFilesPerGet)
		assert.Len(t, calls[1], extra)
		assert.FileExists(t, filepath.Join(cfg.ClaudeDir, "rules", "r0509.md"))
	})

	t.Run("only the files the diff writes are downloaded", func(t *testing.T) {
		cfg, srv := newTestConfig(t, "-home-alice")
		srv.seed("global/rules/a.md", "a")
		agent := New(cfg)
		require.NoError(t, agent.RunCycle(ctx))

		srv.seed("global/rules/b.md", "b")
		require.NoError(t, agent.RunCycle(ctx))
		require.NoError(t, agent.RunCycle(ctx))

		assert.Equal(t, [][]string{{"global/rules/a.md"}, {"global/rules/b.md"}}, srv.downloaded())
	})

	t.Run("an out of scope file is not downloaded", func(t *testing.T) {
		cfg, srv := newTestConfig(t, "-home-alice")
		srv.seed("global/rules/a.md", "a")
		srv.seedLists("include: [global/agents]\n")

		require.NoError(t, New(cfg).RunCycle(ctx))

		assert.Empty(t, srv.downloaded())
	})
}

func TestRequestShape(t *testing.T) {
	ctx := context.Background()

	t.Run("no path or query carries a machine name and every call has the bearer header", func(t *testing.T) {
		cfg, srv := newTestConfig(t, "-home-alice")
		writeClaudeMD(t, cfg.ClaudeDir, "hello")
		srv.seed("global/rules/a.md", "a")

		require.NoError(t, New(cfg).RunCycle(ctx))

		seen := map[string]bool{}
		for _, req := range srv.recorded() {
			seen[req.path] = true
			assert.Equal(t, "Bearer "+testToken, req.auth, req.path)
			assert.Empty(t, req.rawQuery)
			assert.NotContains(t, strings.ToLower(req.path), "alpha-pc")
		}
		assert.Equal(t, map[string]bool{syncwire.PathPush: true, syncwire.PathManifest: true, syncwire.PathFiles: true}, seen)
	})
}

func TestLegacyStateRemoval(t *testing.T) {
	ctx := context.Background()

	t.Run("staging and mirror leftovers are removed with one info line", func(t *testing.T) {
		cfg, _ := newTestConfig(t, "-home-alice")
		writeFile(t, filepath.Join(cfg.StateDir, "staging", ".git", "config"), "token")
		writeFile(t, filepath.Join(cfg.StateDir, "canonical-mirror", ".git", "config"), "token")
		logs := captureLogs(t)

		require.NoError(t, New(cfg).RunCycle(ctx))

		assert.NoDirExists(t, filepath.Join(cfg.StateDir, "staging"))
		assert.NoDirExists(t, filepath.Join(cfg.StateDir, "canonical-mirror"))
		assert.Equal(t, 1, strings.Count(logs.String(), "removed leftovers"))
	})

	t.Run("nothing is logged when there are no leftovers", func(t *testing.T) {
		cfg, _ := newTestConfig(t, "-home-alice")
		logs := captureLogs(t)

		require.NoError(t, New(cfg).RunCycle(ctx))

		assert.NotContains(t, logs.String(), "removed leftovers")
	})
}
