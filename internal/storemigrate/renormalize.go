package storemigrate

import (
	"bytes"
	"context"
	"log/slog"
	"maps"
	"os"
	"slices"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitserver"
	"claude-memory-sync/internal/gitutil"
	"claude-memory-sync/internal/machinestore"
	"claude-memory-sync/internal/synclist"
	"claude-memory-sync/internal/tooladapter"
	"claude-memory-sync/internal/workrepo"
)

const renormalizeMessage = "store: renormalize through tool adapters"

type RenormalizeResult struct {
	Commit    string   `json:"commit"`
	Rewritten []string `json:"rewritten"`
	Unstable  []string `json:"unstable"`
}

func Renormalize(ctx context.Context, opts Options) (RenormalizeResult, error) {
	var result RenormalizeResult
	err := gitutil.WithFileLock(opts.LockPath, func() error {
		var err error
		result, err = renormalize(ctx, opts)
		return err
	})
	return result, err
}

func renormalize(ctx context.Context, opts Options) (RenormalizeResult, error) {
	result := RenormalizeResult{Rewritten: []string{}, Unstable: []string{}}
	canonical := gitserver.CanonicalDir(opts.ReposDir)
	main, err := readRef(ctx, canonical, mainRef)
	if err != nil {
		return result, err
	}
	if main == "" {
		return result, nil
	}
	files, err := readTree(ctx, canonical, main)
	if err != nil {
		return result, err
	}
	if NeedsMigration(slices.Collect(maps.Keys(files))) {
		return result, nil
	}

	rewrites, unstable := planRewrites(opts.Converter, files)
	result.Unstable = unstable
	if len(rewrites) == 0 {
		return result, nil
	}

	if err := requireWorkAtMain(ctx, opts, main); err != nil {
		return result, err
	}
	if err := writeRewrites(opts.WorkDir, rewrites); err != nil {
		return result, err
	}
	commit, err := workrepo.CommitPaths(ctx, opts.WorkDir, renormalizeMessage, []string{commitAllPathspec})
	if err != nil {
		return result, err
	}
	if err := workrepo.PushMain(ctx, opts.WorkDir); err != nil {
		return result, err
	}
	result.Rewritten = slices.Sorted(maps.Keys(rewrites))
	result.Commit = commit
	return result, nil
}

func planRewrites(converter machinestore.Converter, files map[string][]byte) (map[string][]byte, []string) {
	rewrites := map[string][]byte{}
	unstable := []string{}
	for _, p := range slices.Sorted(maps.Keys(files)) {
		converted, ok := convertedEntry(converter, tooladapter.Entry{Path: p, Content: files[p]})
		if !ok || bytes.Equal(converted.Content, files[p]) {
			continue
		}
		again, ok := convertedEntry(converter, converted)
		if !ok || !bytes.Equal(again.Content, converted.Content) {
			unstable = append(unstable, p)
			continue
		}
		rewrites[p] = converted.Content
	}
	return rewrites, unstable
}

func convertedEntry(converter machinestore.Converter, entry tooladapter.Entry) (tooladapter.Entry, bool) {
	rendered := converter.StoreEntriesToMachineFiles([]tooladapter.Entry{entry})
	if len(rendered.Skipped) > 0 {
		return tooladapter.Entry{}, false
	}
	for _, file := range rendered.Files {
		entries, err := converter.MachineFileToStoreEntries(synclist.DefaultClient(), file.Path, file.Content)
		if err != nil {
			continue
		}
		for _, converted := range entries {
			if converted.Path == entry.Path {
				return converted, true
			}
		}
	}
	return tooladapter.Entry{}, false
}

func writeRewrites(workDir string, rewrites map[string][]byte) error {
	root, err := os.OpenRoot(workDir)
	if err != nil {
		return domain.Error(err, "open work tree failed")
	}
	defer root.Close()

	for p, content := range rewrites {
		if err := root.WriteFile(p, content, writeFileMode); err != nil {
			return domain.Error(err, "write store file failed", slog.String("path", p))
		}
	}
	return nil
}
