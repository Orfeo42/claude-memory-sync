package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/extractpreview"
	"claude-memory-sync/internal/sessionextract/readers"
	"claude-memory-sync/internal/syncer"
)

const (
	stateDirName    = "claude-memory-agent"
	configFileName  = "config.yaml"
	defaultInterval = 15 * time.Minute
	previewFlag     = "extract-preview"
	projectFlag     = "extract-project"
	previewFailed   = "extract preview failed"
)

var (
	version         = "dev"
	slugUnsafeChars = regexp.MustCompile(`[^A-Za-z0-9]`)
)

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
		SlugPrefix: requireEnv("MEMORY_SLUG_PREFIX"),
		ClaudeDir:  os.Getenv("MEMORY_CLAUDE_DIR"),
		StateDir:   os.Getenv("MEMORY_STATE_DIR"),
		Interval:   defaultInterval,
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
	} else {
		slog.Info("sync cycle completed")
	}
	if err := agent.SendExtracts(ctx); err != nil {
		logFailures(ctx, "session extracts not sent", err)
	}
}

func runOnceEnabled() bool {
	return os.Getenv("MEMORY_RUN_ONCE") == "true"
}

func logFailures(ctx context.Context, msg string, err error) {
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		for _, failure := range joined.Unwrap() {
			logFailures(ctx, msg, failure)
		}
		return
	}
	if errors.Is(err, domain.ErrUpstream) {
		domain.LogWarn(ctx, msg, err)
		return
	}
	domain.LogError(ctx, msg, err)
}

func knownSecretsLine(accepted int, token string) string {
	line := "Known secret values loaded: " + strconv.Itoa(accepted)
	switch {
	case token == "":
		return line + " (MEMORY_TOKEN is not set, the service has it)"
	case accepted == 0:
		return line + " (MEMORY_TOKEN is shorter than 8 characters and is not used)"
	}
	return line
}

func previewSources() ([]extractpreview.Source, error) {
	path, err := configPath()
	if err != nil {
		return nil, domain.Error(err, "resolve config path failed")
	}
	slugPrefix := os.Getenv("MEMORY_SLUG_PREFIX")
	if slugPrefix == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, domain.Error(err, "resolve home dir failed")
		}
		slugPrefix = slugUnsafeChars.ReplaceAllString(home, "-")
	}
	read, err := syncer.ReadClientConfig(syncer.Config{ConfigPath: path, ClaudeDir: os.Getenv("MEMORY_CLAUDE_DIR")})
	if err != nil {
		return nil, err
	}

	var sources []extractpreview.Source
	for _, name := range read.Client.RootNames() {
		root := read.Client.Roots[name]
		reader, ok := readers.For(string(root.Kind), slugPrefix)
		if !ok {
			continue
		}
		dir, err := syncer.ResolveRootPath(name, root.Path)
		if err != nil {
			return nil, err
		}
		sources = append(sources, extractpreview.Source{Root: dir, Reader: reader})
	}
	return sources, nil
}

func runExtractPreview(ctx context.Context, outDir, project string, stdout, stderr io.Writer) int {
	slog.SetDefault(slog.New(slog.NewJSONHandler(stderr, nil)))

	if outDir == "" {
		err := domain.Error(domain.ErrValidation, "-"+previewFlag+" needs a directory, and -"+projectFlag+" works only together with it")
		domain.LogError(ctx, previewFailed, err)
		return 1
	}
	sources, err := previewSources()
	if err != nil {
		domain.LogError(ctx, previewFailed, err)
		return 1
	}
	absolute, err := filepath.Abs(outDir)
	if err != nil {
		domain.LogError(ctx, previewFailed, domain.Error(err, "resolve output dir failed", slog.String("dir", outDir)))
		return 1
	}

	token := os.Getenv("MEMORY_TOKEN")
	report, runErr := extractpreview.Run(ctx, extractpreview.Options{
		Sources:      sources,
		OutDir:       outDir,
		Project:      project,
		KnownSecrets: []string{token},
	})
	if runErr == nil || len(report.Projects) > 0 {
		if err := report.Write(stdout); err != nil {
			domain.LogError(ctx, previewFailed, err)
			return 1
		}
		fmt.Fprintln(stdout, knownSecretsLine(report.KnownSecrets, token))
	}
	if runErr != nil {
		logFailures(ctx, previewFailed, runErr)
		return 1
	}
	fmt.Fprintln(stdout, "Nothing was sent. Extracts written to "+absolute)
	return 0
}

func main() {
	showVersion := flag.Bool("version", false, "print version and exit")
	previewDir := flag.String(previewFlag, "", "write the cleaned session logs to this empty directory, send nothing, and exit")
	previewProject := flag.String(projectFlag, "", "limit -"+previewFlag+" to one project key, such as HOME-alpha")
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return
	}
	preview := false
	flag.Visit(func(f *flag.Flag) {
		preview = preview || f.Name == previewFlag || f.Name == projectFlag
	})
	if preview {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		context.AfterFunc(ctx, stop)
		code := runExtractPreview(ctx, *previewDir, *previewProject, os.Stdout, os.Stderr)
		stop()
		os.Exit(code)
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	cfg := loadConfig()

	agent := syncer.New(cfg)

	slog.Info("starting memory-agent",
		slog.String("version", version),
		slog.String("server_url", cfg.ServerURL),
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
