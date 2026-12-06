package workrepo

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitutil"
)

func Revert(ctx context.Context, workDir, sha string) (string, error) {
	if _, err := gitutil.RunOutput(ctx, workDir, "rev-parse", "--verify", "--quiet", sha+"^{commit}"); err != nil {
		return "", domain.Error(domain.ErrNotFound, "commit to revert not found", slog.String("sha", sha))
	}

	if err := gitutil.Run(ctx, workDir, "revert", "--no-edit", sha); err != nil {
		conflict := domain.Error(domain.ErrConflict, "revert conflicts with later changes or is empty", slog.String("sha", sha))
		if _, statErr := os.Stat(filepath.Join(workDir, ".git", "REVERT_HEAD")); statErr != nil {
			return "", conflict
		}
		if abortErr := gitutil.Run(ctx, workDir, "revert", "--abort"); abortErr != nil {
			return "", domain.Error(abortErr, "abort failed revert failed", slog.String("sha", sha))
		}
		return "", conflict
	}

	head, err := gitutil.RunOutput(ctx, workDir, "rev-parse", "HEAD")
	if err != nil {
		return "", domain.Error(err, "resolve revert commit failed")
	}
	return head, nil
}
