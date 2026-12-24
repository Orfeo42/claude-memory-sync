package workrepo

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitutil"
)

const (
	commitRetryAttempts = 3
	commitRetryDelay    = 2 * time.Second
)

type CommitOptions struct {
	WorkDir  string
	Lock     string
	Message  string
	Pathspec string
}

func Commit(ctx context.Context, opts CommitOptions) (bool, error) {
	committed := false

	err := gitutil.WithFileLock(opts.Lock, func() error {
		var err error
		committed, err = CommitPathspecs(ctx, opts.WorkDir, opts.Message, []string{opts.Pathspec})
		return err
	})

	return committed, err
}

type WriteOptions struct {
	WorkDir   string
	Lock      string
	Message   string
	Pathspecs []string
}

func WriteAndCommit(ctx context.Context, opts WriteOptions, write func() error) error {
	return gitutil.WithFileLock(opts.Lock, func() error {
		err := write()
		if err == nil {
			_, err = CommitPathspecs(ctx, opts.WorkDir, opts.Message, opts.Pathspecs)
		}
		if err == nil {
			return nil
		}
		if discardErr := Discard(ctx, opts.WorkDir); discardErr != nil {
			return errors.Join(err, discardErr)
		}
		return err
	})
}

func CommitPathspecs(ctx context.Context, workDir, message string, pathspecs []string) (bool, error) {
	existing, err := existingPathspecs(ctx, workDir, pathspecs)
	if err != nil {
		return false, err
	}
	if len(existing) == 0 {
		return false, nil
	}

	if err := gitutil.Run(ctx, workDir, append([]string{"add", "-A", "--"}, existing...)...); err != nil {
		return false, domain.Error(err, "git add failed")
	}

	has, err := gitutil.HasStagedChanges(ctx, workDir)
	if err != nil {
		return false, domain.Error(err, "check staged changes failed")
	}
	if !has {
		return false, nil
	}

	if err := commitWithRetry(ctx, workDir, message, existing); err != nil {
		return false, err
	}
	return true, nil
}

func existingPathspecs(ctx context.Context, workDir string, pathspecs []string) ([]string, error) {
	existing := make([]string, 0, len(pathspecs))
	for _, pathspec := range pathspecs {
		info, err := os.Stat(filepath.Join(workDir, pathspec))
		if err != nil && !os.IsNotExist(err) {
			return nil, domain.Error(err, "stat pathspec failed", slog.String("pathspec", pathspec))
		}
		if err == nil && !info.IsDir() {
			existing = append(existing, pathspec)
			continue
		}
		known, err := gitutil.RunOutput(ctx, workDir, "ls-files", "--cached", "--others", "--exclude-standard", "--", pathspec)
		if err != nil {
			return nil, domain.Error(err, "list pathspec files failed", slog.String("pathspec", pathspec))
		}
		if known != "" {
			existing = append(existing, pathspec)
		}
	}
	return existing, nil
}

func commitWithRetry(ctx context.Context, workDir, message string, paths []string) error {
	args := append([]string{"commit", "-m", message, "--"}, paths...)
	var lastErr error
	for range commitRetryAttempts {
		lastErr = gitutil.Run(ctx, workDir, args...)
		if lastErr == nil {
			recordCommit(ctx)
			return nil
		}
		time.Sleep(commitRetryDelay)
	}
	return domain.Error(lastErr, "commit failed after retries")
}

func CommitPaths(ctx context.Context, workDir, message string, paths []string) (string, error) {
	if len(paths) == 0 {
		return "", nil
	}

	addArgs := append([]string{"add", "-A", "--"}, paths...)
	if err := gitutil.Run(ctx, workDir, addArgs...); err != nil {
		return "", domain.Error(err, "git add failed")
	}

	has, err := gitutil.HasStagedChanges(ctx, workDir)
	if err != nil {
		return "", domain.Error(err, "check staged changes failed")
	}
	if !has {
		return "", nil
	}

	if err := commitWithRetry(ctx, workDir, message, paths); err != nil {
		return "", err
	}
	return Head(ctx, workDir)
}

func Head(ctx context.Context, workDir string) (string, error) {
	head, err := gitutil.RunOutput(ctx, workDir, "rev-parse", "HEAD")
	if err != nil {
		return "", domain.Error(err, "resolve HEAD failed")
	}
	return head, nil
}

func ChangedPaths(ctx context.Context, workDir, from, to string) ([]string, error) {
	out, err := gitutil.RunInput(ctx, workDir, nil, "diff", "--name-status", "--no-renames", "-z", from, to)
	if err != nil {
		return nil, domain.WrapError(err, slog.String("work_dir", workDir))
	}

	tokens := bytes.Split(bytes.TrimRight(out, "\x00"), []byte{0})
	var paths []string
	for i := 1; i < len(tokens); i += 2 {
		paths = append(paths, string(tokens[i]))
	}
	return paths, nil
}

func Push(ctx context.Context, workDir, lock string) error {
	return gitutil.WithFileLock(lock, func() error {
		return PushMain(ctx, workDir)
	})
}

func PushMain(ctx context.Context, workDir string) error {
	filled, err := gitutil.HasCommit(ctx, workDir, "HEAD")
	if err != nil {
		return err
	}
	if !filled {
		return nil
	}
	if err := gitutil.Run(ctx, workDir, "push", "origin", "main"); err != nil {
		return domain.Error(err, "git push failed")
	}
	return nil
}
