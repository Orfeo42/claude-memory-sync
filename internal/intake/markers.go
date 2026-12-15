package intake

import (
	"context"
	"path/filepath"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitutil"
)

const MarkerRef = "refs/intake/last-processed"

func AdvanceMarker(ctx context.Context, reposDir, client, to string) error {
	repoDir := filepath.Join(reposDir, "clients", client+".git")

	if err := gitutil.Run(ctx, repoDir, "update-ref", MarkerRef, to); err != nil {
		return domain.Error(err, "update marker ref failed")
	}
	return nil
}
