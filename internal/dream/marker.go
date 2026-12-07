package dream

import (
	"context"
	"path/filepath"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitutil"
)

const markerRef = "refs/dream/last-processed"

func Marker(ctx context.Context, reposDir string) (string, error) {
	repoDir := filepath.Join(reposDir, "canonical.git")

	sha, err := gitutil.RunOutput(ctx, repoDir, "for-each-ref", "--format=%(objectname)", markerRef)
	if err != nil {
		return "", domain.Error(err, "read dream marker ref failed")
	}
	return sha, nil
}

func AdvanceMarker(ctx context.Context, reposDir, to string) error {
	repoDir := filepath.Join(reposDir, "canonical.git")

	if err := gitutil.Run(ctx, repoDir, "update-ref", markerRef, to); err != nil {
		return domain.Error(err, "update dream marker ref failed")
	}
	return nil
}
