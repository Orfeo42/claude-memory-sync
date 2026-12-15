package gitserver

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"

	"claude-memory-sync/internal/clientid"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitutil"
)

const (
	canonicalRepoName = "canonical.git"
	clientsDirName    = "clients"
	repoSuffix        = ".git"
	repoDirMode       = 0o755
)

func CanonicalDir(reposRoot string) string {
	return filepath.Join(reposRoot, canonicalRepoName)
}

func ClientDir(reposRoot, name string) string {
	return filepath.Join(reposRoot, clientsDirName, name+repoSuffix)
}

func ClientLockPath(reposRoot, name string) string {
	return filepath.Join(reposRoot, clientsDirName, name+".lock")
}

func RepoExists(dir string) (bool, error) {
	_, err := os.Stat(filepath.Join(dir, "HEAD"))
	if err == nil {
		return true, nil
	}

	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}

	return false, domain.Error(domain.ErrInternal, "failed to stat repository head", slog.String("dir", dir))
}

func initBareRepo(ctx context.Context, dir string) error {
	if err := os.MkdirAll(dir, repoDirMode); err != nil {
		return domain.Error(domain.ErrInternal, "failed to create repository directory", slog.String("dir", dir))
	}

	if err := gitutil.Run(ctx, dir, "init", "--bare", "--initial-branch=main"); err != nil {
		return domain.Error(domain.ErrInternal, "failed to initialize bare repository", slog.String("dir", dir))
	}

	return nil
}

func EnsureCanonical(ctx context.Context, reposRoot string) error {
	dir := CanonicalDir(reposRoot)

	exists, err := RepoExists(dir)
	if err != nil {
		return err
	}

	if exists {
		return nil
	}

	return initBareRepo(ctx, dir)
}

func EnsureClient(ctx context.Context, reposRoot, name string) (string, error) {
	if !clientid.Valid(name) {
		return "", domain.Error(domain.ErrValidation, "invalid client repository name")
	}

	dir := ClientDir(reposRoot, name)

	exists, err := RepoExists(dir)
	if err != nil {
		return "", err
	}

	if exists {
		return dir, nil
	}

	if err := initBareRepo(ctx, dir); err != nil {
		return "", err
	}

	return dir, nil
}
