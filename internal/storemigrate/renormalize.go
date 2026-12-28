package storemigrate

import (
	"bytes"
	"context"
	"log/slog"
	"maps"
	"os"
	"slices"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/frontmatter"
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
	Lossy     []string `json:"lossy"`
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
	result := RenormalizeResult{Rewritten: []string{}, Unstable: []string{}, Lossy: []string{}}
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

	rewrites, unstable, lossy := planRewrites(opts.Converter, files)
	result.Unstable = unstable
	result.Lossy = lossy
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

func planRewrites(converter machinestore.Converter, files map[string][]byte) (map[string][]byte, []string, []string) {
	rewrites := map[string][]byte{}
	unstable := []string{}
	lossy := []string{}
	for _, p := range slices.Sorted(maps.Keys(files)) {
		entry := tooladapter.Entry{Path: p, Content: files[p]}
		converted, ok := converter.Normalize(entry)
		if !ok || bytes.Equal(converted.Content, files[p]) {
			continue
		}
		again, ok := converter.Normalize(converted)
		if !ok || !bytes.Equal(again.Content, converted.Content) {
			unstable = append(unstable, p)
			continue
		}
		sameMachineFiles := slices.EqualFunc(
			converter.StoreEntriesToMachineFiles([]tooladapter.Entry{entry}).Files,
			converter.StoreEntriesToMachineFiles([]tooladapter.Entry{converted}).Files,
			func(a, b tooladapter.File) bool { return a.Path == b.Path && bytes.Equal(a.Content, b.Content) },
		)
		moved := sameMachineFiles && frontmatter.ExtendsBesides(files[p], converted.Content, string(synclist.KindClaude))
		if !moved && !frontmatter.Extends(files[p], converted.Content) {
			lossy = append(lossy, p)
			continue
		}
		rewrites[p] = converted.Content
	}
	return rewrites, unstable, lossy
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
