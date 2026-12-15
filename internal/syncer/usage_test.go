package syncer

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/synclist"
	"claude-memory-sync/internal/usage"
	"claude-memory-sync/internal/usagescan"
)

const usageTestSlug = "-home-alice-proj"

func writeSessionLog(t *testing.T, claudeDir, name string, ids ...string) string {
	t.Helper()
	path := filepath.Join(claudeDir, "projects", usageTestSlug, name)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))

	stamp := time.Now().UTC().Format(time.RFC3339)
	lines := make([]string, 0, len(ids))
	for _, id := range ids {
		lines = append(lines, fmt.Sprintf(`{"timestamp":%q,"message":{"content":[{"type":"tool_use","id":%q,"name":"Read","input":{"file_path":"/home/alice/.claude/projects/%s/memory/note.md"}}]}}`, stamp, id, usageTestSlug))
	}
	require.NoError(t, os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600))
	return path
}

func bareShow(t *testing.T, gitDir, relPath string) string {
	t.Helper()
	return runGit(t, "", "--git-dir", gitDir, "show", "main:"+relPath)
}

func TestRunCycleUsage(t *testing.T) {
	today := time.Now().UTC().Format(usage.DayLayout)

	t.Run("pushes usage.json with canonical counts", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-alice")
		writeClaudeMD(t, cfg.ClaudeDir, "hello")
		writeSessionLog(t, cfg.ClaudeDir, "s.jsonl", "t1", "t2")

		require.NoError(t, New(cfg).RunCycle(context.Background()))

		clientDir := clientBareDir(base, "host-a")
		tree := bareLsTree(t, clientDir)
		assert.Contains(t, tree, usage.FileName)
		assert.NotContains(t, tree, "projects/"+usageTestSlug+"/s.jsonl")

		var got usage.File
		require.NoError(t, json.Unmarshal([]byte(bareShow(t, clientDir, usage.FileName)), &got))
		parsed, err := usage.Parse([]byte(bareShow(t, clientDir, usage.FileName)))
		require.NoError(t, err)
		assert.Equal(t, 2, parsed.Counts["projects/HOME-proj/memory/note.md"][today])
		assert.Equal(t, today, parsed.Since)
	})

	t.Run("second cycle without new log lines creates no commit", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-alice")
		writeSessionLog(t, cfg.ClaudeDir, "s.jsonl", "t1")

		agent := New(cfg)
		require.NoError(t, agent.RunCycle(context.Background()))
		require.NoError(t, agent.RunCycle(context.Background()))

		assert.Equal(t, 1, bareCommitCount(t, clientBareDir(base, "host-a")))
	})

	t.Run("new log lines produce a commit touching only usage.json", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-alice")
		writeSessionLog(t, cfg.ClaudeDir, "s.jsonl", "t1")

		agent := New(cfg)
		require.NoError(t, agent.RunCycle(context.Background()))
		writeSessionLog(t, cfg.ClaudeDir, "s2.jsonl", "t9")
		require.NoError(t, agent.RunCycle(context.Background()))

		clientDir := clientBareDir(base, "host-a")
		assert.Equal(t, 2, bareCommitCount(t, clientDir))
		assert.Equal(t, []string{usage.FileName}, bareHeadDiffPaths(t, clientDir))
	})

	t.Run("empty logs still write a valid file", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-alice")

		require.NoError(t, New(cfg).RunCycle(context.Background()))

		parsed, err := usage.Parse([]byte(bareShow(t, clientBareDir(base, "host-a"), usage.FileName)))
		require.NoError(t, err)
		assert.Equal(t, today, parsed.Since)
		assert.Empty(t, parsed.Counts)
	})

	t.Run("usage.json is not in the manifest and down-sync leaves it alone", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-alice")
		seedBareFile(t, canonicalBareDir(base), "global/rules/example.md", "rule")

		require.NoError(t, New(cfg).RunCycle(context.Background()))

		scanned, err := scanLocal(cfg.ClaudeDir, cfg.SlugPrefix, synclist.DefaultClient())
		require.NoError(t, err)
		assert.NotContains(t, scanned.send.Map(), usage.FileName)
		assert.NoFileExists(t, filepath.Join(cfg.ClaudeDir, usage.FileName))
		assert.FileExists(t, filepath.Join(cfg.ClaudeDir, "rules", "example.md"))
	})

	t.Run("scan failure still syncs memory files and returns the error", func(t *testing.T) {
		cfg, base := newTestConfig(t, "host-a", "-home-alice")
		writeClaudeMD(t, cfg.ClaudeDir, "hello")
		bad := writeSessionLog(t, cfg.ClaudeDir, "s.jsonl", "t1")
		require.NoError(t, os.Chmod(bad, 0))

		err := New(cfg).RunCycle(context.Background())
		require.Error(t, err)

		tree := bareLsTree(t, clientBareDir(base, "host-a"))
		assert.Contains(t, tree, "global/CLAUDE.md")
		assert.NotContains(t, tree, usage.FileName)
	})
}

func TestUsageFile(t *testing.T) {
	cfg, _ := newTestConfig(t, "host-a", "-home-alice")
	agent := New(cfg)
	day := "2026-12-05"

	t.Run("maps a slug to its canonical key", func(t *testing.T) {
		state := usagescan.State{Tokens: map[string]map[string]usage.Tokens{
			"-home-alice-dev-app": {day: {Requests: 2, Input: 5}},
		}}

		got := agent.usageFile(state)
		assert.Equal(t, map[string]map[string]usage.Tokens{"HOME-dev-app": {day: {Requests: 2, Input: 5}}}, got.Tokens)
	})

	t.Run("skips an unmappable slug", func(t *testing.T) {
		state := usagescan.State{Tokens: map[string]map[string]usage.Tokens{
			"-home-bob-dev-app": {day: {Requests: 1}},
		}}

		assert.Nil(t, agent.usageFile(state).Tokens)
	})

	t.Run("keeps the days of several projects apart", func(t *testing.T) {
		state := usagescan.State{Tokens: map[string]map[string]usage.Tokens{
			"-home-alice-dev-app": {day: {Requests: 1}},
			"-home-alice-dev-lib": {day: {Requests: 3}},
			"-home-alice":         {day: {Requests: 4}},
		}}

		got := agent.usageFile(state)
		assert.Equal(t, 1, got.Tokens["HOME-dev-app"][day].Requests)
		assert.Equal(t, 3, got.Tokens["HOME-dev-lib"][day].Requests)
		assert.Equal(t, 4, got.Tokens["HOME"][day].Requests)
	})

	t.Run("empty tokens give nil", func(t *testing.T) {
		assert.Nil(t, agent.usageFile(usagescan.State{}).Tokens)
	})
}
