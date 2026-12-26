package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/syncer"
	"claude-memory-sync/internal/syncwire"
)

const (
	firstSession  = "11111111-1111-4111-8111-111111111111"
	secondSession = "22222222-2222-4222-8222-222222222222"
	thirdSession  = "33333333-3333-4333-8333-333333333333"
)

func TestRunOnceEnabled(t *testing.T) {
	t.Run("true when MEMORY_RUN_ONCE is true", func(t *testing.T) {
		t.Setenv("MEMORY_RUN_ONCE", "true")
		assert.True(t, runOnceEnabled())
	})

	t.Run("false when MEMORY_RUN_ONCE is unset", func(t *testing.T) {
		t.Setenv("MEMORY_RUN_ONCE", "")
		assert.False(t, runOnceEnabled())
	})

	t.Run("false when MEMORY_RUN_ONCE has an unexpected value", func(t *testing.T) {
		t.Setenv("MEMORY_RUN_ONCE", "1")
		assert.False(t, runOnceEnabled())
	})
}

func TestDefaultStateDir(t *testing.T) {
	t.Run("uses the first STATE_DIRECTORY path", func(t *testing.T) {
		t.Setenv("STATE_DIRECTORY", "/var/lib/a/x:/var/lib/b")
		t.Setenv("XDG_STATE_HOME", "/xdg")
		got, err := defaultStateDir()
		require.NoError(t, err)
		assert.Equal(t, "/var/lib/a/x", got)
	})

	t.Run("uses XDG_STATE_HOME when STATE_DIRECTORY is unset", func(t *testing.T) {
		t.Setenv("STATE_DIRECTORY", "")
		t.Setenv("XDG_STATE_HOME", "/xdg")
		got, err := defaultStateDir()
		require.NoError(t, err)
		assert.Equal(t, "/xdg/claude-memory-agent", got)
	})

	t.Run("falls back to home local state", func(t *testing.T) {
		t.Setenv("STATE_DIRECTORY", "")
		t.Setenv("XDG_STATE_HOME", "")
		t.Setenv("HOME", "/home/someone")
		got, err := defaultStateDir()
		require.NoError(t, err)
		assert.Equal(t, "/home/someone/.local/state/claude-memory-agent", got)
	})
}

func TestConfigPath(t *testing.T) {
	t.Run("uses MEMORY_CONFIG when set", func(t *testing.T) {
		t.Setenv("MEMORY_CONFIG", "/etc/agent.yaml")
		t.Setenv("XDG_CONFIG_HOME", "/xdg")
		got, err := configPath()
		require.NoError(t, err)
		assert.Equal(t, "/etc/agent.yaml", got)
	})

	t.Run("uses XDG_CONFIG_HOME when MEMORY_CONFIG is unset", func(t *testing.T) {
		t.Setenv("MEMORY_CONFIG", "")
		t.Setenv("XDG_CONFIG_HOME", "/xdg")
		got, err := configPath()
		require.NoError(t, err)
		assert.Equal(t, "/xdg/claude-memory-agent/config.yaml", got)
	})

	t.Run("falls back to home .config", func(t *testing.T) {
		t.Setenv("MEMORY_CONFIG", "")
		t.Setenv("XDG_CONFIG_HOME", "")
		t.Setenv("HOME", "/home/someone")
		got, err := configPath()
		require.NoError(t, err)
		assert.Equal(t, "/home/someone/.config/claude-memory-agent/config.yaml", got)
	})
}

func TestLoadConfig(t *testing.T) {
	setRequired := func(t *testing.T) {
		t.Helper()
		t.Setenv("MEMORY_SERVER_URL", "http://localhost:1")
		t.Setenv("MEMORY_TOKEN", "t")
		t.Setenv("MEMORY_SLUG_PREFIX", "-home-x")
	}

	t.Run("defaults resolve from home, leave the claude dir empty and create the state dir with 0700", func(t *testing.T) {
		setRequired(t)
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("MEMORY_CLAUDE_DIR", "")
		t.Setenv("MEMORY_STATE_DIR", "")
		t.Setenv("STATE_DIRECTORY", "")
		t.Setenv("XDG_STATE_HOME", "")
		t.Setenv("MEMORY_CONFIG", "")
		t.Setenv("XDG_CONFIG_HOME", "")

		cfg := loadConfig()

		assert.Equal(t, filepath.Join(home, ".config", "claude-memory-agent", "config.yaml"), cfg.ConfigPath)
		assert.Empty(t, cfg.ClaudeDir)
		stateDir := filepath.Join(home, ".local", "state", "claude-memory-agent")
		assert.Equal(t, stateDir, cfg.StateDir)
		info, err := os.Stat(stateDir)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())
	})

	t.Run("explicit env values win", func(t *testing.T) {
		setRequired(t)
		claude := t.TempDir()
		state := filepath.Join(t.TempDir(), "state")
		t.Setenv("MEMORY_CLAUDE_DIR", claude)
		t.Setenv("MEMORY_STATE_DIR", state)
		t.Setenv("STATE_DIRECTORY", "/ignored")

		cfg := loadConfig()

		assert.Equal(t, claude, cfg.ClaudeDir)
		assert.Equal(t, state, cfg.StateDir)
		assert.DirExists(t, state)
	})
}

func TestParseKnowledgeMirror(t *testing.T) {
	for value, want := range map[string]bool{"true": true, "1": true, "": false, "false": false, "0": false} {
		got, err := parseKnowledgeMirror(value)
		require.NoError(t, err, value)
		assert.Equal(t, want, got, value)
	}

	for _, value := range []string{"yes", "TRUE", "on", "2"} {
		_, err := parseKnowledgeMirror(value)
		require.ErrorContains(t, err, "MEMORY_KNOWLEDGE_MIRROR", value)
	}
}

func TestRunExtractPreview(t *testing.T) {
	setup := func(t *testing.T, text string) string {
		t.Helper()
		claude := t.TempDir()
		t.Setenv("MEMORY_SERVER_URL", "")
		t.Setenv("MEMORY_TOKEN", "")
		t.Setenv("MEMORY_SLUG_PREFIX", "")
		t.Setenv("MEMORY_CONFIG", filepath.Join(t.TempDir(), "config.yaml"))
		t.Setenv("MEMORY_CLAUDE_DIR", claude)
		t.Setenv("HOME", "/home/alice")
		dir := filepath.Join(claude, "projects", "-home-alice-alpha-project")
		require.NoError(t, os.MkdirAll(dir, 0o700))
		line := `{"type":"user","uuid":"u1","timestamp":"2026-01-02T03:04:05Z","message":{"content":"` + text + `"}}`
		require.NoError(t, os.WriteFile(filepath.Join(dir, firstSession+".jsonl"), []byte(line+"\n"), 0o600))
		return claude
	}

	t.Run("prints the table and the nothing sent line without any MEMORY_* server variable", func(t *testing.T) {
		setup(t, "hello from alice")
		out := filepath.Join(t.TempDir(), "out")
		var stdout, stderr bytes.Buffer

		code := runExtractPreview(context.Background(), out, "", &stdout, &stderr)

		assert.Zero(t, code)
		assert.Empty(t, stderr.String())
		assert.Contains(t, stdout.String(), "HOME-alpha-project")
		assert.Contains(t, stdout.String(), "Known secret values loaded: 0 (MEMORY_TOKEN is not set, the service has it)\n")
		assert.Contains(t, stdout.String(), "Nothing was sent. Extracts written to "+out+"\n")
		assert.FileExists(t, filepath.Join(out, "projects", "-home-alice-alpha-project", firstSession+".jsonl"))
	})

	t.Run("reads ~/.claude when MEMORY_CLAUDE_DIR is unset", func(t *testing.T) {
		claude := setup(t, "hello")
		home := t.TempDir()
		require.NoError(t, os.Rename(claude, filepath.Join(home, ".claude")))
		t.Setenv("HOME", home)
		t.Setenv("MEMORY_SLUG_PREFIX", "-home-alice")
		t.Setenv("MEMORY_CLAUDE_DIR", "")
		var stdout, stderr bytes.Buffer

		code := runExtractPreview(context.Background(), filepath.Join(t.TempDir(), "out"), "", &stdout, &stderr)

		assert.Zero(t, code)
		assert.Contains(t, stdout.String(), "HOME-alpha-project")
	})

	t.Run("redacts the value of MEMORY_TOKEN", func(t *testing.T) {
		token := "plainword" + "marker" + "value"
		setup(t, "use "+token+" now")
		t.Setenv("MEMORY_TOKEN", token)
		out := filepath.Join(t.TempDir(), "out")
		var stdout, stderr bytes.Buffer

		require.Zero(t, runExtractPreview(context.Background(), out, "", &stdout, &stderr))

		data, err := os.ReadFile(filepath.Join(out, "projects", "-home-alice-alpha-project", firstSession+".jsonl"))
		require.NoError(t, err)
		assert.NotContains(t, string(data), token)
		assert.Contains(t, stdout.String(), "Known secret values loaded: 1\n")
		assert.NotContains(t, stdout.String()+stderr.String(), token)
	})

	t.Run("says that a short MEMORY_TOKEN is not used", func(t *testing.T) {
		setup(t, "hello")
		t.Setenv("MEMORY_TOKEN", "short")
		var stdout, stderr bytes.Buffer

		require.Zero(t, runExtractPreview(context.Background(), filepath.Join(t.TempDir(), "out"), "", &stdout, &stderr))

		assert.Contains(t, stdout.String(), "Known secret values loaded: 0 (MEMORY_TOKEN is shorter than 8 characters and is not used)\n")
	})

	t.Run("fails for a project given without a preview dir", func(t *testing.T) {
		setup(t, "hello")
		var stdout, stderr bytes.Buffer

		code := runExtractPreview(context.Background(), "", "alpha-project", &stdout, &stderr)

		assert.Equal(t, 1, code)
		assert.Empty(t, stdout.String())
		assert.Contains(t, stderr.String(), "-extract-project works only together")
	})

	t.Run("prints only the error for an unknown project", func(t *testing.T) {
		setup(t, "hello")
		var stdout, stderr bytes.Buffer

		code := runExtractPreview(context.Background(), filepath.Join(t.TempDir(), "out"), "nope", &stdout, &stderr)

		assert.Equal(t, 1, code)
		assert.Empty(t, stdout.String())
		assert.Contains(t, stderr.String(), "nope")
	})

	t.Run("prints the table before the error when one log is unreadable", func(t *testing.T) {
		claude := setup(t, "hello")
		locked := filepath.Join(claude, "projects", "-home-alice-alpha-project", secondSession+".jsonl")
		require.NoError(t, os.WriteFile(locked, []byte("{}\n"), 0o000))
		var stdout, stderr bytes.Buffer

		code := runExtractPreview(context.Background(), filepath.Join(t.TempDir(), "out"), "", &stdout, &stderr)

		assert.Equal(t, 1, code)
		assert.Contains(t, stdout.String(), "failed: 1")
		assert.NotContains(t, stdout.String(), "Nothing was sent")
		assert.Contains(t, stderr.String(), `"file":"projects/-home-alice-alpha-project/`+secondSession+`.jsonl"`)
	})

	t.Run("logs every failed log with its own file", func(t *testing.T) {
		claude := setup(t, "hello")
		for _, name := range []string{secondSession, thirdSession} {
			require.NoError(t, os.WriteFile(filepath.Join(claude, "projects", "-home-alice-alpha-project", name+".jsonl"), []byte("{}\n"), 0o000))
		}
		var stdout, stderr bytes.Buffer

		code := runExtractPreview(context.Background(), filepath.Join(t.TempDir(), "out"), "", &stdout, &stderr)

		assert.Equal(t, 1, code)
		assert.Contains(t, stderr.String(), `"file":"projects/-home-alice-alpha-project/`+secondSession+`.jsonl"`)
		assert.Contains(t, stderr.String(), `"file":"projects/-home-alice-alpha-project/`+thirdSession+`.jsonl"`)
	})

	t.Run("logs the output dir that is refused", func(t *testing.T) {
		claude := setup(t, "hello")
		var stdout, stderr bytes.Buffer

		code := runExtractPreview(context.Background(), filepath.Join(claude, "preview"), "", &stdout, &stderr)

		assert.Equal(t, 1, code)
		assert.Contains(t, stderr.String(), `"dir":"`)
		assert.Contains(t, stderr.String(), "preview")
	})

	t.Run("limits the preview to one project key", func(t *testing.T) {
		claude := setup(t, "hello")
		other := filepath.Join(claude, "projects", "-home-alice-beta")
		require.NoError(t, os.MkdirAll(other, 0o700))
		line := `{"type":"user","uuid":"u2","timestamp":"2026-01-02T03:04:05Z","message":{"content":"other"}}`
		require.NoError(t, os.WriteFile(filepath.Join(other, secondSession+".jsonl"), []byte(line+"\n"), 0o600))
		var stdout, stderr bytes.Buffer

		code := runExtractPreview(context.Background(), filepath.Join(t.TempDir(), "out"), "HOME-alpha-project", &stdout, &stderr)

		assert.Zero(t, code)
		assert.Contains(t, stdout.String(), "HOME-alpha-project")
		assert.NotContains(t, stdout.String(), "HOME-beta")
	})

	t.Run("does not create the missing config file", func(t *testing.T) {
		setup(t, "hello")
		var stdout, stderr bytes.Buffer

		require.Zero(t, runExtractPreview(context.Background(), filepath.Join(t.TempDir(), "out"), "", &stdout, &stderr))

		assert.NoFileExists(t, os.Getenv("MEMORY_CONFIG"))
	})

	t.Run("reads the roots of the config file, whatever sessions lists", func(t *testing.T) {
		claude := setup(t, "hello")
		config := "roots:\n  claude:\n    path: " + claude + "\n    kind: claude\n  notes:\n    path: " + t.TempDir() + "\n"
		require.NoError(t, os.WriteFile(os.Getenv("MEMORY_CONFIG"), []byte(config), 0o600))
		t.Setenv("MEMORY_CLAUDE_DIR", t.TempDir())
		var stdout, stderr bytes.Buffer

		code := runExtractPreview(context.Background(), filepath.Join(t.TempDir(), "out"), "", &stdout, &stderr)

		assert.Zero(t, code)
		assert.Contains(t, stdout.String(), "HOME-alpha-project")
	})

	t.Run("derives the slug prefix from every character of the home dir", func(t *testing.T) {
		claude := setup(t, "hello")
		t.Setenv("HOME", "/home/al.ice_1")
		projects := filepath.Join(claude, "projects")
		require.NoError(t, os.Rename(filepath.Join(projects, "-home-alice-alpha-project"), filepath.Join(projects, "-home-al-ice-1-alpha-project")))
		var stdout, stderr bytes.Buffer

		code := runExtractPreview(context.Background(), filepath.Join(t.TempDir(), "out"), "", &stdout, &stderr)

		assert.Zero(t, code)
		assert.Contains(t, stdout.String(), "HOME-alpha-project")
	})

	t.Run("prefers MEMORY_SLUG_PREFIX over the home dir", func(t *testing.T) {
		setup(t, "hello")
		t.Setenv("HOME", "/home/bob")
		t.Setenv("MEMORY_SLUG_PREFIX", "-home-alice")
		var stdout, stderr bytes.Buffer

		code := runExtractPreview(context.Background(), filepath.Join(t.TempDir(), "out"), "", &stdout, &stderr)

		assert.Zero(t, code)
		assert.Contains(t, stdout.String(), "HOME-alpha-project")
	})

	t.Run("works on a config file with the old extracts key", func(t *testing.T) {
		setup(t, "hello")
		require.NoError(t, os.WriteFile(os.Getenv("MEMORY_CONFIG"), []byte("extracts:\n  projects: [\"*\"]\n"), 0o600))
		t.Setenv("HOME", t.TempDir())
		t.Setenv("MEMORY_SLUG_PREFIX", "-home-alice")
		claude := os.Getenv("MEMORY_CLAUDE_DIR")
		require.NoError(t, os.Rename(claude, filepath.Join(os.Getenv("HOME"), ".claude")))
		var stdout, stderr bytes.Buffer

		code := runExtractPreview(context.Background(), filepath.Join(t.TempDir(), "out"), "", &stdout, &stderr)

		assert.Zero(t, code)
		assert.Empty(t, stderr.String())
		assert.Contains(t, stdout.String(), "HOME-alpha-project")
	})
}

func TestLogFailures(t *testing.T) {
	capture := func(t *testing.T) *bytes.Buffer {
		t.Helper()
		logs := &bytes.Buffer{}
		previous := slog.Default()
		slog.SetDefault(slog.New(slog.NewTextHandler(logs, nil)))
		t.Cleanup(func() { slog.SetDefault(previous) })
		return logs
	}

	t.Run("logs every failure of a nested join with its own attributes", func(t *testing.T) {
		logs := capture(t)
		first := domain.Error(domain.ErrInternal, "first failed", slog.String("file", "alpha.jsonl"))
		second := domain.Error(domain.ErrInternal, "second failed", slog.String("file", "beta.jsonl"))
		third := domain.Error(domain.ErrInternal, "third failed", slog.String("file", "gamma.jsonl"))

		logFailures(context.Background(), "cycle failed", errors.Join(first, errors.Join(errors.Join(second, third))))

		lines := strings.Split(strings.TrimSpace(logs.String()), "\n")
		require.Len(t, lines, 3)
		assert.Contains(t, lines[0], "file=alpha.jsonl")
		assert.Contains(t, lines[1], "file=beta.jsonl")
		assert.Contains(t, lines[2], "file=gamma.jsonl")
	})

	t.Run("warns for an upstream failure", func(t *testing.T) {
		logs := capture(t)

		logFailures(context.Background(), "cycle failed", domain.Error(domain.ErrUpstream, "server failed"))

		assert.Contains(t, logs.String(), "level=WARN")
	})

	t.Run("warns for an unreachable server", func(t *testing.T) {
		logs := capture(t)

		logFailures(context.Background(), "cycle failed", &domain.UpstreamUnreachableError{API: "memory-server", Cause: errors.New("refused")})

		assert.Contains(t, logs.String(), "level=WARN")
	})

	t.Run("logs any other failure as an error", func(t *testing.T) {
		logs := capture(t)

		logFailures(context.Background(), "cycle failed", domain.Error(domain.ErrInternal, "disk failed"))

		assert.Contains(t, logs.String(), "level=ERROR")
	})
}

func TestRunCycle(t *testing.T) {
	setup := func(t *testing.T, extractStatus, partStatus int) (*syncer.Agent, *bytes.Buffer, *int) {
		t.Helper()
		sent := 0
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != syncwire.PathExtractBatch {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			body, err := io.ReadAll(r.Body)
			assert.NoError(t, err)
			if len(body) == 0 {
				w.WriteHeader(extractStatus)
				return
			}
			w.WriteHeader(partStatus)
			sent++
			_, err = w.Write([]byte(`{"index":0,"status":"stored","entries":1,"dropped":0}` + "\n"))
			assert.NoError(t, err)
		}))
		t.Cleanup(server.Close)

		claude := t.TempDir()
		config := filepath.Join(t.TempDir(), "config.yaml")
		require.NoError(t, os.WriteFile(config, []byte("roots:\n  claude:\n    path: "+claude+"\n    kind: claude\n    sessions:\n      include: [HOME-alpha-project]\n"), 0o600))
		dir := filepath.Join(claude, "projects", "-home-alice-alpha-project")
		require.NoError(t, os.MkdirAll(dir, 0o700))
		log := filepath.Join(dir, "11111111-1111-4111-8111-111111111111.jsonl")
		require.NoError(t, os.WriteFile(log, []byte(`{"type":"user","uuid":"u1","timestamp":"2026-01-02T03:04:05Z","message":{"content":"hello"}}`+"\n"), 0o600))
		old := time.Now().Add(-time.Hour)
		require.NoError(t, os.Chtimes(log, old, old))

		var logs bytes.Buffer
		previous := slog.Default()
		slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
		t.Cleanup(func() { slog.SetDefault(previous) })

		agent := syncer.New(syncer.Config{ServerURL: server.URL, Token: "test-token", SlugPrefix: "-home-alice", StateDir: t.TempDir(), ConfigPath: config})
		return agent, &logs, &sent
	}

	t.Run("sends session extracts also when the sync fails", func(t *testing.T) {
		agent, logs, sent := setup(t, http.StatusOK, http.StatusOK)

		runCycle(agent)

		assert.Equal(t, 1, *sent)
		assert.Contains(t, logs.String(), "sync cycle failed")
		assert.NotContains(t, logs.String(), "session extracts not sent")
	})

	t.Run("logs a failed send on its own line", func(t *testing.T) {
		agent, logs, sent := setup(t, http.StatusNotFound, http.StatusNotFound)

		runCycle(agent)

		assert.Zero(t, *sent)
		assert.Contains(t, logs.String(), `level=WARN msg="session extracts not sent"`)
		assert.NotContains(t, logs.String(), "sync cycle completed")
	})

	t.Run("logs a failed log once with its names", func(t *testing.T) {
		agent, logs, sent := setup(t, http.StatusOK, http.StatusBadGateway)

		runCycle(agent)

		assert.Equal(t, 1, *sent)
		assert.Equal(t, 1, strings.Count(logs.String(), "11111111-1111-4111-8111-111111111111"))
		assert.Equal(t, 1, strings.Count(logs.String(), "level=WARN"))
		assert.Contains(t, logs.String(), `msg="session extracts not sent" project=HOME-alpha-project session=11111111-1111-4111-8111-111111111111 log=main`)
	})

	t.Run("logs why no session is sent while the config has the old extracts key", func(t *testing.T) {
		_, logs, sent := setup(t, http.StatusOK, http.StatusOK)
		config := filepath.Join(t.TempDir(), "config.yaml")
		require.NoError(t, os.WriteFile(config, []byte("roots: {}\nextracts:\n  projects: [HOME-alpha-project]\n"), 0o600))
		agent := syncer.New(syncer.Config{ServerURL: "http://127.0.0.1:0", Token: "test-token", SlugPrefix: "-home-alice", StateDir: t.TempDir(), ConfigPath: config})

		runCycle(agent)

		assert.Zero(t, *sent)
		assert.Contains(t, logs.String(), `level=ERROR msg="session extracts not sent"`)
		assert.Contains(t, logs.String(), "moved to sessions")
	})
}
