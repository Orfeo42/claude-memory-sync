package syncapi

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"strings"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitserver"
	"claude-memory-sync/internal/storemigrate"
	"claude-memory-sync/internal/synclist"
	"claude-memory-sync/internal/syncwire"
	"claude-memory-sync/internal/tooladapter"
)

const maxRenderedCommits = 4

type renderError string

func (e renderError) Error() string {
	return string(e)
}

const (
	errSkippedEntries   renderError = "store entries have no machine file"
	ErrStoreNotMigrated renderError = "store is not migrated to the tool-neutral layout"
)

type renderedFile struct {
	content []byte
	sha256  string
}

type renderedCommit struct {
	commit  string
	lists   string
	entries []syncwire.Entry
	files   map[string]renderedFile
}

func (h *Handler) render(ctx context.Context, commit string) (renderedCommit, error) {
	h.mu.Lock()
	cached := slices.IndexFunc(h.rendered, func(r renderedCommit) bool { return r.commit == commit })
	if cached >= 0 {
		hit := h.rendered[cached]
		h.rendered = append(slices.Delete(h.rendered, cached, cached+1), hit)
		h.mu.Unlock()
		return hit, nil
	}
	h.mu.Unlock()

	computed, err := h.renderUncached(ctx, commit)
	if err != nil {
		return renderedCommit{}, err
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	h.rendered = slices.DeleteFunc(h.rendered, func(r renderedCommit) bool { return r.commit == commit })
	h.rendered = append(h.rendered, computed)
	if len(h.rendered) > maxRenderedCommits {
		h.rendered = h.rendered[len(h.rendered)-maxRenderedCommits:]
	}

	return computed, nil
}

func (h *Handler) renderUncached(ctx context.Context, commit string) (renderedCommit, error) {
	dir := gitserver.CanonicalDir(h.reposRoot)
	blobs, err := listTree(ctx, dir, commit)
	if err != nil {
		return renderedCommit{}, err
	}

	files, err := readFiles(ctx, dir, blobs)
	if err != nil {
		return renderedCommit{}, err
	}

	if err := h.rejectUnmigrated(commit, files); err != nil {
		return renderedCommit{}, err
	}

	rendered := renderedCommit{commit: commit}
	storeEntries := make([]tooladapter.Entry, 0, len(files))
	for path, content := range files {
		if !strings.Contains(path, "/") {
			if path == synclist.FileName {
				rendered.lists = string(content)
			}
			continue
		}

		storeEntries = append(storeEntries, tooladapter.Entry{Path: path, Content: content})
	}

	converted := h.converter.StoreEntriesToMachineFiles(storeEntries)
	if len(converted.Skipped) > 0 {
		skippedPaths := make([]string, 0, len(converted.Skipped))
		for _, skipped := range converted.Skipped {
			skippedPaths = append(skippedPaths, skipped.Path)
		}
		domain.LogWarn(ctx, "store entries skipped in machine view", errSkippedEntries,
			slog.String("commit", commit), slog.Int("count", len(skippedPaths)), slog.Any("paths", skippedPaths))
	}

	rendered.entries = make([]syncwire.Entry, 0, len(converted.Files))
	rendered.files = make(map[string]renderedFile, len(converted.Files))
	for _, file := range converted.Files {
		entry := entryOf(file)
		rendered.entries = append(rendered.entries, entry)
		rendered.files[file.Path] = renderedFile{content: file.Content, sha256: entry.SHA256}
	}

	return rendered, nil
}

func entryOf(file tooladapter.File) syncwire.Entry {
	return syncwire.Entry{Path: file.Path, SHA256: syncwire.Sum(file.Content), Size: int64(len(file.Content))}
}

func (h *Handler) rejectUnmigrated(commit string, files map[string][]byte) error {
	if !storemigrate.NeedsMigration(slices.Collect(maps.Keys(files))) {
		return nil
	}

	plan, err := storemigrate.PlanTree(files, h.converter)
	if err != nil {
		return domain.WrapError(err, slog.String("commit", commit))
	}
	if plan.Pending() {
		return domain.Error(errors.Join(domain.ErrUnavailable, ErrStoreNotMigrated), "store not migrated", slog.String("commit", commit))
	}

	return nil
}

func readFiles(ctx context.Context, dir string, blobs map[string]string) (map[string][]byte, error) {
	files := make(map[string][]byte, len(blobs))
	for path, blob := range blobs {
		content, err := readBlob(ctx, dir, blob)
		if err != nil {
			return nil, err
		}
		files[path] = content
	}

	return files, nil
}
