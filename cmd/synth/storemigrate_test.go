package main

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/gitserver"
	"claude-memory-sync/internal/gitutil/gittest"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/machinestore"
	"claude-memory-sync/internal/storemigrate"
	"claude-memory-sync/internal/tooladapter/supported"
	"claude-memory-sync/internal/workrepo"
)

const (
	legacyInstructionsPath = "global/CLAUDE.md"
	unplacedLegacyPath     = "global/commands/x.md"
	strayFileMode          = 0o600
)

func newStoreConfig(t *testing.T, files map[string]string) config {
	t.Helper()

	reposDir := filepath.Join(t.TempDir(), "repos")
	gittest.InitBareRepo(t, gitserver.CanonicalDir(reposDir))
	if files != nil {
		gittest.CommitFiles(t, gitserver.CanonicalDir(reposDir), files, "seed", time.Now())
	}
	return config{
		reposDir: reposDir,
		workDir:  filepath.Join(t.TempDir(), "work"),
		lock:     filepath.Join(t.TempDir(), "canonical.lock"),
	}
}

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()

	var buf bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return &buf
}

func TestMigrateStore(t *testing.T) {
	converter := machinestore.New(supported.Registry())

	t.Run("missing repository is skipped silently", func(t *testing.T) {
		logs := captureLogs(t)
		cfg := config{reposDir: filepath.Join(t.TempDir(), "repos"), workDir: filepath.Join(t.TempDir(), "work"), lock: filepath.Join(t.TempDir(), "lock")}

		require.NoError(t, migrateStore(t.Context(), cfg, converter))

		assert.NoDirExists(t, cfg.workDir)
		assert.Empty(t, logs.String())
	})

	t.Run("repository without commits is skipped silently", func(t *testing.T) {
		logs := captureLogs(t)
		cfg := newStoreConfig(t, nil)

		require.NoError(t, migrateStore(t.Context(), cfg, converter))

		assert.Empty(t, logs.String())
	})

	t.Run("legacy store is migrated and logged once at info", func(t *testing.T) {
		logs := captureLogs(t)
		cfg := newStoreConfig(t, map[string]string{legacyInstructionsPath: "instructions\n"})

		require.NoError(t, migrateStore(t.Context(), cfg, converter))

		canonical := gitserver.CanonicalDir(cfg.reposDir)
		assert.Contains(t, gittest.RunGit(t, canonical, nil, "ls-tree", "-r", "--name-only", "main"), layout.Instructions())
		assert.Equal(t, 1, strings.Count(logs.String(), "\n"))
		assert.Contains(t, logs.String(), `"level":"INFO"`)
		assert.Contains(t, logs.String(), `"moved":1`)
	})

	t.Run("migrated store with unplaced files logs a warning", func(t *testing.T) {
		cfg := newStoreConfig(t, map[string]string{layout.Rule("a.md"): "rule\n", unplacedLegacyPath: "command\n"})
		logs := captureLogs(t)

		require.NoError(t, migrateStore(t.Context(), cfg, converter))

		assert.Equal(t, 1, strings.Count(logs.String(), "\n"))
		assert.Contains(t, logs.String(), `"level":"WARN"`)
		assert.Contains(t, logs.String(), `"unplaced":1`)
	})

	t.Run("migrated store without unplaced files logs nothing", func(t *testing.T) {
		cfg := newStoreConfig(t, map[string]string{layout.Rule("a.md"): "rule\n"})
		logs := captureLogs(t)

		require.NoError(t, migrateStore(t.Context(), cfg, converter))

		assert.Empty(t, logs.String())
	})

	t.Run("migration failure is returned", func(t *testing.T) {
		cfg := newStoreConfig(t, map[string]string{legacyInstructionsPath: "instructions\n"})
		require.NoError(t, workrepo.EnsureWork(t.Context(), cfg.reposDir, cfg.workDir))
		require.NoError(t, os.WriteFile(filepath.Join(cfg.workDir, "stray.txt"), []byte("x"), strayFileMode))

		err := migrateStore(t.Context(), cfg, converter)

		require.ErrorIs(t, err, storemigrate.ErrDirtyWorkTree)
	})
}
