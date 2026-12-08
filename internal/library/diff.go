package library

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitutil"
)

const (
	oldDirName = "old"
	newDirName = "new"
	dirMode    = 0o750
)

func (s Service) Diff(ctx context.Context, p, oldContent, newContent string) (string, error) {
	root, err := os.MkdirTemp("", "library-diff-")
	if err != nil {
		return "", domain.Error(err, "create diff directory failed")
	}
	defer os.RemoveAll(root)

	for dir, content := range map[string]string{oldDirName: oldContent, newDirName: newContent} {
		target := filepath.Join(root, dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(target), dirMode); err != nil {
			return "", domain.Error(err, "create diff directory failed", slog.String("path", p))
		}
		if err := os.WriteFile(target, []byte(content), fileMode); err != nil {
			return "", domain.Error(err, "write diff file failed", slog.String("path", p))
		}
	}

	out, err := gitutil.DiffDirs(ctx, root, oldDirName, newDirName)
	if err != nil {
		return "", domain.Error(err, "compute diff failed", slog.String("path", p))
	}
	return out, nil
}
