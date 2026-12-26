package atomicfile

import (
	"log/slog"
	"os"
	"path/filepath"

	"claude-memory-sync/internal/domain"
)

const (
	TempSuffix = ".tmp"

	dirMode  = 0o750
	fileMode = 0o600
)

func Write(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), dirMode); err != nil {
		return domain.Error(err, "create state directory failed", slog.String("path", path))
	}
	tmp := path + TempSuffix
	if err := os.WriteFile(tmp, data, fileMode); err != nil {
		return domain.Error(err, "write state file failed", slog.String("path", tmp))
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return domain.Error(err, "replace state file failed", slog.String("path", path))
	}
	return nil
}
