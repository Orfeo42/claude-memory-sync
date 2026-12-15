package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/syncer"
)

const (
	stateDirName    = "claude-memory-agent"
	configFileName  = "config.yaml"
	defaultInterval = 15 * time.Minute
)

var version = "dev"

func defaultClaudeDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".claude"), nil
}

func defaultStateDir() (string, error) {
	if v := os.Getenv("STATE_DIRECTORY"); v != "" {
		first, _, _ := strings.Cut(v, ":")
		return first, nil
	}
	if v := os.Getenv("XDG_STATE_HOME"); v != "" {
		return filepath.Join(v, stateDirName), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "state", stateDirName), nil
}

func configPath() (string, error) {
	if v := os.Getenv("MEMORY_CONFIG"); v != "" {
		return v, nil
	}
	if v := os.Getenv("XDG_CONFIG_HOME"); v != "" {
		return filepath.Join(v, stateDirName, configFileName), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", stateDirName, configFileName), nil
}

func requireEnv(name string) string {
	value := os.Getenv(name)
	if value == "" {
		slog.Error("missing required env var", slog.String("var", name))
		os.Exit(1)
	}
	return value
}

func parseKnowledgeMirror(value string) (bool, error) {
	switch value {
	case "true", "1":
		return true, nil
	case "", "false", "0":
		return false, nil
	}
	return false, domain.Error(domain.ErrValidation, "invalid MEMORY_KNOWLEDGE_MIRROR, want true, 1, false or 0", slog.String("value", value))
}

func loadConfig() syncer.Config {
	cfg := syncer.Config{
		ServerURL:  requireEnv("MEMORY_SERVER_URL"),
		Token:      requireEnv("MEMORY_TOKEN"),
		ClientID:   requireEnv("MEMORY_CLIENT_ID"),
		SlugPrefix: requireEnv("MEMORY_SLUG_PREFIX"),
		ClaudeDir:  os.Getenv("MEMORY_CLAUDE_DIR"),
		StateDir:   os.Getenv("MEMORY_STATE_DIR"),
		Interval:   defaultInterval,
	}

	if cfg.ClaudeDir == "" {
		dir, err := defaultClaudeDir()
		if err != nil {
			slog.Error("cannot resolve claude dir", slog.String("error", err.Error()))
			os.Exit(1)
		}
		cfg.ClaudeDir = dir
	}
	if cfg.StateDir == "" {
		dir, err := defaultStateDir()
		if err != nil {
			slog.Error("cannot resolve state dir", slog.String("error", err.Error()))
			os.Exit(1)
		}
		cfg.StateDir = dir
	}
	path, err := configPath()
	if err != nil {
		slog.Error("cannot resolve config path", slog.String("error", err.Error()))
		os.Exit(1)
	}
	cfg.ConfigPath = path
	if err := os.MkdirAll(cfg.StateDir, 0o700); err != nil {
		slog.Error("cannot create state dir", slog.String("dir", cfg.StateDir), slog.String("error", err.Error()))
		os.Exit(1)
	}
	if v := os.Getenv("MEMORY_INTERVAL"); v != "" {
		interval, err := time.ParseDuration(v)
		if err != nil {
			slog.Error("invalid MEMORY_INTERVAL", slog.String("value", v), slog.String("error", err.Error()))
			os.Exit(1)
		}
		cfg.Interval = interval
	}

	mirror, err := parseKnowledgeMirror(os.Getenv("MEMORY_KNOWLEDGE_MIRROR"))
	if err != nil {
		slog.Error("invalid config", slog.String("error", err.Error()))
		os.Exit(1)
	}
	cfg.KnowledgeMirror = mirror

	return cfg
}

func runCycle(agent *syncer.Agent) {
	ctx := context.Background()
	if err := agent.RunCycle(ctx); err != nil {
		slog.Error("sync cycle failed", slog.String("error", err.Error()))
		return
	}
	slog.Info("sync cycle completed")
}

func runOnceEnabled() bool {
	return os.Getenv("MEMORY_RUN_ONCE") == "true"
}

func main() {
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	cfg := loadConfig()

	agent := syncer.New(cfg)

	slog.Info("starting memory-agent",
		slog.String("version", version),
		slog.String("server_url", cfg.ServerURL),
		slog.String("client_id", cfg.ClientID),
		slog.String("slug_prefix", cfg.SlugPrefix),
		slog.Duration("interval", cfg.Interval),
	)

	runCycle(agent)

	if runOnceEnabled() {
		return
	}

	ticker := time.NewTicker(cfg.Interval)
	defer ticker.Stop()

	for range ticker.C {
		runCycle(agent)
	}
}
