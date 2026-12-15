package storemigrate

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/dream"
	"claude-memory-sync/internal/gitserver"
	"claude-memory-sync/internal/gitutil"
	"claude-memory-sync/internal/machinestore"
	"claude-memory-sync/internal/workrepo"
)

const (
	migrationRefPrefix  = "refs/migrations/store-layout/"
	preMainRef          = migrationRefPrefix + "pre-main"
	mainRef             = "refs/heads/main"
	commitMessage       = "store: move to the tool-neutral layout"
	markerCommitMessage = "store: migrated dream marker"
	commitAllPathspec   = "."
	dirMode             = 0o750
	writeFileMode       = 0o600
)

type Options struct {
	ReposDir  string
	WorkDir   string
	LockPath  string
	Converter machinestore.Converter
	DryRun    bool
}

type Result struct {
	Migrated bool     `json:"migrated"`
	Commit   string   `json:"commit"`
	Moved    int      `json:"moved"`
	Dropped  []string `json:"dropped"`
	Unplaced []string `json:"unplaced"`
	Markers  []string `json:"markers"`
}

func (r Result) Normalize() Result {
	if r.Dropped == nil {
		r.Dropped = []string{}
	}
	if r.Unplaced == nil {
		r.Unplaced = []string{}
	}
	if r.Markers == nil {
		r.Markers = []string{}
	}
	return r
}

func Apply(ctx context.Context, opts Options) (Result, error) {
	var result Result
	err := gitutil.WithFileLock(opts.LockPath, func() error {
		var err error
		result, err = apply(ctx, opts)
		return err
	})
	return result, err
}

func apply(ctx context.Context, opts Options) (Result, error) {
	canonical := gitserver.CanonicalDir(opts.ReposDir)
	main, err := readRef(ctx, canonical, mainRef)
	if err != nil {
		return Result{}, err
	}
	if main == "" {
		return Result{}, nil
	}
	plan, err := planStore(ctx, canonical, main, opts.Converter)
	if err != nil {
		return Result{}, err
	}
	if !plan.Pending() {
		return Result{Unplaced: plan.Unplaced}, nil
	}
	result := Result{Moved: len(plan.Moves), Dropped: plan.Dropped, Unplaced: plan.Unplaced}
	if opts.DryRun {
		return result, nil
	}
	if err := requireWorkAtMain(ctx, opts, main); err != nil {
		return Result{}, err
	}
	commit, err := commitPlan(ctx, opts, canonical, main, plan)
	if err != nil {
		return Result{}, err
	}
	markers, err := moveMarkers(ctx, canonical, main, commit, opts.Converter)
	if err != nil {
		return Result{}, err
	}
	result.Migrated = true
	result.Commit = commit
	result.Markers = markers
	return result, nil
}

func requireWorkAtMain(ctx context.Context, opts Options, main string) error {
	if err := ensureCleanWork(ctx, opts); err != nil {
		return err
	}
	head, err := workrepo.Head(ctx, opts.WorkDir)
	if err != nil {
		return err
	}
	if head != main {
		return domain.Error(ErrUnpushedWork, "refuse to migrate", slog.String("work_head", head), slog.String("main", main))
	}
	return nil
}

func planStore(ctx context.Context, canonical, head string, converter machinestore.Converter) (Plan, error) {
	files, err := readTree(ctx, canonical, head)
	if err != nil {
		return Plan{}, err
	}
	if !NeedsMigration(slices.Collect(maps.Keys(files))) {
		return Plan{}, nil
	}
	plan, err := PlanTree(files, converter)
	if err != nil {
		return Plan{}, err
	}
	if !plan.Pending() {
		return plan, nil
	}
	return plan, verifyRoundTrip(files, plan, converter)
}

func commitPlan(ctx context.Context, opts Options, canonical, head string, plan Plan) (string, error) {
	if err := writePlan(opts.WorkDir, plan); err != nil {
		return "", err
	}
	if err := gitutil.Run(ctx, canonical, "update-ref", preMainRef, head); err != nil {
		return "", domain.Error(err, "save pre-migration head failed")
	}
	commit, err := workrepo.CommitPaths(ctx, opts.WorkDir, commitMessage, []string{commitAllPathspec})
	if err != nil {
		return "", err
	}
	if err := workrepo.PushMain(ctx, opts.WorkDir); err != nil {
		return "", err
	}
	return commit, nil
}

func ensureCleanWork(ctx context.Context, opts Options) error {
	_, err := os.Stat(filepath.Join(opts.WorkDir, ".git"))
	if !errors.Is(err, fs.ErrNotExist) {
		status, err := gitutil.RunOutput(ctx, opts.WorkDir, "status", "--porcelain")
		if err != nil {
			return domain.Error(err, "read work tree status failed")
		}
		if status != "" {
			return domain.Error(ErrDirtyWorkTree, "refuse to migrate")
		}
	}
	return workrepo.EnsureWork(ctx, opts.ReposDir, opts.WorkDir)
}

func writePlan(workDir string, plan Plan) error {
	root, err := os.OpenRoot(workDir)
	if err != nil {
		return domain.Error(err, "open work tree failed")
	}
	defer root.Close()

	removals := slices.Clone(plan.Dropped)
	for _, move := range plan.Moves {
		removals = append(removals, move.From)
	}
	slices.Sort(removals)
	for _, removed := range slices.Compact(removals) {
		if err := root.Remove(removed); err != nil {
			return domain.Error(err, "remove migrated file failed", slog.String("path", removed))
		}
		if err := removeEmptyParents(root, removed); err != nil {
			return err
		}
	}
	for _, move := range plan.Moves {
		if err := root.MkdirAll(path.Dir(move.To), dirMode); err != nil {
			return domain.Error(err, "create store directory failed", slog.String("path", move.To))
		}
		if err := root.WriteFile(move.To, move.Content, writeFileMode); err != nil {
			return domain.Error(err, "write store file failed", slog.String("path", move.To))
		}
	}
	return nil
}

func removeEmptyParents(root *os.Root, p string) error {
	for dir := path.Dir(p); dir != "."; dir = path.Dir(dir) {
		entries, err := fs.ReadDir(root.FS(), dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return domain.Error(err, "read directory failed", slog.String("path", dir))
		}
		if len(entries) > 0 {
			return nil
		}
		if err := root.Remove(dir); err != nil {
			return domain.Error(err, "remove empty directory failed", slog.String("path", dir))
		}
	}
	return nil
}

func moveMarkers(ctx context.Context, canonical, oldHead, newHead string, converter machinestore.Converter) ([]string, error) {
	var moved []string
	for _, ref := range dream.MarkerRefs() {
		value, err := readRef(ctx, canonical, ref)
		if err != nil {
			return nil, err
		}
		if value == "" {
			continue
		}
		target := newHead
		if value != oldHead {
			target, err = migratedMarkerCommit(ctx, canonical, value, converter)
			if err != nil {
				return nil, err
			}
		}
		if target == "" {
			continue
		}
		if err := repointMarker(ctx, canonical, ref, value, target); err != nil {
			return nil, err
		}
		moved = append(moved, ref)
	}
	return moved, nil
}

func repointMarker(ctx context.Context, canonical, ref, saved, target string) error {
	if err := gitutil.Run(ctx, canonical, "update-ref", migrationRefPrefix+path.Base(ref), saved); err != nil {
		return domain.Error(err, "save marker failed", slog.String("ref", ref))
	}
	if err := gitutil.Run(ctx, canonical, "update-ref", ref, target); err != nil {
		return domain.Error(err, "move marker failed", slog.String("ref", ref))
	}
	return nil
}

func migratedMarkerCommit(ctx context.Context, canonical, rev string, converter machinestore.Converter) (string, error) {
	files, err := readTree(ctx, canonical, rev)
	if err != nil {
		return "", err
	}
	if !NeedsMigration(slices.Collect(maps.Keys(files))) {
		return "", nil
	}
	plan, err := PlanTree(files, converter)
	if err != nil {
		return "", err
	}
	migrated := map[string][]byte{}
	for _, p := range slices.Concat(plan.Kept, plan.Unplaced) {
		migrated[p] = files[p]
	}
	for _, move := range plan.Moves {
		migrated[move.To] = move.Content
	}
	return commitParentless(ctx, canonical, migrated, markerCommitMessage)
}

func Revert(ctx context.Context, opts Options) error {
	return gitutil.WithFileLock(opts.LockPath, func() error {
		return revert(ctx, opts)
	})
}

func revert(ctx context.Context, opts Options) error {
	if err := ensureCleanWork(ctx, opts); err != nil {
		return err
	}
	canonical := gitserver.CanonicalDir(opts.ReposDir)
	preMain, err := readRef(ctx, canonical, preMainRef)
	if err != nil {
		return err
	}
	if preMain == "" {
		return domain.Error(ErrNotMigrated, "pre-migration head missing")
	}
	head, err := readRef(ctx, canonical, mainRef)
	if err != nil {
		return err
	}
	parent, err := gitutil.RunOutput(ctx, canonical, "rev-parse", head+"^")
	if err != nil {
		return domain.Error(ErrLaterCommits, "read head parent failed", slog.String("cause", err.Error()))
	}
	if parent != preMain {
		return domain.Error(ErrLaterCommits, "head is not the migration commit", slog.String("head", head))
	}
	if err := gitutil.Run(ctx, canonical, "update-ref", mainRef, preMain, head); err != nil {
		return domain.Error(err, "reset main failed")
	}
	if err := gitutil.Run(ctx, opts.WorkDir, "fetch", "origin"); err != nil {
		return domain.Error(err, "fetch origin failed")
	}
	if err := gitutil.Run(ctx, opts.WorkDir, "reset", "--hard", "origin/main"); err != nil {
		return domain.Error(err, "reset work tree failed")
	}
	return restoreMarkers(ctx, canonical)
}

func restoreMarkers(ctx context.Context, canonical string) error {
	for _, ref := range dream.MarkerRefs() {
		saved, err := readRef(ctx, canonical, migrationRefPrefix+path.Base(ref))
		if err != nil {
			return err
		}
		if saved == "" {
			continue
		}
		if err := gitutil.Run(ctx, canonical, "update-ref", ref, saved); err != nil {
			return domain.Error(err, "restore marker failed", slog.String("ref", ref))
		}
	}
	out, err := gitutil.RunOutput(ctx, canonical, "for-each-ref", "--format=%(refname)", migrationRefPrefix)
	if err != nil {
		return domain.Error(err, "list migration refs failed")
	}
	for ref := range strings.SplitSeq(out, "\n") {
		if ref == "" {
			continue
		}
		if err := gitutil.Run(ctx, canonical, "update-ref", "-d", ref); err != nil {
			return domain.Error(err, "delete migration ref failed", slog.String("ref", ref))
		}
	}
	return nil
}
