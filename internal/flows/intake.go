package flows

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"claude-memory-sync/internal/archive"
	"claude-memory-sync/internal/corpus"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/frontmatter"
	"claude-memory-sync/internal/gitutil"
	"claude-memory-sync/internal/guardrails"
	"claude-memory-sync/internal/intake"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/ops"
	"claude-memory-sync/internal/storelinks"
	"claude-memory-sync/internal/synclist"
	"claude-memory-sync/internal/tooladapter/supported"
	"claude-memory-sync/internal/workrepo"
)

const (
	intakeJudgePrompt     = "intake-judge"
	intakeHeldOpPrefix    = "held op "
	intakeUnmatchedPrefix = "unmatched " + intakeHeldOpPrefix
	intakeLinksMessage    = "intake: links"
)

type intakeReleasedNames struct {
	copied    map[string]bool
	rewritten map[string]bool
}

type intakeReasons struct {
	own     map[string]string
	sourced map[string]string
}

func (r *Runner) intake(ctx context.Context, x *run) error {
	var rules synclist.Rules
	err := x.step(ctx, stepSyncRules, func(ctx context.Context) (string, error) {
		var err error
		rules, err = r.intakeSyncRules(ctx)
		return "", err
	})
	if err != nil {
		return err
	}

	err = x.step(ctx, stepEnsureWork, r.intakeEnsureWork)
	if err != nil {
		return err
	}

	var scan intake.ScanResult
	err = x.step(ctx, stepScan, func(ctx context.Context) (string, error) {
		return r.intakeScan(ctx, x, rules, &scan)
	})
	if err != nil {
		return err
	}

	err = x.step(ctx, stepDropArchived, func(ctx context.Context) (string, error) {
		return r.intakeDropArchived(ctx, x, &scan)
	})
	if err != nil {
		return err
	}

	err = x.step(ctx, stepConfigMerge, func(ctx context.Context) (string, error) {
		return r.intakeConfigMerge(ctx, scan)
	})
	if err != nil {
		return err
	}

	err = x.step(ctx, stepSyncLists, func(ctx context.Context) (string, error) {
		return r.intakeSyncLists(ctx, x, rules, scan)
	})
	if err != nil {
		return err
	}

	keys := intakeProjectKeys(scan)
	err = x.step(ctx, stepProjectKeys, func(_ context.Context) (string, error) {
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
	var replacements []storelinks.Replacement
	if err := r.intakeJudgeAll(ctx, x, keys, scan, held, &replacements); err != nil {
		return err
	}

	err := x.step(ctx, stepLinks, func(ctx context.Context) (string, error) {
		return r.intakeLinks(ctx, replacements)
	})
	if err != nil {
		return err
	}

	err = x.step(ctx, stepPush, func(ctx context.Context) (string, error) {
		return "", workrepo.Push(ctx, r.cfg.WorkDir, r.cfg.Lock)
	})
	if err != nil {
		return err
	}

	err = x.step(ctx, stepAdvanceMarkers, func(ctx context.Context) (string, error) {
		return "", r.intakeAdvanceMarkers(ctx, scan, held)
	})
	if err != nil {
		return err
	}

	if len(held) == 0 {
		return nil
	}

	err = x.step(ctx, stepHeld, func(_ context.Context) (string, error) {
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

func (r *Runner) intakeJudgeAll(ctx context.Context, x *run, keys []string, scan intake.ScanResult, held map[string][]intake.HeldFile, replacements *[]storelinks.Replacement) error {
	x.count("projects", len(keys))
	for _, key := range keys {
		err := x.step(ctx, stepJudgePrefix+key, func(ctx context.Context) (string, error) {
			return r.intakeJudgeStep(ctx, x, key, scan, held, replacements)
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (r *Runner) intakeJudgeStep(ctx context.Context, x *run, key string, scan intake.ScanResult, held map[string][]intake.HeldFile, replacements *[]storelinks.Replacement) (string, error) {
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
	intakeAddHeld(key, scan, applied, held)

	targets := map[string][]string{}
	for _, name := range slices.Sorted(maps.Keys(applied.AppliedSources)) {
		for _, source := range applied.AppliedSources[name] {
			targets[source] = append(targets[source], layout.Note(key, name))
		}
	}
	for name, holders := range applied.Covered {
		for _, by := range holders {
			targets[name] = append(targets[name], layout.Note(key, by))
		}
	}

	found, err := r.intakeReplacements(ctx, key, scan, targets)
	if err != nil {
		return "", err
	}
	*replacements = append(*replacements, found...)

	out, err := json.Marshal(applied)
	if err != nil {
		return "", domain.Error(err, "encode step result failed")
	}
	return string(out), nil
}

func (r *Runner) intakeReplacements(ctx context.Context, key string, scan intake.ScanResult, targets map[string][]string) ([]storelinks.Replacement, error) {
	var replacements []storelinks.Replacement
	reader := intake.CandidateReader{ReposDir: r.cfg.ReposDir, Converter: r.cfg.Converter}
	for _, client := range scan.Clients {
		for _, cand := range client.Memory {
			base := path.Base(cand.StorePath)
			holders := slices.Compact(slices.Sorted(slices.Values(targets[base])))
			if cand.Project != key || len(holders) != 1 || holders[0] == layout.Note(key, base) {
				continue
			}
			content, err := reader.StoreContent(ctx, client, cand)
			if err != nil {
				return nil, err
			}
			replacements = append(replacements, storelinks.Replacement{Project: key, Names: storelinks.Names(base, content), Target: holders[0]})
		}
	}
	return replacements, nil
}

func (r *Runner) intakeLinks(ctx context.Context, replacements []storelinks.Replacement) (string, error) {
	var paths []string
	err := gitutil.WithFileLock(r.cfg.Lock, func() error {
		archived, err := archive.Replacements(r.cfg.WorkDir)
		if err == nil {
			paths, err = storelinks.Follow(r.cfg.WorkDir, slices.Concat(replacements, archived))
		}
		if err == nil && len(paths) > 0 {
			_, err = workrepo.CommitPaths(ctx, r.cfg.WorkDir, intakeLinksMessage, paths)
		}
		if err == nil {
			return nil
		}
		return r.dreamAbort(ctx, err)
	})
	if err != nil {
		return "", err
	}
	if len(paths) == 0 {
		return "no links to update", nil
	}
	return "updated links in " + strconv.Itoa(len(paths)) + " files", nil
}

func intakeAddHeld(key string, scan intake.ScanResult, applied ops.ApplyResult, held map[string][]intake.HeldFile) {
	if len(applied.Held) == 0 {
		return
	}

	released := intakeReleased(applied.AppliedSources)
	reasons := intakeHeldReasons(applied.Held)
	unmatched := intakeUnmatchedPrefix + applied.Held[0].Name + ": " + applied.Held[0].Reason

	for _, client := range scan.Clients {
		if client.ID == "" {
			continue
		}
		for _, cand := range client.Memory {
			base := path.Base(cand.StorePath)
			name := guardrails.NormalizeFilenameCase(base)
			reason := cmp.Or(reasons.own[name], reasons.sourced[base])
			if cand.Project != key || (reason == "" && (released.copied[base] || released.rewritten[name])) {
				continue
			}
			held[client.ID] = append(held[client.ID], intake.HeldFile{Path: cand.Path, Reason: cmp.Or(reason, unmatched)})
		}
	}
}

func intakeReleased(appliedSources map[string][]string) intakeReleasedNames {
	released := intakeReleasedNames{copied: map[string]bool{}, rewritten: map[string]bool{}}
	for name, sources := range appliedSources {
		if len(sources) == 0 {
			released.rewritten[guardrails.NormalizeFilenameCase(name)] = true
		}
		for _, source := range sources {
			released.copied[source] = true
		}
	}
	return released
}

func intakeHeldReasons(heldOps []ops.RejectedOp) intakeReasons {
	reasons := intakeReasons{own: map[string]string{}, sourced: map[string]string{}}
	for _, op := range slices.Backward(heldOps) {
		reasons.own[guardrails.NormalizeFilenameCase(op.Name)] = op.Reason
		for _, source := range op.Sources {
			reasons.sourced[source] = intakeHeldOpPrefix + op.Name + ": " + op.Reason
		}
	}
	return reasons
}

func (r *Runner) intakeDropArchived(ctx context.Context, x *run, scan *intake.ScanResult) (string, error) {
	reader := intake.CandidateReader{ReposDir: r.cfg.ReposDir, Converter: r.cfg.Converter}
	keys := intakeProjectKeys(*scan)
	pathspecs := make([]string, 0, len(keys))
	for _, key := range keys {
		pathspecs = append(pathspecs, layout.NotesDir(key))
	}
	var known intake.KnownNotes
	err := workrepo.WriteAndCommit(ctx, workrepo.WriteOptions{
		WorkDir:   r.cfg.WorkDir,
		Lock:      r.cfg.Lock,
		Message:   "intake: dates",
		Pathspecs: pathspecs,
	}, func() error {
		var err error
		known, err = intake.DropKnown(ctx, reader, r.cfg.WorkDir, *scan)
		if err != nil {
			return err
		}
		return intake.WriteDates(reader, r.cfg.WorkDir, known.Dates)
	})
	if err != nil {
		return "", err
	}
	x.count("unchanged", known.Unchanged)
	x.count("dated", len(known.Dates))
	*scan = known.Scan
	out, err := json.Marshal(known.Archived)
	if err != nil {
		return "", domain.Error(err, "encode step result failed")
	}
	return string(out), nil
}

func (r *Runner) intakeConfigMerge(ctx context.Context, scan intake.ScanResult) (string, error) {
	var merged intake.MergeResult
	err := workrepo.WriteAndCommit(ctx, workrepo.WriteOptions{
		WorkDir:   r.cfg.WorkDir,
		Lock:      r.cfg.Lock,
		Message:   "intake: config",
		Pathspecs: layout.ConfigAreas(),
	}, func() error {
		var err error
		merged, err = intake.MergeConfig(ctx, r.cfg.ReposDir, r.cfg.WorkDir, scan, r.cfg.Converter)
		return err
	})
	if err != nil {
		return "", err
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
	err := workrepo.WriteAndCommit(ctx, workrepo.WriteOptions{
		WorkDir:   r.cfg.WorkDir,
		Lock:      r.cfg.Lock,
		Message:   "intake: sync lists",
		Pathspecs: append(layout.ConfigAreas(), synclist.FileName),
	}, func() error {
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
	reader := intake.CandidateReader{ReposDir: r.cfg.ReposDir, Converter: r.cfg.Converter}
	if err := corpus.WriteContext(ctx, &input, reader, r.cfg.WorkDir, key, scan); err != nil {
		return ops.ApplyResult{}, domain.WrapError(err, slog.String("project", key))
	}

	dates, err := r.intakeSourceDates(ctx, reader, key, scan)
	if err != nil {
		return ops.ApplyResult{}, domain.WrapError(err, slog.String("project", key))
	}

	output, err := x.ask(ctx, intakeJudgePrompt, ParamSynthModel, input.String())
	if err != nil {
		return ops.ApplyResult{}, domain.WrapError(err, slog.String("project", key))
	}

	opts := ops.ApplyOptions{MemoryDir: filepath.Join(r.cfg.WorkDir, filepath.FromSlash(layout.NotesDir(key))), ReservesNoteFile: supported.Registry().ReservesNoteFile, SourceDates: dates}
	var applied ops.ApplyResult
	err = workrepo.WriteAndCommit(ctx, workrepo.WriteOptions{
		WorkDir:   r.cfg.WorkDir,
		Lock:      r.cfg.Lock,
		Message:   "intake: " + key,
		Pathspecs: []string{layout.NotesDir(key)},
	}, func() error {
		var err error
		applied, err = ops.Apply(ctx, opts, strings.NewReader(output))
		return err
	})
	if err != nil {
		return ops.ApplyResult{}, domain.WrapError(err, slog.String("project", key))
	}
	return applied, nil
}

func (r *Runner) intakeSourceDates(ctx context.Context, reader intake.CandidateReader, key string, scan intake.ScanResult) (map[string]time.Time, error) {
	dates := map[string]time.Time{}
	for _, client := range scan.Clients {
		for _, cand := range client.Memory {
			if cand.Project != key {
				continue
			}
			at, err := reader.CandidateDate(ctx, client, cand, r.cfg.WorkDir)
			if err != nil {
				return nil, err
			}
			base := path.Base(cand.StorePath)
			if previous, seen := dates[base]; seen {
				at = frontmatter.Newest(previous, at)
			}
			dates[base] = at
		}
	}
	return dates, nil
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
