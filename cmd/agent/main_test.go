package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
		t.Setenv("MEMORY_CONFIG", "")
		t.Setenv("MEMORY_CLAUDE_DIR", claude)
		dir := filepath.Join(claude, "projects", "alpha-project")
		require.NoError(t, os.MkdirAll(dir, 0o700))
		line := `{"type":"user","uuid":"u1","timestamp":"2026-01-02T03:04:05Z","message":{"content":"` + text + `"}}`
		require.NoError(t, os.WriteFile(filepath.Join(dir, "s1.jsonl"), []byte(line+"\n"), 0o600))
		return claude
	}

	t.Run("prints the table and the nothing sent line without any MEMORY_* server variable", func(t *testing.T) {
		setup(t, "hello from alice")
		out := filepath.Join(t.TempDir(), "out")
		var stdout, stderr bytes.Buffer

		code := runExtractPreview(context.Background(), out, "", &stdout, &stderr)

		assert.Zero(t, code)
		assert.Empty(t, stderr.String())
		assert.Contains(t, stdout.String(), "alpha-project")
		assert.Contains(t, stdout.String(), "Known secret values loaded: 0 (MEMORY_TOKEN is not set, the service has it)\n")
		assert.Contains(t, stdout.String(), "Nothing was sent. Extracts written to "+out+"\n")
		assert.FileExists(t, filepath.Join(out, "alpha-project", "s1.jsonl"))
	})

	t.Run("reads ~/.claude when MEMORY_CLAUDE_DIR is unset", func(t *testing.T) {
		claude := setup(t, "hello")
		home := t.TempDir()
		require.NoError(t, os.Rename(claude, filepath.Join(home, ".claude")))
		t.Setenv("HOME", home)
		t.Setenv("MEMORY_CLAUDE_DIR", "")
		var stdout, stderr bytes.Buffer

		code := runExtractPreview(context.Background(), filepath.Join(t.TempDir(), "out"), "", &stdout, &stderr)

		assert.Zero(t, code)
		assert.Contains(t, stdout.String(), "alpha-project")
	})

	t.Run("redacts the value of MEMORY_TOKEN", func(t *testing.T) {
		token := "plainword" + "marker" + "value"
		setup(t, "use "+token+" now")
		t.Setenv("MEMORY_TOKEN", token)
		out := filepath.Join(t.TempDir(), "out")
		var stdout, stderr bytes.Buffer

		require.Zero(t, runExtractPreview(context.Background(), out, "", &stdout, &stderr))

		data, err := os.ReadFile(filepath.Join(out, "alpha-project", "s1.jsonl"))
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
		locked := filepath.Join(claude, "projects", "alpha-project", "s2.jsonl")
		require.NoError(t, os.WriteFile(locked, []byte("{}\n"), 0o000))
		var stdout, stderr bytes.Buffer

		code := runExtractPreview(context.Background(), filepath.Join(t.TempDir(), "out"), "", &stdout, &stderr)

		assert.Equal(t, 1, code)
		assert.Contains(t, stdout.String(), "failed: 1")
		assert.NotContains(t, stdout.String(), "Nothing was sent")
		assert.Contains(t, stderr.String(), `"file":"alpha-project/s2.jsonl"`)
	})

	t.Run("logs every failed log with its own file", func(t *testing.T) {
		claude := setup(t, "hello")
		for _, name := range []string{"s2.jsonl", "s3.jsonl"} {
			require.NoError(t, os.WriteFile(filepath.Join(claude, "projects", "alpha-project", name), []byte("{}\n"), 0o000))
		}
		var stdout, stderr bytes.Buffer

		code := runExtractPreview(context.Background(), filepath.Join(t.TempDir(), "out"), "", &stdout, &stderr)

		assert.Equal(t, 1, code)
		assert.Contains(t, stderr.String(), `"file":"alpha-project/s2.jsonl"`)
		assert.Contains(t, stderr.String(), `"file":"alpha-project/s3.jsonl"`)
	})

	t.Run("logs the output dir that is refused", func(t *testing.T) {
		claude := setup(t, "hello")
		var stdout, stderr bytes.Buffer

		code := runExtractPreview(context.Background(), filepath.Join(claude, "preview"), "", &stdout, &stderr)

		assert.Equal(t, 1, code)
		assert.Contains(t, stderr.String(), `"dir":"`)
		assert.Contains(t, stderr.String(), "preview")
	})
}
