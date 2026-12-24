package dream

import (
	"log/slog"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"claude-memory-sync/internal/archive"
	"claude-memory-sync/internal/changes"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/storelinks"
	"claude-memory-sync/internal/topics"
)

type ApplyOptions struct {
	WorkDir string
	Project string
	RunID   string
	Now     time.Time
	Earlier []storelinks.Replacement
}

type Applied struct {
	Kind    changes.Kind `json:"kind"`
	Reason  string       `json:"reason"`
	Summary string       `json:"summary"`
	Paths   []string     `json:"paths"`

	Replaced []storelinks.Replacement `json:"-"`
}

func Apply(opts ApplyOptions, change Change) (Applied, error) {
	root, err := os.OpenRoot(opts.WorkDir)
	if err != nil {
		return Applied{}, domain.Error(err, "open work tree failed")
	}
	defer root.Close()

	var applied Applied
	switch change.Kind {
	case KindMerge:
		applied, err = applyMerge(root, opts, change)
	case KindMergeInto:
		applied, err = applyMergeInto(root, opts, change)
	case KindRewrite:
		applied, err = applyRewrite(root, opts, change)
	case KindMove:
		applied, err = applyMove(root, opts, change)
	case KindArchive:
		applied, err = applyArchive(opts, change)
	default:
		err = domain.Error(domain.ErrValidation, "unknown change kind")
	}
	if err != nil {
		return Applied{}, domain.WrapError(err, slog.String("project", opts.Project), slog.String("file", change.File))
	}

	slices.Sort(applied.Paths)
	applied.Paths = slices.Compact(applied.Paths)
	return applied, nil
}

func repathTopics(workDir, oldPath, newPath string) ([]string, error) {
	changed, err := topics.Repath(workDir, oldPath, newPath)
	if err != nil {
		return nil, domain.WrapError(err, slog.String("old_path", oldPath), slog.String("new_path", newPath))
	}
	return changed, nil
}

func applyMerge(root *os.Root, opts ApplyOptions, change Change) (Applied, error) {
	memoryDir := layout.NotesDir(opts.Project)
	keepPath := path.Join(memoryDir, change.File)

	var olds []string
	for _, name := range append([]string{change.File}, change.From...) {
		content, err := root.ReadFile(path.Join(memoryDir, name))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return Applied{}, domain.Error(err, "read memory entry failed", slog.String("file", name))
		}
		olds = append(olds, storelinks.Names(name, content)...)
	}

	if err := root.WriteFile(keepPath, change.Content, 0o600); err != nil {
		return Applied{}, domain.Error(err, "write merged entry failed")
	}
	paths := []string{keepPath}
	for _, name := range change.From {
		if err := root.Remove(path.Join(memoryDir, name)); err != nil {
			return Applied{}, domain.Error(err, "remove absorbed entry failed", slog.String("file", name))
		}
		paths = append(paths, path.Join(memoryDir, name))
		topicPaths, err := repathTopics(opts.WorkDir, path.Join(memoryDir, name), keepPath)
		if err != nil {
			return Applied{}, err
		}
		paths = append(paths, topicPaths...)
	}

	replaced := []storelinks.Replacement{{Project: opts.Project, Names: olds, Target: keepPath}}
	rewritten, err := storelinks.Follow(opts.WorkDir, slices.Concat(opts.Earlier, replaced))
	if err != nil {
		return Applied{}, err
	}

	return Applied{
		Kind:     changes.KindMerged,
		Reason:   string(archive.ReasonDuplicate),
		Summary:  "merged " + strings.Join(change.From, ", ") + " into " + change.File + " in " + opts.Project,
		Paths:    append(paths, rewritten...),
		Replaced: replaced,
	}, nil
}

func applyMergeInto(root *os.Root, opts ApplyOptions, change Change) (Applied, error) {
	sourceDir := layout.NotesDir(opts.Project)
	targetDir := layout.NotesDir(change.Target)

	source, err := root.ReadFile(path.Join(sourceDir, change.File))
	if err != nil {
		return Applied{}, domain.Error(err, "read memory entry failed", slog.String("target", change.Target))
	}
	overwritten, err := root.ReadFile(path.Join(targetDir, change.File))
	if err != nil {
		return Applied{}, domain.Error(err, "read overwritten entry failed", slog.String("target", change.Target))
	}
	if err := root.WriteFile(path.Join(targetDir, change.File), change.Content, 0o600); err != nil {
		return Applied{}, domain.Error(err, "write merged entry failed", slog.String("target", change.Target))
	}
	if err := root.Remove(path.Join(sourceDir, change.File)); err != nil {
		return Applied{}, domain.Error(err, "remove merged entry failed", slog.String("target", change.Target))
	}
	topicPaths, err := repathTopics(opts.WorkDir, path.Join(sourceDir, change.File), path.Join(targetDir, change.File))
	if err != nil {
		return Applied{}, err
	}
	replaced := []storelinks.Replacement{
		{Project: opts.Project, Names: storelinks.Names(change.File, source), Target: path.Join(targetDir, change.File)},
		{Project: change.Target, Names: storelinks.Names(change.File, overwritten), Target: path.Join(targetDir, change.File)},
	}
	rewritten, err := storelinks.Follow(opts.WorkDir, slices.Concat(opts.Earlier, replaced))
	if err != nil {
		return Applied{}, err
	}

	return Applied{
		Kind:    changes.KindMerged,
		Reason:  string(archive.ReasonDuplicate),
		Summary: "merged " + change.File + " from " + opts.Project + " into " + change.Target,
		Paths: slices.Concat([]string{
			path.Join(sourceDir, change.File),
			path.Join(targetDir, change.File),
		}, topicPaths, rewritten),
		Replaced: replaced,
	}, nil
}

func applyRewrite(root *os.Root, opts ApplyOptions, change Change) (Applied, error) {
	memoryDir := layout.NotesDir(opts.Project)
	filePath := path.Join(memoryDir, change.File)

	old, err := root.ReadFile(filePath)
	if err != nil {
		return Applied{}, domain.Error(err, "read memory entry failed")
	}
	if err := root.WriteFile(filePath, change.Content, 0o600); err != nil {
		return Applied{}, domain.Error(err, "write rewritten entry failed")
	}

	replaced := []storelinks.Replacement{{Project: opts.Project, Names: storelinks.Names(change.File, old), Target: filePath}}
	rewritten, err := storelinks.Follow(opts.WorkDir, slices.Concat(opts.Earlier, replaced))
	if err != nil {
		return Applied{}, err
	}

	return Applied{
		Kind:     changes.KindRewritten,
		Reason:   "unclear",
		Summary:  "rewrote " + change.File + " in " + opts.Project,
		Paths:    append([]string{filePath}, rewritten...),
		Replaced: replaced,
	}, nil
}

func applyMove(root *os.Root, opts ApplyOptions, change Change) (Applied, error) {
	sourceDir := layout.NotesDir(opts.Project)
	targetDir := layout.NotesDir(change.Target)

	if err := root.MkdirAll(targetDir, 0o750); err != nil {
		return Applied{}, domain.Error(err, "create target memory directory failed", slog.String("target", change.Target))
	}
	if err := root.Rename(path.Join(sourceDir, change.File), path.Join(targetDir, change.File)); err != nil {
		return Applied{}, domain.Error(err, "move memory entry failed", slog.String("target", change.Target))
	}
	topicPaths, err := repathTopics(opts.WorkDir, path.Join(sourceDir, change.File), path.Join(targetDir, change.File))
	if err != nil {
		return Applied{}, err
	}

	return Applied{
		Kind:    changes.KindMoved,
		Reason:  "misfiled",
		Summary: "moved " + change.File + " from " + opts.Project + " to " + change.Target,
		Paths: append([]string{
			path.Join(sourceDir, change.File),
			path.Join(targetDir, change.File),
		}, topicPaths...),
	}, nil
}

func applyArchive(opts ApplyOptions, change Change) (Applied, error) {
	memoryDir := layout.NotesDir(opts.Project)
	sourcePath := path.Join(memoryDir, change.File)
	paths := []string{sourcePath, archive.Path(opts.Project, change.File)}

	record := archive.Record{Project: opts.Project, File: change.File, Reason: change.Reason, Detail: change.Ref, RunID: opts.RunID, At: opts.Now}
	moved, err := archive.Move(opts.WorkDir, record)
	if err != nil {
		return Applied{}, err
	}
	paths = append(paths, moved.Changed...)

	newPath := ""
	if change.Reason == archive.ReasonSuperseded {
		newPath = path.Join(memoryDir, change.Ref)
	}
	topicPaths, err := repathTopics(opts.WorkDir, sourcePath, newPath)
	if err != nil {
		return Applied{}, err
	}
	paths = append(paths, topicPaths...)

	summary := "archived " + change.File + " in " + opts.Project + ": " + string(change.Reason)
	if change.Ref != "" {
		summary += " (" + change.Ref + ")"
	}
	return Applied{Kind: changes.KindArchived, Reason: string(change.Reason), Summary: summary, Paths: paths, Replaced: []storelinks.Replacement{moved.Replacement}}, nil
}
