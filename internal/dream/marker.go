package dream

import (
	"context"
	"path/filepath"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitutil"
)

const (
	markerRef      = "refs/dream/last-processed"
	factsMarkerRef = "refs/dream/facts-processed"
	rulesMarkerRef = "refs/dream/rules-processed"
)

func MarkerRefs() []string {
	return []string{markerRef, factsMarkerRef, rulesMarkerRef}
}

func Marker(ctx context.Context, reposDir string) (string, error) {
	return readMarker(ctx, reposDir, markerRef)
}

func AdvanceMarker(ctx context.Context, reposDir, to string) error {
	return writeMarker(ctx, reposDir, markerRef, to)
}

func FactsMarker(ctx context.Context, reposDir string) (string, error) {
	return readMarker(ctx, reposDir, factsMarkerRef)
}

func AdvanceFactsMarker(ctx context.Context, reposDir, to string) error {
	return writeMarker(ctx, reposDir, factsMarkerRef, to)
}

func RulesMarker(ctx context.Context, reposDir string) (string, error) {
	return readMarker(ctx, reposDir, rulesMarkerRef)
}

func AdvanceRulesMarker(ctx context.Context, reposDir, to string) error {
	return writeMarker(ctx, reposDir, rulesMarkerRef, to)
}

func readMarker(ctx context.Context, reposDir, ref string) (string, error) {
	repoDir := filepath.Join(reposDir, "canonical.git")

	sha, err := gitutil.RunOutput(ctx, repoDir, "for-each-ref", "--format=%(objectname)", ref)
	if err != nil {
		return "", domain.Error(err, "read dream marker ref failed")
	}
	return sha, nil
}

func writeMarker(ctx context.Context, reposDir, ref, to string) error {
	repoDir := filepath.Join(reposDir, "canonical.git")

	if err := gitutil.Run(ctx, repoDir, "update-ref", ref, to); err != nil {
		return domain.Error(err, "update dream marker ref failed")
	}
	return nil
}
