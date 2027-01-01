package main

import (
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"claude-memory-sync/internal/domain"
)

type config struct {
	addr       string
	webDir     string
	pipeline   string
	token      string
	reposDir   string
	workDir    string
	lock       string
	oauthToken string
	graphFile  string
	machines   string
	extracts   string
	logoutURL  string

	repeatsDismissed string
	lessonsProgress  string
	habitsProgress   string
}

func loadConfig() (config, error) {
	cfg := config{
		addr:       envOr("SYNTH_ADDR", ":8082"),
		webDir:     envOr("SYNTH_WEB_DIR", "/srv/web"),
		pipeline:   os.Getenv("PIPELINE_URL"),
		token:      os.Getenv("PIPELINE_TOKEN"),
		reposDir:   envOr("MEMORY_REPOS_DIR", "/data/repos"),
		workDir:    envOr("MEMORY_WORK_DIR", "/data/work/canonical"),
		lock:       envOr("MEMORY_LOCK", "/data/state/canonical.lock"),
		oauthToken: os.Getenv("CLAUDE_CODE_OAUTH_TOKEN"),
		graphFile:  envOr("SYNTH_GRAPH_FILE", "/data/state/graph.json"),
		logoutURL:  os.Getenv("SYNTH_LOGOUT_URL"),
	}
	cfg.machines = envOr("MEMORY_MACHINES_FILE", filepath.Join(filepath.Dir(cfg.reposDir), "state", "machines.json"))
	cfg.extracts = envOr("MEMORY_EXTRACTS_DIR", filepath.Join(filepath.Dir(cfg.reposDir), "extracts"))
	cfg.repeatsDismissed = envOr("MEMORY_REPEATS_DISMISSED_FILE", filepath.Join(filepath.Dir(cfg.reposDir), "state", "repeats-dismissed.json"))
	cfg.lessonsProgress = envOr("MEMORY_LESSONS_FILE", filepath.Join(filepath.Dir(cfg.reposDir), "state", "lessons.json"))
	cfg.habitsProgress = envOr("MEMORY_HABITS_FILE", filepath.Join(filepath.Dir(cfg.reposDir), "state", "habits.json"))
	if cfg.pipeline == "" {
		return config{}, domain.Error(domain.ErrValidation, "missing required env var", slog.String("var", "PIPELINE_URL"))
	}
	if cfg.token == "" {
		return config{}, domain.Error(domain.ErrValidation, "missing required env var", slog.String("var", "PIPELINE_TOKEN"))
	}
	if cfg.logoutURL != "" {
		_, err := url.Parse(cfg.logoutURL)
		if err != nil || !strings.HasPrefix(cfg.logoutURL, "/") || strings.HasPrefix(cfg.logoutURL, "//") || strings.Contains(cfg.logoutURL, `\`) {
			return config{}, domain.Error(domain.ErrValidation, "invalid env var", slog.String("var", "SYNTH_LOGOUT_URL"))
		}
	}
	return cfg, nil
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
