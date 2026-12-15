package syncapi

import (
	"context"
	"encoding/json"
	"sort"
	"strings"

	"claude-memory-sync/internal/gitserver"
	"claude-memory-sync/internal/intake"
	"claude-memory-sync/internal/machines"
	"claude-memory-sync/internal/synclist"
	"claude-memory-sync/internal/syncwire"
)

type canonicalSnapshot struct {
	version string
	lists   string
	files   []syncwire.Entry
}

func (h *Handler) canonicalSnapshot(ctx context.Context) (canonicalSnapshot, error) {
	dir := gitserver.CanonicalDir(h.reposRoot)
	version := revision(ctx, dir, mainRef)
	if version == "" {
		return canonicalSnapshot{}, nil
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	if h.snapshot.version == version {
		return h.snapshot, nil
	}

	blobs, err := listTree(ctx, dir, version)
	if err != nil {
		return canonicalSnapshot{}, err
	}

	snapshot := canonicalSnapshot{version: version, files: make([]syncwire.Entry, 0, len(blobs))}
	for path, blob := range blobs {
		content, err := readBlob(ctx, dir, blob)
		if err != nil {
			return canonicalSnapshot{}, err
		}

		if !strings.Contains(path, "/") {
			if path == synclist.FileName {
				snapshot.lists = string(content)
			}
			continue
		}

		snapshot.files = append(snapshot.files, syncwire.Entry{Path: path, SHA256: syncwire.Sum(content), Size: int64(len(content))})
	}
	sort.Slice(snapshot.files, func(i, j int) bool { return snapshot.files[i].Path < snapshot.files[j].Path })

	h.snapshot = snapshot

	return snapshot, nil
}

func (h *Handler) manifest(ctx context.Context, machine machines.Machine) ([]byte, error) {
	snapshot, err := h.canonicalSnapshot(ctx)
	if err != nil {
		return nil, err
	}

	resp := syncwire.ManifestResponse{Version: snapshot.version, Lists: snapshot.lists, Files: snapshot.files}

	dir := gitserver.ClientDir(h.reposRoot, machine.Name)
	marker := revision(ctx, dir, intake.MarkerRef)
	if marker != "" {
		resp.Processed = true
		changed, err := changedPaths(ctx, dir, marker, revision(ctx, dir, mainRef))
		if err != nil {
			return nil, err
		}
		for _, path := range changed {
			if strings.Contains(path, "/") {
				resp.Pending = append(resp.Pending, path)
			}
		}
	}

	return json.Marshal(resp.Normalize())
}
