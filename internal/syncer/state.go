package syncer

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/manifest"
)

const (
	canonicalBaseFile = "canonical.json"
	foreignPathsFile  = "foreign-paths.json"
)

func loadManifest(path string) (manifest.Manifest, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return manifest.Manifest{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read state %s: %w", path, err)
	}

	var m manifest.Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("unmarshal state %s: %w", path, err)
	}
	return m, nil
}

func saveManifest(path string, m manifest.Manifest) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return fmt.Errorf("create state dir: %w", err)
	}

	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal state: %w", err)
	}

	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("write state %s: %w", path, err)
	}
	return nil
}

func loadPathSet(path string) (map[string]bool, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return map[string]bool{}, nil
	}
	if err != nil {
		return nil, domain.Error(domain.ErrInternal, "read foreign paths", slog.String("path", path), slog.String("error", err.Error()))
	}

	var paths []string
	if err := json.Unmarshal(data, &paths); err != nil {
		return nil, domain.Error(domain.ErrInternal, "parse foreign paths", slog.String("path", path), slog.String("error", err.Error()))
	}

	set := make(map[string]bool, len(paths))
	for _, p := range paths {
		set[p] = true
	}
	return set, nil
}

func savePathSet(path string, set map[string]bool) error {
	paths := make([]string, 0, len(set))
	for p := range set {
		paths = append(paths, p)
	}
	slices.Sort(paths)

	data, err := json.Marshal(paths)
	if err != nil {
		return domain.Error(err, "marshal foreign paths", slog.String("path", path))
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return domain.Error(err, "create state dir", slog.String("path", path))
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return domain.Error(err, "write foreign paths", slog.String("path", path))
	}
	return nil
}
