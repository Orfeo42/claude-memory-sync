package flows

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"claude-memory-sync/internal/corpus"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitutil"
	"claude-memory-sync/internal/intake"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/ops"
	"claude-memory-sync/internal/synclist"
	"claude-memory-sync/internal/tooladapter/supported"
	"claude-memory-sync/internal/workrepo"
)

const (
	intakeJudgePrompt  = "intake-judge"
	intakeHeldOpPrefix = "held op "
)

func (r *Runner) intake(ctx context.Context, x *run) error {
	var rules synclist.Rules
	err := x.step(ctx, "sync_rules", func(ctx context.Context) (string, error) {
		var err error
		rules, err = r.intakeSyncRules(ctx)
		return "", err
	})
	if err != nil {
		return err
	}

	err = x.step(ctx, "ensure_work", r.intakeEnsureWork)
	if err != nil {
		return err
	}

	var scan intake.ScanResult
	err = x.step(ctx, "scan", func(ctx context.Context) (string, error) {
		return r.intakeScan(ctx, x, rules, &scan)
	})
	if err != nil {
		return err
	}

	err = x.step(ctx, "drop_archived", func(ctx context.Context) (string, error) {
		return r.intakeDropArchived(ctx, &scan)
	})
	if err != nil {
		return err
	}

	err = x.step(ctx, "config_merge", func(ctx context.Context) (string, error) {
		return r.intakeConfigMerge(ctx, scan)
	})
	if err != nil {
		return err
	}

	err = x.step(ctx, "sync_lists", func(ctx context.Context) (string, error) {
		return r.intakeSyncLists(ctx, x, rules, scan)
	})
	if err != nil {
		return err
	}

	keys := intakeProjectKeys(scan)
	err = x.step(ctx, "project_keys", func(_ context.Context) (string, error) {
		out, err := json.Marshal(keys)
		if err != nil {
			return "", domain.Error(err, "encode step result failed")
		}
		return string(out), nil
	})
	if err != nil {
		return err
	}

	return r.intakeFinish(ctx, x, keys, scan)
}

func (r *Runner) intakeFinish(ctx context.Context, x *run, keys []string, scan intake.ScanResult) error {
	held := map[string][]intake.HeldFile{}
	if err := r.intakeJudgeAll(ctx, x, keys, scan, held); err != nil {
		return err
	}

	err := x.step(ctx, "push", func(ctx context.Context) (string, error) {
		return "", workrepo.Push(ctx, r.cfg.WorkDir, r.cfg.Lock)
	})
	if err != nil {
		return err
	}

	err = x.step(ctx, "advance_markers", func(ctx context.Context) (string, error) {
		return "", r.intakeAdvanceMarkers(ctx, scan, held)
	})
	if err != nil {
		return err
	}

	if len(held) == 0 {
		return nil
	}

	err = x.step(ctx, "held", func(_ context.Context) (string, error) {
		out, err := json.Marshal(held)
		if err != nil {
			return "", domain.Error(err, "encode step result failed")
		}
		return string(out), errFilesHeld
	})
	if errors.Is(err, errFilesHeld) {
		return nil
	}
	return err
}

func (r *Runner) intakeJudgeAll(ctx context.Context, x *run, keys []string, scan intake.ScanResult, held map[string][]intake.HeldFile) error {
	x.count("projects", len(keys))
	for _, key := range keys {
		err := x.step(ctx, "judge:"+key, func(ctx context.Context) (string, error) {
			return r.intakeJudgeStep(ctx, x, key, scan, held)
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (r *Runner) intakeJudgeStep(ctx context.Context, x *run, key string, scan intake.ScanResult, held map[string][]intake.HeldFile) (string, error) {
	applied, err := r.intakeJudge(ctx, x, key, scan)
	if err != nil {
		return "", err
	}
	x.count("applied", len(applied.Applied))
	x.count("rejected", len(applied.Rejected))
	x.count("held", len(applied.Held))
	x.count("repaired", len(applied.Repaired))
	for _, repaired := range applied.Repaired {
		for _, fix := range repaired.Fixes {
			x.count("fix_"+fix, 1)
		}
	}
	for _, rejected := range applied.Held {
		intakeAddHeld(key, scan, rejected, held)
	}
	out, err := json.Marshal(applied)
	if err != nil {
		return "", domain.Error(err, "encode step result failed")
	}
	return string(out), nil
}

func intakeAddHeld(key string, scan intake.ScanResult, rejected ops.RejectedOp, held map[string][]intake.HeldFile) {
	exact, project := intakeHeldByName(key, scan, rejected)
	own, others := intakeHeldBySources(key, scan, rejected)
	switch {
	case len(own)+len(others) > 0:
		exact, project = own, others
	case len(exact) > 0:
		project = nil
	}

	for id, files := range exact {
		held[id] = append(held[id], files...)
	}
	for id, files := range project {
		held[id] = append(files, held[id]...)
	}
}

func intakeHeldByName(key string, scan intake.ScanResult, rejected ops.RejectedOp) (map[string][]intake.HeldFile, map[string][]intake.HeldFile) {
	reason := "unmatched held op " + rejected.Name + ": " + rejected.Reason
	exact := map[string][]intake.HeldFile{}
	project := map[string][]intake.HeldFile{}
	for _, client := range scan.Clients {
		for _, cand := range client.Memory {
			if client.ID == "" || cand.Project != key {
				continue
			}
			project[client.ID] = append(project[client.ID], intake.HeldFile{Path: cand.Path, Reason: reason})
			if path.Base(cand.StorePath) == rejected.Name {
				exact[client.ID] = append(exact[client.ID], intake.HeldFile{Path: cand.Path, Reason: rejected.Reason})
			}
		}
	}
	return exact, project
}

func intakeHeldBySources(key string, scan intake.ScanResult, rejected ops.RejectedOp) (map[string][]intake.HeldFile, map[string][]intake.HeldFile) {
	own := map[string][]intake.HeldFile{}
	others := map[string][]intake.HeldFile{}
	matched := []string{}
	for _, client := range scan.Clients {
		for _, cand := range client.Memory {
			name := path.Base(cand.StorePath)
			if client.ID == "" || cand.Project != key || !slices.Contains(rejected.Sources, name) {
				continue
			}
			matched = append(matched, name)
			if name == rejected.Name {
				own[client.ID] = append(own[client.ID], intake.HeldFile{Path: cand.Path, Reason: rejected.Reason})
				continue
			}
			reason := intakeHeldOpPrefix + rejected.Name + ": " + rejected.Reason
			others[client.ID] = append(others[client.ID], intake.HeldFile{Path: cand.Path, Reason: reason})
		}
	}
	for _, source := range rejected.Sources {
		if !slices.Contains(matched, source) {
			return nil, nil
		}
	}
	return own, others
}

func (r *Runner) intakeDropArchived(ctx context.Context, scan *intake.ScanResult) (string, error) {
	before := scan.MemoryCount()
	filtered, err := intake.DropArchived(ctx, intake.CandidateReader{ReposDir: r.cfg.ReposDir, Converter: r.cfg.Converter}, r.cfg.WorkDir, *scan)
	if err != nil {
		return "", err
	}
	*scan = filtered
	out, err := json.Marshal(before - scan.MemoryCount())
	if err != nil {
		return "", domain.Error(err, "encode step result failed")
	}
	return string(out), nil
}

func (r *Runner) intakeConfigMerge(ctx context.Context, scan intake.ScanResult) (string, error) {
	merged, err := intake.MergeConfig(ctx, r.cfg.ReposDir, r.cfg.WorkDir, scan, r.cfg.Converter)
	if err != nil {
		return "", err
	}
	for _, area := range layout.ConfigAreas() {
		_, err = workrepo.Commit(ctx, workrepo.CommitOptions{
			WorkDir:  r.cfg.WorkDir,
			Lock:     r.cfg.Lock,
			Message:  "intake: config",
			Pathspec: area,
		})
		if err != nil {
			return "", err
		}
	}
	out, err := json.Marshal(merged)
	if err != nil {
		return "", domain.Error(err, "encode step result failed")
	}
	return string(out), nil
}

func (r *Runner) intakeScan(ctx context.Context, x *run, rules synclist.Rules, scan *intake.ScanResult) (string, error) {
	var err error
	*scan, err = intake.Scan(ctx, r.cfg.ReposDir, rules, r.cfg.Converter)
	if err != nil {
		return "", err
	}
	for _, client := range scan.Clients {
		x.count("redacted", len(client.Redacted))
		x.count("cleaned", len(client.Cleaned))
	}
	out, err := json.Marshal(*scan)
	if err != nil {
		return "", domain.Error(err, "encode step result failed")
	}
	return string(out), nil
}

func (r *Runner) intakeEnsureWork(ctx context.Context) (string, error) {
	return "", gitutil.WithFileLock(r.cfg.Lock, func() error {
		return workrepo.EnsureWork(ctx, r.cfg.ReposDir, r.cfg.WorkDir)
	})
}

func (r *Runner) intakeSyncRules(ctx context.Context) (synclist.Rules, error) {
	include, err := r.deps.Settings.Param(ctx, ParamSyncInclude)
	if err != nil {
		return synclist.Rules{}, domain.WrapError(err, slog.String("param", ParamSyncInclude))
	}
	exclude, err := r.deps.Settings.Param(ctx, ParamSyncExclude)
	if err != nil {
		return synclist.Rules{}, domain.WrapError(err, slog.String("param", ParamSyncExclude))
	}
	rules := synclist.Rules{Include: synclist.ParseLines(include), Exclude: synclist.ParseLines(exclude)}
	return rules, rules.Validate()
}

func (r *Runner) intakeSyncLists(ctx context.Context, x *run, rules synclist.Rules, scan intake.ScanResult) (string, error) {
	var applied intake.ListsResult
	err := gitutil.WithFileLock(r.cfg.Lock, func() error {
		var err error
		applied, err = intake.ApplyLists(ctx, r.cfg.ReposDir, r.cfg.WorkDir, rules, scan, time.Now(), r.cfg.Converter)
		return err
	})
	if err != nil {
		return "", err
	}
	x.count("lists_removed", len(applied.Removed))
	x.count("lists_restored", len(applied.Restored))
	x.count("lists_waiting", len(applied.Waiting))
	for _, pathspec := range append(layout.ConfigAreas(), synclist.FileName) {
		_, err = workrepo.Commit(ctx, workrepo.CommitOptions{
			WorkDir:  r.cfg.WorkDir,
			Lock:     r.cfg.Lock,
			Message:  "intake: sync lists",
			Pathspec: pathspec,
		})
		if err != nil {
			return "", err
		}
	}
	out, err := json.Marshal(applied)
	if err != nil {
		return "", domain.Error(err, "encode step result failed")
	}
	return string(out), nil
}

func (r *Runner) intakeAdvanceMarkers(ctx context.Context, scan intake.ScanResult, held map[string][]intake.HeldFile) error {
	for _, client := range scan.Clients {
		if client.ID == "" {
			continue
		}
		if err := intake.WriteHeld(ctx, r.cfg.ReposDir, client.ID, client.HeldObject, held[client.ID]); err != nil {
			return domain.WrapError(err, slog.String("client", client.ID))
		}
		if err := intake.AdvanceMarker(ctx, r.cfg.ReposDir, client.ID, client.Head); err != nil {
			return domain.WrapError(err, slog.String("client", client.ID))
		}
	}
	return nil
}

func (r *Runner) intakeJudge(ctx context.Context, x *run, key string, scan intake.ScanResult) (ops.ApplyResult, error) {
	var input bytes.Buffer
	if err := corpus.WriteContext(ctx, &input, intake.CandidateReader{ReposDir: r.cfg.ReposDir, Converter: r.cfg.Converter}, r.cfg.WorkDir, key, scan); err != nil {
		return ops.ApplyResult{}, domain.WrapError(err, slog.String("project", key))
	}

	output, err := x.ask(ctx, intakeJudgePrompt, ParamSynthModel, input.String())
	if err != nil {
		return ops.ApplyResult{}, domain.WrapError(err, slog.String("project", key))
	}

	opts := ops.ApplyOptions{MemoryDir: filepath.Join(r.cfg.WorkDir, filepath.FromSlash(layout.NotesDir(key))), ReservesNoteFile: supported.Registry().ReservesNoteFile}
	applied, err := ops.Apply(ctx, opts, strings.NewReader(output))
	if err != nil {
		return ops.ApplyResult{}, domain.WrapError(err, slog.String("project", key))
	}

	_, err = workrepo.Commit(ctx, workrepo.CommitOptions{
		WorkDir:  r.cfg.WorkDir,
		Lock:     r.cfg.Lock,
		Message:  "intake: " + key,
		Pathspec: layout.NotesDir(key),
	})
	if err != nil {
		return ops.ApplyResult{}, domain.WrapError(err, slog.String("project", key))
	}
	return applied, nil
}

func intakeProjectKeys(scan intake.ScanResult) []string {
	seen := map[string]bool{}
	keys := []string{}
	for _, client := range scan.Clients {
		for _, cand := range client.Memory {
			if seen[cand.Project] {
				continue
			}
			seen[cand.Project] = true
			keys = append(keys, cand.Project)
		}
	}
	slices.Sort(keys)
	return keys
}
