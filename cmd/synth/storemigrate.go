package main

import (
	"context"
	"log/slog"

	"claude-memory-sync/internal/gitserver"
	"claude-memory-sync/internal/machinestore"
	"claude-memory-sync/internal/storemigrate"
)

func migrateStore(ctx context.Context, cfg config, converter machinestore.Converter) error {
	exists, err := gitserver.RepoExists(gitserver.CanonicalDir(cfg.reposDir))
	if err != nil {
		return err
	}
	if !exists {
		return nil
	}

	result, err := storemigrate.Apply(ctx, storemigrate.Options{
		ReposDir:  cfg.reposDir,
		WorkDir:   cfg.workDir,
		LockPath:  cfg.lock,
		Converter: converter,
	})
	if err != nil {
		return err
	}

	if result.Migrated {
		slog.InfoContext(ctx, "store migrated to the tool-neutral layout",
			slog.String("commit", result.Commit),
			slog.Int("moved", result.Moved),
			slog.Int("dropped", len(result.Dropped)),
			slog.Int("unplaced", len(result.Unplaced)),
			slog.Any("markers", result.Markers))
		return nil
	}
	if len(result.Unplaced) > 0 {
		slog.WarnContext(ctx, "store has legacy files that no tool adapter places", slog.Int("unplaced", len(result.Unplaced)))
	}
	return nil
}
