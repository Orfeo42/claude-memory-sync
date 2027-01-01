package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
)

func TestLoadConfig(t *testing.T) {
	t.Run("defaults apply when only required vars are set", func(t *testing.T) {
		t.Setenv("PIPELINE_URL", "http://pipeline-api:8090")
		t.Setenv("PIPELINE_TOKEN", "admin")

		cfg, err := loadConfig()

		require.NoError(t, err)
		assert.Equal(t, config{
			addr:      ":8082",
			webDir:    "/srv/web",
			pipeline:  "http://pipeline-api:8090",
			token:     "admin",
			reposDir:  "/data/repos",
			workDir:   "/data/work/canonical",
			lock:      "/data/state/canonical.lock",
			graphFile: "/data/state/graph.json",
			machines:  "/data/state/machines.json",
			extracts:  "/data/extracts",

			repeatsDismissed: "/data/state/repeats-dismissed.json",
			lessonsProgress:  "/data/state/lessons.json",
			habitsProgress:   "/data/state/habits.json",
		}, cfg)
	})

	t.Run("machines file defaults next to the repos directory", func(t *testing.T) {
		t.Setenv("PIPELINE_URL", "http://p")
		t.Setenv("PIPELINE_TOKEN", "admin")
		t.Setenv("MEMORY_REPOS_DIR", "/srv/data/repos")

		cfg, err := loadConfig()

		require.NoError(t, err)
		assert.Equal(t, "/srv/data/state/machines.json", cfg.machines)
	})

	t.Run("extracts directory defaults next to the repos directory", func(t *testing.T) {
		t.Setenv("PIPELINE_URL", "http://p")
		t.Setenv("PIPELINE_TOKEN", "admin")
		t.Setenv("MEMORY_REPOS_DIR", "/srv/data/repos")

		cfg, err := loadConfig()

		require.NoError(t, err)
		assert.Equal(t, "/srv/data/extracts", cfg.extracts)
	})

	t.Run("dismissed repetitions file defaults next to the repos directory", func(t *testing.T) {
		t.Setenv("PIPELINE_URL", "http://p")
		t.Setenv("PIPELINE_TOKEN", "admin")
		t.Setenv("MEMORY_REPOS_DIR", "/srv/data/repos")

		cfg, err := loadConfig()

		require.NoError(t, err)
		assert.Equal(t, "/srv/data/state/repeats-dismissed.json", cfg.repeatsDismissed)
	})

	t.Run("lessons progress file defaults next to the repos directory", func(t *testing.T) {
		t.Setenv("PIPELINE_URL", "http://p")
		t.Setenv("PIPELINE_TOKEN", "admin")
		t.Setenv("MEMORY_REPOS_DIR", "/srv/data/repos")

		cfg, err := loadConfig()

		require.NoError(t, err)
		assert.Equal(t, "/srv/data/state/lessons.json", cfg.lessonsProgress)
	})

	t.Run("habits progress file defaults next to the repos directory", func(t *testing.T) {
		t.Setenv("PIPELINE_URL", "http://p")
		t.Setenv("PIPELINE_TOKEN", "admin")
		t.Setenv("MEMORY_REPOS_DIR", "/srv/data/repos")

		cfg, err := loadConfig()

		require.NoError(t, err)
		assert.Equal(t, "/srv/data/state/habits.json", cfg.habitsProgress)
	})

	t.Run("overrides are read", func(t *testing.T) {
		t.Setenv("PIPELINE_URL", "http://p")
		t.Setenv("PIPELINE_TOKEN", "admin")
		t.Setenv("SYNTH_ADDR", ":9000")
		t.Setenv("SYNTH_WEB_DIR", "/web")
		t.Setenv("MEMORY_REPOS_DIR", "/r")
		t.Setenv("MEMORY_WORK_DIR", "/w")
		t.Setenv("MEMORY_LOCK", "/l")
		t.Setenv("CLAUDE_CODE_OAUTH_TOKEN", "bootstrap")
		t.Setenv("SYNTH_GRAPH_FILE", "/g.json")
		t.Setenv("MEMORY_MACHINES_FILE", "/m.json")
		t.Setenv("MEMORY_EXTRACTS_DIR", "/e")
		t.Setenv("MEMORY_REPEATS_DISMISSED_FILE", "/d.json")
		t.Setenv("MEMORY_LESSONS_FILE", "/s.json")
		t.Setenv("MEMORY_HABITS_FILE", "/h.json")

		cfg, err := loadConfig()

		require.NoError(t, err)
		assert.Equal(t, config{addr: ":9000", webDir: "/web", pipeline: "http://p", token: "admin", reposDir: "/r", workDir: "/w", lock: "/l", oauthToken: "bootstrap", graphFile: "/g.json", machines: "/m.json", extracts: "/e", repeatsDismissed: "/d.json", lessonsProgress: "/s.json", habitsProgress: "/h.json"}, cfg)
	})

	t.Run("missing pipeline url is a validation error", func(t *testing.T) {
		t.Setenv("PIPELINE_URL", "")
		t.Setenv("PIPELINE_TOKEN", "admin")

		_, err := loadConfig()

		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("missing pipeline token is a validation error", func(t *testing.T) {
		t.Setenv("PIPELINE_URL", "http://p")
		t.Setenv("PIPELINE_TOKEN", "")

		_, err := loadConfig()

		require.ErrorIs(t, err, domain.ErrValidation)
	})
}

func TestLoadConfigLogoutURL(t *testing.T) {
	tests := []struct {
		name  string
		value string
		valid bool
	}{
		{name: "empty", value: "", valid: true},
		{name: "path", value: "/oauth2/sign_out", valid: true},
		{name: "path with query", value: "/oauth2/sign_out?rd=%2F", valid: true},
		{name: "root", value: "/", valid: true},
		{name: "relative path", value: "oauth2/sign_out"},
		{name: "absolute url", value: "https://auth.example.com/logout"},
		{name: "javascript url", value: "javascript:alert(1)"},
		{name: "protocol relative", value: "//auth.example.com/logout"},
		{name: "backslash host", value: `/\auth.example.com`},
		{name: "backslash inside", value: `/oauth2\sign_out`},
		{name: "control character", value: "/\t/auth.example.com"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("PIPELINE_URL", "http://p")
			t.Setenv("PIPELINE_TOKEN", "admin")
			t.Setenv("SYNTH_LOGOUT_URL", tt.value)

			cfg, err := loadConfig()

			if !tt.valid {
				require.ErrorIs(t, err, domain.ErrValidation)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.value, cfg.logoutURL)
		})
	}
}
