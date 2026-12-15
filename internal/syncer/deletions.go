package syncer

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	"claude-memory-sync/internal/deletions"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/manifest"
)

const deletionRetention = 90 * 24 * time.Hour

type sentList struct {
	known bool
	paths map[string]bool
}

func loadSentList(path string) (sentList, error) {
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return sentList{}, nil
	}
	paths, err := loadPathSet(path)
	if err != nil {
		return sentList{}, err
	}
	return sentList{known: true, paths: paths}, nil
}

func (r rootSet) pathCountPerRoot(paths []string) map[string]int {
	counts := map[string]int{}
	for _, path := range paths {
		if t, err := r.target(path); err == nil {
			counts[t.root]++
		}
	}
	return counts
}

func (r rootSet) unavailableRoots(ctx context.Context, current manifest.Manifest, sent sentList) map[string]bool {
	currentPerRoot := r.pathCountPerRoot(slices.Collect(maps.Keys(current.Map())))
	sentPerRoot := r.pathCountPerRoot(slices.Collect(maps.Keys(sent.paths)))
	unavailable := map[string]bool{}
	for _, name := range r.client.RootNames() {
		_, statErr := os.Lstat(r.paths[name])
		if errors.Is(statErr, fs.ErrNotExist) || (currentPerRoot[name] == 0 && sentPerRoot[name] > 0) {
			unavailable[name] = true
			slog.WarnContext(ctx, "sync root unavailable, deletions not recorded", slog.String("root", name))
		}
	}
	return unavailable
}

func (r rootSet) planDeletions(ctx context.Context, current manifest.Manifest, sent sentList) ([]string, map[string]bool) {
	nextSent := make(map[string]bool, len(current))
	for _, entry := range current {
		nextSent[entry.Path] = true
	}
	if !sent.known {
		return nil, nextSent
	}

	unavailable := r.unavailableRoots(ctx, current, sent)
	recorded := []string{}
	for _, path := range slices.Sorted(maps.Keys(sent.paths)) {
		if nextSent[path] {
			continue
		}
		t, err := r.target(path)
		if err != nil || !r.client.Roots[t.root].Send.Match(t.rel) {
			continue
		}
		if unavailable[t.root] {
			nextSent[path] = true
			continue
		}
		recorded = append(recorded, path)
	}
	return recorded, nextSent
}

func stageDeletions(ctx context.Context, dir string, current manifest.Manifest, recorded []string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return domain.Error(err, "open staging root", slog.String("path", dir))
	}
	defer root.Close()

	data, err := root.ReadFile(deletions.FileName)
	existed := err == nil
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return domain.Error(err, "read staging deletions file", slog.String("path", dir))
	}
	existing, err := deletions.Parse(data)
	if err != nil {
		return domain.Error(domain.ErrInternal, "parse staging deletions file", slog.String("path", filepath.Join(dir, deletions.FileName)), slog.String("error", err.Error()))
	}

	now := time.Now().UTC()
	updated := existing.Without(slices.Collect(maps.Keys(current.Map()))).Add(recorded, now).Prune(now.Add(-deletionRetention))
	if !existed && len(updated.Deleted) == 0 {
		return nil
	}
	content, err := updated.Marshal()
	if err != nil {
		return err
	}
	if err := root.WriteFile(deletions.FileName, content, 0o600); err != nil {
		return domain.Error(err, "write staging deletions file", slog.String("path", dir))
	}
	if len(recorded) > 0 {
		slog.InfoContext(ctx, "recorded deletions", slog.Int("paths", len(recorded)))
	}
	return nil
}
