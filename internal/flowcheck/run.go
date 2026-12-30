package flowcheck

import (
	"context"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"sync"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/flows"
	"claude-memory-sync/internal/gitutil"
	"claude-memory-sync/internal/knowgraph"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/lessons"
	"claude-memory-sync/internal/llm"
	"claude-memory-sync/internal/machinestore"
	"claude-memory-sync/internal/runs"
	"claude-memory-sync/internal/synthsettings"
	"claude-memory-sync/internal/tooladapter/supported"
	"claude-memory-sync/internal/usage"
	"claude-memory-sync/internal/workrepo"
)

const (
	repetitionPrefix = "run-"
	seedMessage      = "seed"
	dirPerm          = 0o700
	filePerm         = 0o600
)

//go:generate go tool moq -out models_mock.go . Models:MockModels
type Models interface {
	In(dir string) flows.LLM
}

type LoginModels struct{}

func (LoginModels) In(dir string) flows.LLM {
	return llm.New(nil, llm.WithLogin(dir))
}

type Options struct {
	Set      Set
	Runs     int
	Dir      string
	Settings *synthsettings.Service
	Models   Models
}

type workspace struct {
	dir   string
	repos string
	work  string
	lock  string
}

func Run(ctx context.Context, opts Options) (Report, error) {
	repetitions := make([]Repetition, opts.Runs)
	var wg sync.WaitGroup
	for i := range opts.Runs {
		wg.Go(func() {
			repetition, err := repeat(ctx, opts, i+1)
			if err != nil {
				domain.LogError(ctx, "flow check repetition failed", err)
				repetition.NotMeasured = err.Error()
			}
			repetitions[i] = repetition
		})
	}
	wg.Wait()
	if ctx.Err() != nil {
		return Report{}, domain.Error(ctx.Err(), "flow check cancelled")
	}
	return newReport(opts.Set, repetitions), nil
}

func repeat(ctx context.Context, opts Options, number int) (Repetition, error) {
	dir := filepath.Join(opts.Dir, repetitionPrefix+strconv.Itoa(number))
	space := workspace{
		dir:   dir,
		repos: filepath.Join(dir, "repos"),
		work:  filepath.Join(dir, "work"),
		lock:  filepath.Join(dir, "lock"),
	}
	repetition := Repetition{Number: number, Flows: []FlowRun{}, Proposals: []Proposal{}, FailedSteps: []FailedStep{}}
	if err := seed(ctx, opts.Set, space); err != nil {
		return repetition, domain.Error(err, "set up the store failed", slog.Int("run", number))
	}

	converter := machinestore.New(supported.Registry())
	model := &countingModel{model: opts.Models.In(space.dir)}
	recorder := &memoryRecorder{}
	proposals := &memoryPipeline{}
	graph := knowgraph.NewStore(space.work, filepath.Join(dir, "graph.json"), usage.Source{ReposDir: space.repos, Converter: converter})
	runner := flows.New(
		flows.Config{ReposDir: space.repos, WorkDir: space.work, Lock: space.lock, Worker: machineName, Converter: converter},
		flows.Deps{
			LLM:      model,
			Recorder: recorder,
			Settings: opts.Settings,
			Pipeline: proposals,
			Notifier: silentNotifier{},
			Graph:    graph,
			Sessions: newMemorySessions(opts.Set.Sessions),
			Progress: lessons.Progress{File: filepath.Join(dir, "lessons-progress.json")},
		},
	)

	for _, flow := range []flows.Name{flows.Lessons, flows.Dream} {
		model.calls = 0
		recorder.status = runs.StatusFailed
		runID, err := runner.Run(ctx, flow, runs.TriggerManual)
		switch {
		case err != nil && runID == "":
			repetition.NotMeasured = string(flow) + " did not start: " + domain.UserMessage(err)
		case model.err != nil:
			repetition.NotMeasured = string(flow) + ": a model call failed: " + model.err.Error()
		case model.calls == 0:
			repetition.NotMeasured = string(flow) + " made no model call"
		}
		repetition.Flows = append(repetition.Flows, FlowRun{Flow: flow, Calls: model.calls, Status: recorder.status})
		if repetition.NotMeasured != "" {
			break
		}
	}
	repetition.FailedSteps = append(repetition.FailedSteps, recorder.failed...)
	repetition.Proposals = proposals.created()
	if repetition.NotMeasured != "" {
		return repetition, nil
	}

	failures, err := checkCases(ctx, opts.Set, space.work)
	if err != nil {
		return repetition, domain.Error(err, "read the result failed", slog.Int("run", number))
	}
	repetition.failures = failures
	return repetition, nil
}

func seed(ctx context.Context, set Set, space workspace) error {
	if err := os.MkdirAll(space.repos, dirPerm); err != nil {
		return domain.Error(err, "create repository directory failed", slog.String("dir", space.repos))
	}
	bare := filepath.Join(space.repos, "canonical.git")
	if err := gitutil.Run(ctx, "", "init", "--bare", "--initial-branch=main", bare); err != nil {
		return domain.Error(err, "create store repository failed", slog.String("repo", bare))
	}
	if err := workrepo.EnsureWork(ctx, space.repos, space.work); err != nil {
		return err
	}
	options := workrepo.WriteOptions{WorkDir: space.work, Lock: space.lock, Message: seedMessage, Pathspecs: []string{layout.KnowledgeDir()}}
	err := workrepo.WriteAndCommit(ctx, options, func() error {
		root, err := os.OpenRoot(space.work)
		if err != nil {
			return domain.Error(err, "open work directory failed")
		}
		defer func() { _ = root.Close() }()
		for _, file := range set.seeded() {
			err := root.MkdirAll(path.Dir(file.path), dirPerm)
			if err == nil {
				err = root.WriteFile(file.path, []byte(file.content), filePerm)
			}
			if err != nil {
				return domain.Error(err, "write seeded file failed", slog.String("path", file.path))
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return workrepo.Push(ctx, space.work, space.lock)
}
