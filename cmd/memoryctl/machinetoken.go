package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/machines"
)

func cmdMachineToken(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("machine-token", flag.ExitOnError)
	machinesFile := fs.String("machines-file", "", "machines registry file")
	name := fs.String("name", "", "machine name")
	if err := fs.Parse(args); err != nil {
		return domain.Error(err, "parse machine-token flags failed")
	}
	if *machinesFile == "" {
		return domain.Error(domain.ErrValidation, "machines-file flag is required")
	}
	if *name == "" {
		return domain.Error(domain.ErrValidation, "name flag is required")
	}

	issued, err := machines.Store{Path: *machinesFile}.Issue(ctx, *name, time.Now())
	if err != nil {
		return err
	}

	if _, err := fmt.Fprintln(os.Stdout, issued.Token); err != nil {
		return domain.Error(err, "write token failed")
	}
	return nil
}
