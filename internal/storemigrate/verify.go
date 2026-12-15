package storemigrate

import (
	"bytes"
	"log/slog"
	"maps"
	"slices"
	"strings"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/machinelayout"
	"claude-memory-sync/internal/machinestore"
	"claude-memory-sync/internal/tooladapter"
)

const maxReportedPaths = 10

func verifyRoundTrip(files map[string][]byte, plan Plan, converter machinestore.Converter) error {
	oldView := oldMachineView(files, plan)
	entries := make([]tooladapter.Entry, 0, len(plan.Moves))
	for _, move := range plan.Moves {
		entries = append(entries, tooladapter.Entry{Path: move.To, Content: move.Content})
	}
	rendered := converter.StoreEntriesToMachineFiles(entries)
	if len(rendered.Skipped) > 0 {
		skipped := make([]string, 0, len(rendered.Skipped))
		for _, item := range rendered.Skipped {
			skipped = append(skipped, item.Path)
		}
		return domain.Error(ErrRoundTripMismatch, "render migrated store skipped paths", reportedPaths(skipped))
	}
	newView := map[string][]byte{}
	for _, file := range rendered.Files {
		newView[file.Path] = file.Content
	}
	for _, entry := range entries {
		place := layout.Classify(entry.Path)
		if place.Kind == layout.KindNote {
			delete(newView, machinelayout.NotesIndex(place.Project))
		}
	}
	differing := differingPaths(oldView, newView)
	if len(differing) > 0 {
		return domain.Error(ErrRoundTripMismatch, "migrated store renders differently", reportedPaths(differing))
	}
	return nil
}

func oldMachineView(files map[string][]byte, plan Plan) map[string][]byte {
	left := slices.Concat(plan.Dropped, plan.Unplaced)
	view := map[string][]byte{}
	for p, content := range files {
		if !isLegacy(p) || strings.HasPrefix(p, archiveDirName+pathSeparator) || slices.Contains(left, p) {
			continue
		}
		view[p] = content
	}
	return view
}

func differingPaths(a, b map[string][]byte) []string {
	var differing []string
	for _, p := range slices.Sorted(maps.Keys(a)) {
		other, found := b[p]
		if !found || !bytes.Equal(a[p], other) {
			differing = append(differing, p)
		}
	}
	for _, p := range slices.Sorted(maps.Keys(b)) {
		if _, found := a[p]; !found {
			differing = append(differing, p)
		}
	}
	slices.Sort(differing)
	return differing
}

func reportedPaths(paths []string) slog.Attr {
	return slog.String("paths", strings.Join(paths[:min(len(paths), maxReportedPaths)], ","))
}
