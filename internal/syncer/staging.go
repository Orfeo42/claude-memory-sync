package syncer

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitutil"
	"claude-memory-sync/internal/manifest"
	"claude-memory-sync/internal/synclist"
	"claude-memory-sync/internal/usage"
)

func stagingDir(cfg Config) string {
	return filepath.Join(cfg.StateDir, "staging")
}

func ensureStagingRepo(ctx context.Context, cfg Config) error {
	dir := stagingDir(cfg)
	gitDir := filepath.Join(dir, ".git")

	_, err := os.Stat(gitDir)
	switch {
	case os.IsNotExist(err):
		if initErr := initStagingRepo(ctx, cfg, dir); initErr != nil {
			return initErr
		}
	case err != nil:
		return domain.Error(err, "stat staging git dir", slog.String("path", gitDir))
	default:
		if setErr := gitutil.Run(ctx, dir, "remote", "set-url", "origin", clientRemoteURL(cfg)); setErr != nil {
			return domain.Error(setErr, "set staging remote url", slog.String("path", dir))
		}
	}

	if err := gitutil.Run(ctx, dir, "config", "http.extraHeader", "Authorization: Bearer "+cfg.Token); err != nil {
		return domain.Error(err, "set staging auth header", slog.String("path", dir))
	}

	return adoptRemoteHistory(ctx, cfg, dir)
}

func adoptRemoteHistory(ctx context.Context, cfg Config, dir string) error {
	if refExists(ctx, dir, "origin/main") {
		return nil
	}

	if !remoteMainExists(ctx, dir) {
		return nil
	}

	if err := gitutil.Run(ctx, dir, "fetch", "origin", "main"); err != nil {
		return domain.Error(err, "fetch client history", slog.String("path", dir))
	}
	if err := gitutil.Run(ctx, dir, "reset", "--mixed", "origin/main"); err != nil {
		return domain.Error(err, "adopt client history", slog.String("path", dir))
	}

	return recordForeignPaths(ctx, cfg, dir)
}

func recordForeignPaths(ctx context.Context, cfg Config, dir string) error {
	missing, err := gitutil.RunInput(ctx, dir, nil, "ls-files", "-z", "--deleted")
	if err != nil {
		return domain.Error(err, "list missing adopted files", slog.String("path", dir))
	}
	if _, err := gitutil.RunInput(ctx, dir, missing, "checkout-index", "-z", "--stdin"); err != nil {
		return domain.Error(err, "materialize adopted client files", slog.String("path", dir))
	}

	tree, err := gitutil.RunInput(ctx, dir, nil, "ls-tree", "-r", "--name-only", "-z", "origin/main")
	if err != nil {
		return domain.Error(err, "list adopted client paths", slog.String("path", dir))
	}
	foreign := map[string]bool{}
	for _, p := range strings.Split(string(tree), "\x00") {
		if p != "" && !slices.Contains([]string{usage.FileName, synclist.FileName}, p) {
			foreign[p] = true
		}
	}
	if err := savePathSet(filepath.Join(cfg.StateDir, foreignPathsFile), foreign); err != nil {
		return err
	}
	slog.InfoContext(ctx, "adopted client history, keeping paths never seen locally", slog.Int("paths", len(foreign)))
	return nil
}

func initStagingRepo(ctx context.Context, cfg Config, dir string) error {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return domain.Error(err, "create staging dir", slog.String("path", dir))
	}
	if err := gitutil.Run(ctx, dir, "init", "-b", "main"); err != nil {
		return domain.Error(err, "init staging repo", slog.String("path", dir))
	}
	if err := gitutil.Run(ctx, dir, "config", "user.name", "memory-agent"); err != nil {
		return domain.Error(err, "set staging user name", slog.String("path", dir))
	}
	if err := gitutil.Run(ctx, dir, "config", "user.email", cfg.ClientID+"@memory-agent.local"); err != nil {
		return domain.Error(err, "set staging user email", slog.String("path", dir))
	}
	if err := gitutil.Run(ctx, dir, "remote", "add", "origin", clientRemoteURL(cfg)); err != nil {
		return domain.Error(err, "add staging remote", slog.String("path", dir))
	}
	return nil
}

func releaseForeignPaths(statePath string, send manifest.Manifest) (map[string]bool, error) {
	foreign, err := loadPathSet(statePath)
	if err != nil {
		return nil, err
	}
	dropped := false
	for _, entry := range send {
		if foreign[entry.Path] {
			delete(foreign, entry.Path)
			dropped = true
		}
	}
	if !dropped {
		return foreign, nil
	}
	return foreign, savePathSet(statePath, foreign)
}

func syncWorktree(dir string, local manifest.Manifest, localPaths map[string]string, foreign map[string]bool) error {
	if err := removeStaleStagingFiles(dir, local, foreign); err != nil {
		return err
	}
	return writeStagingFiles(dir, local, localPaths)
}

func removeStaleStagingFiles(dir string, local manifest.Manifest, foreign map[string]bool) error {
	localMap := local.Map()
	keep := map[string]bool{usage.FileName: true, synclist.FileName: true}
	maps.Copy(keep, foreign)

	root, err := os.OpenRoot(dir)
	if err != nil {
		return domain.Error(err, "open staging root", slog.String("path", dir))
	}
	defer root.Close()

	walkErr := fs.WalkDir(root.FS(), ".", func(relPath string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == ".git" && filepath.Dir(relPath) == "." {
			return fs.SkipDir
		}
		if d.IsDir() {
			return nil
		}

		if _, ok := localMap[relPath]; ok || keep[relPath] {
			return nil
		}
		return root.Remove(filepath.FromSlash(relPath))
	})
	if walkErr != nil {
		return domain.Error(walkErr, "remove stale staging files", slog.String("path", dir))
	}
	return nil
}

func writeStagingFiles(dir string, local manifest.Manifest, localPaths map[string]string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return domain.Error(err, "open staging root", slog.String("path", dir))
	}
	defer root.Close()

	for _, entry := range local {
		src := localPaths[entry.Path]
		relName := filepath.FromSlash(entry.Path)

		content, readErr := os.ReadFile(src)
		if readErr != nil {
			return domain.Error(readErr, "read local source file", slog.String("path", src))
		}

		if parent := filepath.Dir(relName); parent != "." {
			if mkErr := root.MkdirAll(parent, 0o750); mkErr != nil {
				return domain.Error(mkErr, "create staging parent dir", slog.String("path", parent))
			}
		}
		if writeErr := root.WriteFile(relName, content, 0o600); writeErr != nil {
			return domain.Error(writeErr, "write staging file", slog.String("path", relName))
		}
	}
	return nil
}

func commitAndPush(ctx context.Context, dir string) error {
	if err := gitutil.Run(ctx, dir, "add", "-A"); err != nil {
		return domain.Error(err, "stage staging changes", slog.String("path", dir))
	}

	hasStaged, err := gitutil.HasStagedChanges(ctx, dir)
	if err != nil {
		return domain.Error(err, "check staged changes", slog.String("path", dir))
	}
	if !hasStaged {
		return pushIfAhead(ctx, dir)
	}

	out, err := gitutil.RunOutput(ctx, dir, "diff", "--cached", "--name-only")
	if err != nil {
		return domain.Error(err, "list staged changes", slog.String("path", dir))
	}
	changed := countChangedPaths(out)

	if err := gitutil.Run(ctx, dir, "commit", "-m", fmt.Sprintf("sync: %d paths changed", changed)); err != nil {
		return domain.Error(err, "commit staging changes", slog.String("path", dir))
	}
	if err := gitutil.Run(ctx, dir, "push", "origin", "main"); err != nil {
		return domain.Error(err, "push staging changes", slog.String("path", dir))
	}

	slog.InfoContext(ctx, "pushed staging changes", slog.Int("changed_paths", changed))
	return nil
}

func pushIfAhead(ctx context.Context, dir string) error {
	if !refExists(ctx, dir, "main") {
		return nil
	}
	if refExists(ctx, dir, "origin/main") {
		out, err := gitutil.RunOutput(ctx, dir, "rev-list", "--count", "origin/main..main")
		if err != nil {
			return domain.Error(err, "count unpushed staging commits", slog.String("path", dir))
		}
		if out == "0" {
			return nil
		}
	}

	slog.InfoContext(ctx, "pushing previously unpushed staging commits", slog.String("path", dir))
	if err := gitutil.Run(ctx, dir, "push", "origin", "main"); err != nil {
		return domain.Error(err, "push staging changes", slog.String("path", dir))
	}
	return nil
}

const intakeMarkerRef = "refs/intake/last-processed"

type processed struct {
	known   bool
	pending map[string]bool
}

func processedState(ctx context.Context, dir string) (processed, error) {
	if !remoteMarkerExists(ctx, dir) || !refExists(ctx, dir, "HEAD") {
		return processed{}, nil
	}

	if err := gitutil.Run(ctx, dir, "fetch", "origin", "+"+intakeMarkerRef+":"+intakeMarkerRef); err != nil {
		return processed{}, domain.Error(err, "fetch intake marker", slog.String("path", dir))
	}

	diff, err := gitutil.RunInput(ctx, dir, nil, "diff", "--name-only", "--no-renames", "-z", intakeMarkerRef, "HEAD")
	if err != nil {
		return processed{}, domain.Error(err, "diff intake marker", slog.String("path", dir))
	}

	pending := map[string]bool{}
	for _, path := range strings.Split(string(diff), "\x00") {
		if path != "" {
			pending[path] = true
		}
	}
	return processed{known: true, pending: pending}, nil
}

func remoteMarkerExists(ctx context.Context, dir string) bool {
	refs, err := gitutil.RunOutput(ctx, dir, "ls-remote", "origin", intakeMarkerRef)
	return err == nil && refs != ""
}

func remoteMainExists(ctx context.Context, dir string) bool {
	heads, err := gitutil.RunOutput(ctx, dir, "ls-remote", "--heads", "origin", "main")
	return err == nil && heads != ""
}

func refExists(ctx context.Context, dir, ref string) bool {
	_, err := gitutil.RunOutput(ctx, dir, "rev-parse", "--verify", "--quiet", ref)
	return err == nil
}

func countChangedPaths(out string) int {
	if out == "" {
		return 0
	}

	lines := strings.Split(out, "\n")
	count := 0
	for _, line := range lines {
		if line != "" {
			count++
		}
	}
	return count
}
