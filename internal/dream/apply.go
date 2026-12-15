package dream

import (
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"claude-memory-sync/internal/archive"
	"claude-memory-sync/internal/changes"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/frontmatter"
	"claude-memory-sync/internal/guardrails"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/topics"
)

type ApplyOptions struct {
	WorkDir string
	Project string
	RunID   string
	Now     time.Time
}

type Applied struct {
	Kind    changes.Kind `json:"kind"`
	Reason  string       `json:"reason"`
	Summary string       `json:"summary"`
	Paths   []string     `json:"paths"`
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
		applied, err = applyArchive(root, opts, change)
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

func slugsOf(content []byte, file string) []string {
	slugs := []string{strings.TrimSuffix(file, ".md")}
	doc, err := frontmatter.Parse(content)
	if err == nil && doc.Name != "" {
		slugs = append(slugs, doc.Name)
	}
	return slugs
}

func slugOf(content []byte, file string) string {
	doc, err := frontmatter.Parse(content)
	if err == nil && doc.Name != "" {
		return doc.Name
	}
	return strings.TrimSuffix(file, ".md")
}

func rewriteLinks(root *os.Root, memoryDir string, skip []string, olds []string, newSlug string) ([]string, error) {
	replacer := linkReplacer(olds, newSlug)
	if replacer == nil {
		return nil, nil
	}

	dirEntries, err := fs.ReadDir(root.FS(), memoryDir)
	if err != nil {
		return nil, domain.Error(err, "read memory directory failed")
	}

	var rewritten []string
	for _, dirEntry := range dirEntries {
		if !isMemoryEntry(dirEntry) || slices.Contains(skip, dirEntry.Name()) {
			continue
		}
		entryPath := path.Join(memoryDir, dirEntry.Name())
		changed, err := rewriteEntry(root, entryPath, replacer)
		if err != nil {
			return nil, err
		}
		if changed {
			rewritten = append(rewritten, entryPath)
		}
	}
	return rewritten, nil
}

func linkReplacer(olds []string, newSlug string) *strings.Replacer {
	var pairs []string
	for _, old := range olds {
		if old != newSlug {
			pairs = append(pairs, "[["+old+"]]", "[["+newSlug+"]]")
		}
	}
	if len(pairs) == 0 {
		return nil
	}
	return strings.NewReplacer(pairs...)
}

func rewriteEntry(root *os.Root, entryPath string, replacer *strings.Replacer) (bool, error) {
	content, err := root.ReadFile(entryPath)
	if err != nil {
		return false, domain.Error(err, "read memory entry failed")
	}
	updated := replacer.Replace(string(content))
	if updated == string(content) {
		return false, nil
	}
	if err := root.WriteFile(entryPath, []byte(updated), 0o600); err != nil {
		return false, domain.Error(err, "write memory entry failed")
	}
	return true, nil
}

func repathTopics(workDir, oldPath, newPath string) ([]string, error) {
	changed, err := topics.Repath(workDir, oldPath, newPath)
	if err != nil {
		return nil, domain.WrapError(err, slog.String("old_path", oldPath), slog.String("new_path", newPath))
	}
	return changed, nil
}

func writeIndexStub(workDir, project string) error {
	if err := guardrails.WriteIndexStub(filepath.Join(workDir, filepath.FromSlash(layout.NotesDir(project)))); err != nil {
		return domain.Error(err, "write memory index stub failed", slog.String("project", project))
	}
	return nil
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
		olds = append(olds, slugsOf(content, name)...)
	}

	if err := root.WriteFile(keepPath, change.Content, 0o600); err != nil {
		return Applied{}, domain.Error(err, "write merged entry failed")
	}
	paths := []string{keepPath, path.Join(memoryDir, layout.NotesIndexName())}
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

	rewritten, err := rewriteLinks(root, memoryDir, append([]string{change.File}, change.From...), olds, slugOf(change.Content, change.File))
	if err != nil {
		return Applied{}, err
	}
	if err := writeIndexStub(opts.WorkDir, opts.Project); err != nil {
		return Applied{}, err
	}

	return Applied{
		Kind:    changes.KindMerged,
		Reason:  string(archive.ReasonDuplicate),
		Summary: "merged " + strings.Join(change.From, ", ") + " into " + change.File + " in " + opts.Project,
		Paths:   append(paths, rewritten...),
	}, nil
}

func applyMergeInto(root *os.Root, opts ApplyOptions, change Change) (Applied, error) {
	sourceDir := layout.NotesDir(opts.Project)
	targetDir := layout.NotesDir(change.Target)

	if err := root.WriteFile(path.Join(targetDir, change.File), change.Content, 0o600); err != nil {
		return Applied{}, domain.Error(err, "write merged entry failed", slog.String("target", change.Target))
	}
	if err := root.Remove(path.Join(sourceDir, change.File)); err != nil {
		return Applied{}, domain.Error(err, "remove merged entry failed", slog.String("target", change.Target))
	}
	if err := writeIndexStub(opts.WorkDir, opts.Project); err != nil {
		return Applied{}, err
	}
	if err := writeIndexStub(opts.WorkDir, change.Target); err != nil {
		return Applied{}, err
	}
	topicPaths, err := repathTopics(opts.WorkDir, path.Join(sourceDir, change.File), path.Join(targetDir, change.File))
	if err != nil {
		return Applied{}, err
	}

	return Applied{
		Kind:    changes.KindMerged,
		Reason:  string(archive.ReasonDuplicate),
		Summary: "merged " + change.File + " from " + opts.Project + " into " + change.Target,
		Paths: append([]string{
			path.Join(sourceDir, change.File),
			path.Join(targetDir, change.File),
			path.Join(sourceDir, layout.NotesIndexName()),
			path.Join(targetDir, layout.NotesIndexName()),
		}, topicPaths...),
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

	rewritten, err := rewriteLinks(root, memoryDir, []string{change.File}, slugsOf(old, change.File), slugOf(change.Content, change.File))
	if err != nil {
		return Applied{}, err
	}
	if err := writeIndexStub(opts.WorkDir, opts.Project); err != nil {
		return Applied{}, err
	}

	return Applied{
		Kind:    changes.KindRewritten,
		Reason:  "unclear",
		Summary: "rewrote " + change.File + " in " + opts.Project,
		Paths:   append([]string{filePath, path.Join(memoryDir, layout.NotesIndexName())}, rewritten...),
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
	if err := writeIndexStub(opts.WorkDir, opts.Project); err != nil {
		return Applied{}, err
	}
	if err := writeIndexStub(opts.WorkDir, change.Target); err != nil {
		return Applied{}, err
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
			path.Join(sourceDir, layout.NotesIndexName()),
			path.Join(targetDir, layout.NotesIndexName()),
		}, topicPaths...),
	}, nil
}

func applyArchive(root *os.Root, opts ApplyOptions, change Change) (Applied, error) {
	memoryDir := layout.NotesDir(opts.Project)
	sourcePath := path.Join(memoryDir, change.File)
	paths := []string{sourcePath, archive.Path(opts.Project, change.File), path.Join(memoryDir, layout.NotesIndexName())}

	if change.Reason == archive.ReasonSuperseded {
		rewritten, err := rewriteSuperseded(root, memoryDir, change)
		if err != nil {
			return Applied{}, err
		}
		paths = append(paths, rewritten...)
	}

	record := archive.Record{Project: opts.Project, File: change.File, Reason: change.Reason, Detail: change.Ref, RunID: opts.RunID, At: opts.Now}
	if err := archive.Move(opts.WorkDir, record); err != nil {
		return Applied{}, err
	}
	if err := writeIndexStub(opts.WorkDir, opts.Project); err != nil {
		return Applied{}, err
	}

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
	return Applied{Kind: changes.KindArchived, Reason: string(change.Reason), Summary: summary, Paths: paths}, nil
}

func rewriteSuperseded(root *os.Root, memoryDir string, change Change) ([]string, error) {
	old, err := root.ReadFile(path.Join(memoryDir, change.File))
	if err != nil {
		return nil, domain.Error(err, "read memory entry failed")
	}
	replacement, err := root.ReadFile(path.Join(memoryDir, change.Ref))
	if err != nil {
		return nil, domain.Error(err, "read superseding entry failed", slog.String("ref", change.Ref))
	}
	return rewriteLinks(root, memoryDir, []string{change.File}, slugsOf(old, change.File), slugOf(replacement, change.Ref))
}
