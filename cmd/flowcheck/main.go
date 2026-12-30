package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"strings"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/flowcheck"
)

const (
	defaultRuns    = 3
	dirPerm        = 0o700
	reportPerm     = 0o600
	paramSeparator = "="
	tempPattern    = "flowcheck-"
)

type paramFlags []flowcheck.Param

func (p *paramFlags) String() string {
	parts := make([]string, 0, len(*p))
	for _, param := range *p {
		parts = append(parts, param.Key+paramSeparator+param.Value)
	}
	return strings.Join(parts, ",")
}

func (p *paramFlags) Set(raw string) error {
	key, value, found := strings.Cut(raw, paramSeparator)
	if !found || key == "" {
		return domain.Error(domain.ErrValidation, "param must be key=value", slog.String("param", raw))
	}
	*p = append(*p, flowcheck.Param{Key: key, Value: value})
	return nil
}

type config struct {
	set       string
	runs      int
	overrides flowcheck.Overrides
	jsonFile  string
	keep      string
}

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stderr, nil)))
	os.Exit(execute(os.Args[1:]))
}

func execute(args []string) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	cfg, err := parseFlags(args)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		domain.LogError(ctx, "flow check failed", err)
		return 1
	}
	set, err := flowcheck.Load(cfg.set)
	if err != nil {
		domain.LogError(ctx, "flow check failed", err)
		return 1
	}
	report, err := run(ctx, cfg, set, flowcheck.LoginModels{}, os.Stdout)
	if err != nil {
		domain.LogError(ctx, "flow check failed", err)
		return 1
	}
	for _, repetition := range report.Runs {
		if repetition.NotMeasured != "" {
			return 1
		}
	}
	return 0
}

func parseFlags(args []string) (config, error) {
	var cfg config
	var params paramFlags
	set := flag.NewFlagSet("flowcheck", flag.ContinueOnError)
	set.StringVar(&cfg.set, "set", flowcheck.SetMain, "set of cases: main or held-back")
	set.IntVar(&cfg.runs, "runs", defaultRuns, "repetitions, run at the same time")
	set.StringVar(&cfg.overrides.PromptsDir, "prompts", "", "directory whose <name>.md files replace prompts")
	set.Var(&params, "param", "setting as key=value, repeatable")
	set.StringVar(&cfg.jsonFile, "json", "", "file to write the report to as JSON")
	set.StringVar(&cfg.keep, "keep", "", "empty or absent directory to work in and leave")
	if err := set.Parse(args); err != nil {
		return config{}, domain.Error(err, "parse flags failed")
	}
	if cfg.runs < 1 {
		return config{}, domain.Error(domain.ErrValidation, "runs must be at least 1", slog.Int("runs", cfg.runs))
	}
	cfg.overrides.Params = params
	return cfg, nil
}

func run(ctx context.Context, cfg config, set flowcheck.Set, models flowcheck.Models, stdout io.Writer) (flowcheck.Report, error) {
	settings, err := flowcheck.NewSettings(ctx, cfg.overrides)
	if err != nil {
		return flowcheck.Report{}, err
	}

	dir, err := workDirectory(cfg.keep)
	if err != nil {
		return flowcheck.Report{}, err
	}
	if cfg.keep == "" {
		defer func() {
			if err := os.RemoveAll(dir); err != nil {
				domain.LogWarn(ctx, "remove temporary directory failed", domain.Error(err, "remove directory", slog.String("dir", dir)))
			}
		}()
	}

	var jsonFile *os.File
	if cfg.jsonFile != "" {
		jsonFile, err = os.OpenFile(cfg.jsonFile, os.O_WRONLY|os.O_CREATE, reportPerm)
		if err != nil {
			return flowcheck.Report{}, domain.Error(err, "open report file failed", slog.String("file", cfg.jsonFile))
		}
		defer func() { _ = jsonFile.Close() }()
	}

	report, err := flowcheck.Run(ctx, flowcheck.Options{Set: set, Runs: cfg.runs, Dir: dir, Settings: settings, Models: models})
	if err != nil {
		return flowcheck.Report{}, err
	}
	if _, err := io.WriteString(stdout, report.Text()); err != nil {
		return report, domain.Error(err, "write report failed")
	}
	if jsonFile == nil {
		return report, nil
	}
	return report, writeReport(jsonFile, report)
}

func writeReport(file *os.File, report flowcheck.Report) error {
	encoded, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return domain.Error(err, "encode report failed")
	}
	info, err := file.Stat()
	if err == nil && info.Mode().IsRegular() {
		err = file.Truncate(0)
	}
	if err == nil {
		_, err = file.Write(append(encoded, '\n'))
	}
	if err := errors.Join(err, file.Close()); err != nil {
		return domain.Error(err, "write report file failed", slog.String("file", file.Name()))
	}
	return nil
}

func workDirectory(keep string) (string, error) {
	if keep == "" {
		dir, err := os.MkdirTemp("", tempPattern)
		if err != nil {
			return "", domain.Error(err, "create temporary directory failed")
		}
		return dir, nil
	}
	entries, err := os.ReadDir(keep)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", domain.Error(err, "read keep directory failed", slog.String("dir", keep))
	}
	if len(entries) > 0 {
		return "", domain.Error(domain.ErrValidation, "keep directory is not empty", slog.String("dir", keep))
	}
	dir, err := filepath.Abs(keep)
	if err == nil {
		err = os.MkdirAll(dir, dirPerm)
	}
	if err != nil {
		return "", domain.Error(err, "create keep directory failed", slog.String("dir", keep))
	}
	return dir, nil
}
