package syncer

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/manifest"
)

const (
	canonicalBaseFile = "canonical.json"
	sentPathsFile     = "sent.json"
	pushDigestFile    = "push-digest"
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

func loadSentFiles(path string) (map[string]string, bool, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return map[string]string{}, false, nil
	}
	if err != nil {
		return nil, false, domain.Error(domain.ErrInternal, "read sent files", slog.String("path", path), slog.String("error", err.Error()))
	}

	var files map[string]string
	if err := json.Unmarshal(data, &files); err == nil {
		return files, true, nil
	}
	var legacy []string
	if err := json.Unmarshal(data, &legacy); err != nil {
		return nil, false, domain.Error(domain.ErrInternal, "parse sent files", slog.String("path", path), slog.String("error", err.Error()))
	}
	files = make(map[string]string, len(legacy))
	for _, p := range legacy {
		files[p] = ""
	}
	return files, true, nil
}

func writeStateFile(dir, name string, data []byte) error {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return domain.Error(err, "create state dir", slog.String("path", dir))
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return domain.Error(err, "open state dir", slog.String("path", dir))
	}
	defer root.Close()
	if err := root.WriteFile(name, data, 0o600); err != nil {
		return domain.Error(err, "write state file", slog.String("path", filepath.Join(dir, name)))
	}
	return nil
}

func saveSentFiles(path string, files map[string]string) error {
	data, err := json.Marshal(files)
	if err != nil {
		return domain.Error(err, "marshal sent files", slog.String("path", path))
	}
	return writeStateFile(filepath.Dir(path), filepath.Base(path), data)
}
