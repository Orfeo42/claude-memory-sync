package main

import (
	"context"
	"encoding/json"
	"flag"
	"os"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/machinestore"
	"claude-memory-sync/internal/storemigrate"
	"claude-memory-sync/internal/tooladapter/supported"
)

func cmdStoreMigrate(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("store-migrate", flag.ExitOnError)
	reposDir := fs.String("repos-dir", "", "repos directory")
	workDir := fs.String("work-dir", "", "work directory")
	lock := fs.String("lock", "", "canonical lock file path")
	dryRun := fs.Bool("dry-run", false, "plan the migration without writing")
	apply := fs.Bool("apply", false, "migrate the store")
	revert := fs.Bool("revert", false, "undo the migration")
	if err := fs.Parse(args); err != nil {
		return domain.Error(err, "parse store-migrate flags failed")
	}
	if *lock == "" {
		return domain.Error(domain.ErrValidation, "lock flag is required")
	}
	modes := 0
	for _, selected := range []bool{*dryRun, *apply, *revert} {
		if selected {
			modes++
		}
	}
	if modes != 1 {
		return domain.Error(domain.ErrValidation, "exactly one of dry-run, apply, revert is required")
	}

	opts := storemigrate.Options{
		ReposDir:  *reposDir,
		WorkDir:   *workDir,
		LockPath:  *lock,
		Converter: machinestore.New(supported.Registry()),
		DryRun:    *dryRun,
	}
	var result storemigrate.Result
	if *revert {
		if err := storemigrate.Revert(ctx, opts); err != nil {
			return err
		}
	} else {
		var err error
		result, err = storemigrate.Apply(ctx, opts)
		if err != nil {
			return err
		}
	}

	if err := json.NewEncoder(os.Stdout).Encode(result.Normalize()); err != nil {
		return domain.Error(err, "encode store-migrate result failed")
	}
	return nil
}
