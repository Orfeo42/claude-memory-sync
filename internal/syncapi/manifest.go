package syncapi

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"claude-memory-sync/internal/gitserver"
	"claude-memory-sync/internal/intake"
	"claude-memory-sync/internal/machines"
	"claude-memory-sync/internal/syncwire"
)

func (h *Handler) manifest(ctx context.Context, machine machines.Machine) ([]byte, error) {
	version := revision(ctx, gitserver.CanonicalDir(h.reposRoot), mainRef)
	resp := syncwire.ManifestResponse{Version: version}
	if version != "" {
		rendered, err := h.render(ctx, version)
		if err != nil {
			return nil, err
		}
		derived, err := h.derivedFiles(ctx, machine, rendered)
		if err != nil {
			return nil, err
		}
		resp.Lists = rendered.lists
		resp.Files = withDerivedEntries(rendered.entries, derived)
	}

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

	held, err := intake.ReadHeld(ctx, dir)
	if err != nil {
		return nil, err
	}
	for _, file := range held {
		resp.Pending = append(resp.Pending, file.Path)
	}
	slices.Sort(resp.Pending)
	resp.Pending = slices.Compact(resp.Pending)

	return json.Marshal(resp.Normalize())
}
