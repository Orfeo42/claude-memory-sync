package main

import (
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

func TestDefaultClaudeDir(t *testing.T) {
	t.Run("is .claude under the home directory", func(t *testing.T) {
		t.Setenv("HOME", "/home/someone")
		got, err := defaultClaudeDir()
		require.NoError(t, err)
		assert.Equal(t, "/home/someone/.claude", got)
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
		t.Setenv("MEMORY_CLIENT_ID", "c")
		t.Setenv("MEMORY_SLUG_PREFIX", "-home-x")
	}

	t.Run("defaults resolve from home and create the state dir with 0700", func(t *testing.T) {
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
		assert.Equal(t, filepath.Join(home, ".claude"), cfg.ClaudeDir)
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
