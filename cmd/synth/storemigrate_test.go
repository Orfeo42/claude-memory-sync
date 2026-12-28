package main

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/flows/prompts"
	"claude-memory-sync/internal/gitserver"
	"claude-memory-sync/internal/gitutil/gittest"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/machinelayout"
	"claude-memory-sync/internal/machinestore"
	"claude-memory-sync/internal/pipeline"
	"claude-memory-sync/internal/pipeline/client"
	"claude-memory-sync/internal/settings"
	"claude-memory-sync/internal/storemigrate"
	"claude-memory-sync/internal/synthsettings"
	"claude-memory-sync/internal/tooladapter/supported"
	"claude-memory-sync/internal/workrepo"
)

const (
	legacyInstructionsPath = "global/CLAUDE.md"
	unplacedLegacyPath     = "global/commands/x.md"
	strayFileMode          = 0o600
	hookMode               = 0o700
	unchangedPrompt        = "dream-topics"
	healthCallsUntilReady  = 2
	oldShapeNote           = "---\nname: n\ndescription: d\nextra:\n  claude:\n    metadata:\n      node_type: memory\n      type: feedback\n      originSessionId: abc\n---\nbody\n"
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

	t.Run("migrated store with a work clone ahead of origin starts without error", func(t *testing.T) {
		cfg := newStoreConfig(t, map[string]string{layout.Rule("a.md"): "rule\n"})
		require.NoError(t, workrepo.EnsureWork(t.Context(), cfg.reposDir, cfg.workDir))
		require.NoError(t, os.WriteFile(filepath.Join(cfg.workDir, "unpushed.txt"), []byte("x"), strayFileMode))
		gittest.RunGit(t, cfg.workDir, nil, "add", "-A")
		gittest.RunGit(t, cfg.workDir, nil, "commit", "-m", "unpushed")
		unpushed := strings.TrimSpace(gittest.RunGit(t, cfg.workDir, nil, "rev-parse", "HEAD"))

		require.NoError(t, migrateStore(t.Context(), cfg, converter))

		assert.Equal(t, unpushed, strings.TrimSpace(gittest.RunGit(t, cfg.workDir, nil, "rev-parse", "HEAD")))
	})

	t.Run("store entry in the old shape is renormalized and logged once at info", func(t *testing.T) {
		cfg := newStoreConfig(t, map[string]string{layout.Note("alpha", "old.md"): oldShapeNote})
		logs := captureLogs(t)

		require.NoError(t, migrateStore(t.Context(), cfg, converter))

		canonical := gitserver.CanonicalDir(cfg.reposDir)
		assert.Contains(t, gittest.RunGit(t, canonical, nil, "show", "main:"+layout.Note("alpha", "old.md")), "\ntype: feedback\n")
		assert.Equal(t, 1, strings.Count(logs.String(), "\n"))
		assert.Contains(t, logs.String(), `"level":"INFO"`)
		assert.Contains(t, logs.String(), `"rewritten":1`)
	})

	t.Run("renormalize failure is logged and start-up continues", func(t *testing.T) {
		cfg := newStoreConfig(t, map[string]string{layout.Note("alpha", "old.md"): oldShapeNote})
		require.NoError(t, workrepo.EnsureWork(t.Context(), cfg.reposDir, cfg.workDir))
		require.NoError(t, os.WriteFile(filepath.Join(cfg.workDir, "stray.txt"), []byte("x"), strayFileMode))
		logs := captureLogs(t)

		require.NoError(t, migrateStore(t.Context(), cfg, converter))

		assert.Contains(t, logs.String(), `"level":"WARN"`)
		assert.Contains(t, logs.String(), "store renormalize skipped")
	})

	t.Run("renormalize failure other than the work clone state is returned", func(t *testing.T) {
		cfg := newStoreConfig(t, map[string]string{layout.Note("alpha", "old.md"): oldShapeNote})
		hook := filepath.Join(gitserver.CanonicalDir(cfg.reposDir), "hooks", "pre-receive")
		require.NoError(t, os.WriteFile(hook, []byte("#!/bin/sh\nexit 1\n"), hookMode))

		require.Error(t, migrateStore(t.Context(), cfg, converter))
	})

	t.Run("unstable and lossy entries are logged with their paths", func(t *testing.T) {
		lossyPath := layout.Note("alpha", "lossy.md")
		cfg := newStoreConfig(t, map[string]string{lossyPath: "---\nname: u\ndescription: d\ntype: unknown\n---\nbody\n"})
		logs := captureLogs(t)

		require.NoError(t, migrateStore(t.Context(), cfg, converter))

		assert.Contains(t, logs.String(), `"lossy":1`)
		assert.Contains(t, logs.String(), `"paths":["`+lossyPath+`"]`)
	})

	t.Run("migration failure is returned", func(t *testing.T) {
		cfg := newStoreConfig(t, map[string]string{legacyInstructionsPath: "instructions\n"})
		require.NoError(t, workrepo.EnsureWork(t.Context(), cfg.reposDir, cfg.workDir))
		require.NoError(t, os.WriteFile(filepath.Join(cfg.workDir, "stray.txt"), []byte("x"), strayFileMode))

		err := migrateStore(t.Context(), cfg, converter)

		require.ErrorIs(t, err, storemigrate.ErrDirtyWorkTree)
	})
}

func TestMigrateProposals(t *testing.T) {
	converter := machinestore.New(supported.Registry())
	legacyRule := path.Join(machinelayout.RulesDir(), "a.md")
	listed := func(_ context.Context, params client.ListParams) ([]pipeline.Proposal, error) {
		if *params.Status != pipeline.StatusPending {
			return []pipeline.Proposal{}, nil
		}
		return []pipeline.Proposal{{ID: "p1", Status: pipeline.StatusPending, Files: []pipeline.File{{TargetPath: legacyRule, Content: "rule\n"}}}}, nil
	}
	newStore := func() *storemigrate.MockProposalStore {
		return &storemigrate.MockProposalStore{
			ListFunc: listed,
			RelayoutFunc: func(_ context.Context, id string, _ client.RelayoutRequest) (pipeline.Proposal, error) {
				return pipeline.Proposal{ID: id}, nil
			},
			RejectionsFunc: func(_ context.Context, _ *pipeline.Kind) ([]pipeline.Rejection, error) {
				return []pipeline.Rejection{}, nil
			},
		}
	}

	t.Run("missing repository skips the pipeline entirely", func(t *testing.T) {
		logs := captureLogs(t)
		cfg := config{reposDir: filepath.Join(t.TempDir(), "repos")}
		store := newStore()

		require.NoError(t, migrateProposals(t.Context(), cfg, converter, store))

		assert.Empty(t, store.RejectionsCalls())
		assert.Empty(t, logs.String())
	})

	t.Run("converted proposals are logged once at info", func(t *testing.T) {
		logs := captureLogs(t)
		cfg := newStoreConfig(t, map[string]string{layout.Rule("a.md"): "stored\n"})

		require.NoError(t, migrateProposals(t.Context(), cfg, converter, newStore()))

		assert.Equal(t, 1, strings.Count(logs.String(), "\n"))
		assert.Contains(t, logs.String(), `"level":"INFO"`)
		assert.Contains(t, logs.String(), `"converted":["p1"]`)
	})

	t.Run("nothing to move logs nothing", func(t *testing.T) {
		logs := captureLogs(t)
		cfg := newStoreConfig(t, map[string]string{layout.Rule("a.md"): "stored\n"})
		store := newStore()
		store.ListFunc = func(_ context.Context, _ client.ListParams) ([]pipeline.Proposal, error) {
			return []pipeline.Proposal{}, nil
		}

		require.NoError(t, migrateProposals(t.Context(), cfg, converter, store))

		assert.Empty(t, logs.String())
	})

	t.Run("a pipeline failure is returned", func(t *testing.T) {
		cfg := newStoreConfig(t, map[string]string{layout.Rule("a.md"): "stored\n"})
		store := newStore()
		store.RejectionsFunc = func(_ context.Context, _ *pipeline.Kind) ([]pipeline.Rejection, error) {
			return nil, domain.Error(domain.ErrUpstream, "down")
		}

		require.ErrorIs(t, migrateProposals(t.Context(), cfg, converter, store), domain.ErrUpstream)
	})
}

func TestResetPromptOverrides(t *testing.T) {
	t.Run("a reset prompt is logged once at info", func(t *testing.T) {
		logs := captureLogs(t)
		def, err := prompts.Default(unchangedPrompt)
		require.NoError(t, err)
		store := &storemigrate.MockPromptSettings{
			ListSettingsFunc: func(_ context.Context) ([]settings.Setting, error) {
				return []settings.Setting{{Key: synthsettings.PromptKey(unchangedPrompt), Value: &def, Set: true}}, nil
			},
			DeleteSettingFunc: func(_ context.Context, _, _ string) error { return nil },
		}

		require.NoError(t, resetPromptOverrides(t.Context(), store))

		assert.Equal(t, 1, strings.Count(logs.String(), "\n"))
		assert.Contains(t, logs.String(), `"prompts":["`+unchangedPrompt+`"]`)
	})

	t.Run("no override logs nothing", func(t *testing.T) {
		logs := captureLogs(t)
		store := &storemigrate.MockPromptSettings{
			ListSettingsFunc: func(_ context.Context) ([]settings.Setting, error) { return []settings.Setting{}, nil },
		}

		require.NoError(t, resetPromptOverrides(t.Context(), store))

		assert.Empty(t, logs.String())
	})

	t.Run("a list failure is returned", func(t *testing.T) {
		store := &storemigrate.MockPromptSettings{
			ListSettingsFunc: func(_ context.Context) ([]settings.Setting, error) {
				return nil, domain.Error(domain.ErrUpstream, "down")
			},
		}

		require.ErrorIs(t, resetPromptOverrides(t.Context(), store), domain.ErrUpstream)
	})
}

func TestMigratePipelineState(t *testing.T) {
	converter := machinestore.New(supported.Registry())

	t.Run("waits until pipeline-api answers", func(t *testing.T) {
		captureLogs(t)
		var healthCalls atomic.Int32
		mux := http.NewServeMux()
		mux.HandleFunc("GET /v1/healthz", func(w http.ResponseWriter, _ *http.Request) {
			if healthCalls.Add(1) < healthCallsUntilReady {
				w.WriteHeader(http.StatusServiceUnavailable)
			}
		})
		mux.HandleFunc("GET /v1/settings", func(w http.ResponseWriter, _ *http.Request) {
			_, err := w.Write([]byte(`{"settings":[]}`))
			assert.NoError(t, err)
		})
		server := httptest.NewServer(mux)
		t.Cleanup(server.Close)
		cfg := config{reposDir: filepath.Join(t.TempDir(), "repos")}
		pipe := client.New(client.Config{URL: server.URL}, server.Client())

		require.NoError(t, migratePipelineState(t.Context(), cfg, converter, pipe))

		assert.Equal(t, int32(healthCallsUntilReady), healthCalls.Load())
	})
}
