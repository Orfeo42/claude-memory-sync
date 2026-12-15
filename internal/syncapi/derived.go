package syncapi

import (
	"context"
	"maps"
	"slices"
	"strings"

	"claude-memory-sync/internal/gitserver"
	"claude-memory-sync/internal/intake"
	"claude-memory-sync/internal/machines"
	"claude-memory-sync/internal/syncwire"
	"claude-memory-sync/internal/tooladapter"
)

func (h *Handler) derivedFiles(ctx context.Context, machine machines.Machine, rendered renderedCommit) ([]tooladapter.File, error) {
	dir := gitserver.ClientDir(h.reposRoot, machine.Name)
	head := revision(ctx, dir, mainRef)
	if head == "" {
		return nil, nil
	}

	blobs, err := listTree(ctx, dir, head)
	if err != nil {
		return nil, err
	}

	client, _ := intake.ReadClientLists(ctx, dir, head)
	paths := slices.Sorted(maps.Keys(blobs))
	derived := []tooladapter.File{}
	for _, path := range paths {
		file, ok := h.converter.DerivedMachineFile(client, path)
		_, rendersIt := rendered.files[path]
		if ok && !rendersIt {
			derived = append(derived, file)
		}
	}

	return derived, nil
}

func withDerivedEntries(entries []syncwire.Entry, derived []tooladapter.File) []syncwire.Entry {
	merged := slices.Clone(entries)
	for _, file := range derived {
		merged = append(merged, entryOf(file))
	}
	slices.SortFunc(merged, func(a, b syncwire.Entry) int {
		return strings.Compare(a.Path, b.Path)
	})

	return merged
}

func (h *Handler) servableFiles(ctx context.Context, machine machines.Machine, rendered renderedCommit) (map[string]renderedFile, error) {
	derived, err := h.derivedFiles(ctx, machine, rendered)
	if err != nil {
		return nil, err
	}

	servable := maps.Clone(rendered.files)
	for _, file := range derived {
		servable[file.Path] = renderedFile{content: file.Content, sha256: entryOf(file).SHA256}
	}

	return servable, nil
}
