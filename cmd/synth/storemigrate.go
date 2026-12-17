package main

import (
	"context"
	"log/slog"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitserver"
	"claude-memory-sync/internal/machinestore"
	"claude-memory-sync/internal/pipeline/client"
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

	opts := storemigrate.Options{
		ReposDir:  cfg.reposDir,
		WorkDir:   cfg.workDir,
		LockPath:  cfg.lock,
		Converter: converter,
	}
	result, err := storemigrate.Apply(ctx, opts)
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
	} else if len(result.Unplaced) > 0 {
		slog.WarnContext(ctx, "store has legacy files that no tool adapter places", slog.Int("unplaced", len(result.Unplaced)))
	}

	renormalized, err := storemigrate.Renormalize(ctx, opts)
	if err != nil {
		domain.LogWarn(ctx, "store renormalize skipped", err)
		return nil
	}
	if len(renormalized.Rewritten) > 0 {
		slog.InfoContext(ctx, "store renormalized through tool adapters",
			slog.String("commit", renormalized.Commit),
			slog.Int("rewritten", len(renormalized.Rewritten)))
	}
	if len(renormalized.Unstable) > 0 {
		slog.WarnContext(ctx, "store entries do not round-trip through their adapter", slog.Int("unstable", len(renormalized.Unstable)))
	}
	if len(renormalized.Lossy) > 0 {
		slog.WarnContext(ctx, "store entries would lose information through their adapter", slog.Int("lossy", len(renormalized.Lossy)))
	}
	return nil
}

func migratePipelineState(ctx context.Context, cfg config, converter machinestore.Converter, pipe *client.Client) error {
	if err := migrateProposals(ctx, cfg, converter, pipe); err != nil {
		return err
	}
	return resetPromptOverrides(ctx, pipe)
}

func migrateProposals(ctx context.Context, cfg config, converter machinestore.Converter, proposals storemigrate.ProposalStore) error {
	exists, err := gitserver.RepoExists(gitserver.CanonicalDir(cfg.reposDir))
	if err != nil {
		return err
	}
	if !exists {
		return nil
	}

	result, err := storemigrate.MigrateProposals(ctx, proposals, storemigrate.ProposalOptions{ReposDir: cfg.reposDir, Converter: converter})
	if err != nil {
		return err
	}
	if len(result.Converted) > 0 || len(result.Expired) > 0 {
		slog.InfoContext(ctx, "proposals moved to the tool-neutral layout",
			slog.Any("converted", result.Converted),
			slog.Any("expired", result.Expired))
	}
	return nil
}

func resetPromptOverrides(ctx context.Context, prompts storemigrate.PromptSettings) error {
	reset, err := storemigrate.ResetUnchangedPromptOverrides(ctx, prompts)
	if err != nil {
		return err
	}
	if len(reset) > 0 {
		slog.InfoContext(ctx, "prompt overrides equal to the old defaults removed", slog.Any("prompts", reset))
	}
	return nil
}
