package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"claude-memory-sync/internal/changeundo"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/extractstore"
	"claude-memory-sync/internal/flows"
	"claude-memory-sync/internal/footprint"
	"claude-memory-sync/internal/knowgraph"
	"claude-memory-sync/internal/lessons"
	"claude-memory-sync/internal/library"
	"claude-memory-sync/internal/llm"
	"claude-memory-sync/internal/machines"
	"claude-memory-sync/internal/machinestore"
	"claude-memory-sync/internal/notify"
	"claude-memory-sync/internal/overview"
	"claude-memory-sync/internal/pipeline/client"
	"claude-memory-sync/internal/repeats"
	"claude-memory-sync/internal/syncstatus"
	"claude-memory-sync/internal/synthapi"
	"claude-memory-sync/internal/synthsched"
	"claude-memory-sync/internal/synthsettings"
	"claude-memory-sync/internal/tooladapter/supported"
	"claude-memory-sync/internal/usage"
)

const (
	worker            = "synth"
	pipelineTimeout   = 30 * time.Second
	readHeaderTimeout = 5 * time.Second
	shutdownTimeout   = 30 * time.Second
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	os.Exit(serve())
}

func serve() int {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := run(ctx); err != nil {
		domain.LogError(ctx, "synth stopped", err)
		return 1
	}
	return 0
}

func run(ctx context.Context) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}

	converter := machinestore.New(supported.Registry())
	pipe := client.New(client.Config{URL: cfg.pipeline, Token: cfg.token}, &http.Client{Timeout: pipelineTimeout})
	if err := migrateStore(ctx, cfg, converter); err != nil {
		return err
	}
	if err := migratePipelineState(ctx, cfg, converter, pipe); err != nil {
		return err
	}
	settings := synthsettings.New(pipe, cfg.oauthToken)
	runner := llm.New(settings)
	graph := knowgraph.NewStore(cfg.workDir, cfg.graphFile, usage.Source{ReposDir: cfg.reposDir, Converter: converter})
	extracts := extractstore.Store{Dir: cfg.extracts}
	flowRunner := flows.New(
		flows.Config{ReposDir: cfg.reposDir, Converter: converter, WorkDir: cfg.workDir, Lock: cfg.lock, Worker: worker},
		flows.Deps{LLM: runner, Recorder: recorder{store: pipe}, Settings: settings, Pipeline: pipe, Notifier: notify.NewSender(), Graph: graph, Sessions: extracts, Progress: lessons.Progress{File: cfg.lessonsProgress}, Habits: pipe, HabitsProgress: lessons.Progress{File: cfg.habitsProgress}},
	)

	sched, err := synthsched.New(settings, flowRunner, pipe, extracts)
	if err != nil {
		return err
	}
	if err := sched.Start(ctx); err != nil {
		return err
	}
	registry := machines.Store{Path: cfg.machines}
	syncStatus := syncstatus.Source{ReposDir: cfg.reposDir, Registry: registry}
	repeated := repeats.New(extracts, cfg.repeatsDismissed)
	srv := &http.Server{
		Addr: cfg.addr,
		Handler: synthapi.New(synthapi.Deps{
			Pipeline:   pipe,
			Settings:   settings,
			Flows:      flowRunner,
			Scheduler:  sched,
			LLM:        runner,
			Footprint:  footprint.Build,
			Graph:      graph,
			Usage:      usage.Source{ReposDir: cfg.reposDir, Converter: converter},
			Changes:    pipe,
			ChangeUndo: changeundo.Service{Pipeline: pipe, Options: changeundo.Options{WorkDir: cfg.workDir, ReposDir: cfg.reposDir, Lock: cfg.lock}},
			Library:    library.Service{Pipeline: pipe, Usage: usage.Source{ReposDir: cfg.reposDir, Converter: converter}, Options: library.Options{WorkDir: cfg.workDir, ReposDir: cfg.reposDir, Lock: cfg.lock}},
			Overview:   overview.Service{Pipeline: pipe, Settings: settings, Flows: flowRunner, Graph: graph, Sync: syncStatus, WorkDir: cfg.workDir, ReposDir: cfg.reposDir},
			Sync:       syncStatus,
			Registry:   registry,
			Extracts:   extracts,
			Repeats:    repeated,
			Habits:     pipe,
			WorkDir:    cfg.workDir,
			WebDir:     cfg.webDir,
			LogoutURL:  cfg.logoutURL,
		}),
		ReadHeaderTimeout: readHeaderTimeout,
	}

	return serveUntilDone(ctx, srv, sched, repeated)
}

func serveUntilDone(ctx context.Context, srv *http.Server, sched *synthsched.Scheduler, repeated *repeats.Service) error {
	go func() {
		if err := repeated.Warm(ctx); err != nil && ctx.Err() == nil {
			domain.LogWarn(ctx, "warm repeats failed", err)
		}
	}()

	serveErr := make(chan error, 1)
	go func() {
		slog.InfoContext(ctx, "starting synth", slog.String("addr", srv.Addr))
		serveErr <- srv.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		return errors.Join(domain.Error(err, "serve synth failed"), sched.Shutdown())
	case <-ctx.Done():
	}

	slog.InfoContext(ctx, "shutting down synth")
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return errors.Join(domain.Error(err, "shutdown synth server failed"), sched.Shutdown())
	}
	return sched.Shutdown()
}
