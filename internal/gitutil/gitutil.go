package gitutil

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"

	"claude-memory-sync/internal/domain"
)

const maxMergeConflicts = 127

func Run(ctx context.Context, dir string, args ...string) error {
	_, err := RunOutput(ctx, dir, args...)
	return err
}

func RunOutput(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %v: %w: %s", args, err, stderr.String())
	}

	return strings.TrimRight(stdout.String(), "\n"), nil
}

func RunInput(ctx context.Context, dir string, stdin []byte, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	var stdout, stderr bytes.Buffer
	cmd.Stdin = bytes.NewReader(stdin)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return nil, domain.Error(err, "git command failed",
			slog.String("args", strings.Join(args, " ")),
			slog.String("stderr", stderr.String()),
		)
	}

	return stdout.Bytes(), nil
}

func HasStagedChanges(ctx context.Context, dir string) (bool, error) {
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "diff", "--cached", "--quiet")
	err := cmd.Run()
	if err == nil {
		return false, nil
	}

	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
		return true, nil
	}

	return false, fmt.Errorf("git diff --cached: %w", err)
}

func DiffDirs(ctx context.Context, dir, oldDir, newDir string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "diff", "--no-index", "--no-color", "--", oldDir, newDir)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	if err == nil {
		return stdout.String(), nil
	}

	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 && stderr.Len() == 0 {
		return stdout.String(), nil
	}

	return "", fmt.Errorf("git diff --no-index: %w: %s", err, stderr.String())
}

func MergeFile(ctx context.Context, dir, ours, base, theirs string) ([]byte, error) {
	merged, err := RunInput(ctx, dir, nil, "merge-file", "-p", ours, base, theirs)
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() > 0 && exitErr.ExitCode() <= maxMergeConflicts {
		return nil, domain.Error(domain.ErrConflict, "file merge has conflicts", slog.String("file", ours))
	}
	return merged, err
}

func IsAncestor(ctx context.Context, dir, ancestor, descendant string) (bool, error) {
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "merge-base", "--is-ancestor", ancestor, descendant)
	err := cmd.Run()
	if err == nil {
		return true, nil
	}

	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
		return false, nil
	}

	return false, fmt.Errorf("git merge-base --is-ancestor: %w", err)
}

func HasCommit(ctx context.Context, dir, rev string) (bool, error) {
	_, err := RunOutput(ctx, dir, "rev-parse", "--verify", "--quiet", rev)
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
		cmd := exec.CommandContext(ctx, "git", "-C", dir, "for-each-ref", "--format=%(refname)")
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			return false, domain.Error(err, "list refs failed", slog.String("stderr", stderr.String()))
		}
		if stderr.Len() > 0 {
			return false, domain.Error(domain.ErrInternal, "repository has unreadable refs", slog.String("stderr", stderr.String()))
		}
		return false, nil
	}
	if err != nil {
		return false, domain.Error(err, "resolve rev failed", slog.String("rev", rev))
	}
	if err := Run(ctx, dir, "rev-parse", "--verify", "--quiet", rev+"^{commit}"); err != nil {
		return false, domain.Error(err, "rev does not name a readable commit", slog.String("rev", rev))
	}
	return true, nil
}

func WithFileLock(path string, fn func() error) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return domain.Error(err, "create lock dir failed", slog.String("path", path))
	}

	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return domain.Error(err, "open lock file failed")
	}
	defer func() {
		_ = syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
		_ = file.Close()
	}()

	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX); err != nil {
		return domain.Error(err, "acquire file lock failed")
	}

	return fn()
}

func ClientRepoDirs(reposDir string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(reposDir, "clients"))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, domain.Error(err, "read clients directory failed")
	}

	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasSuffix(entry.Name(), ".git") {
			continue
		}
		names = append(names, entry.Name())
	}

	sort.Strings(names)
	return names, nil
}
