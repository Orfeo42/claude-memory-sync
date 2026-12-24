package workrepo

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitutil"
)

const (
	stageBase   = "1"
	stageOurs   = "2"
	stageTheirs = "3"
	indexStages = 3
)

func Revert(ctx context.Context, workDir, sha string) (string, error) {
	return RevertIgnoring(ctx, workDir, sha, nil)
}

func RevertIgnoring(ctx context.Context, workDir, sha string, ignore func(path string, content []byte) ([]byte, bool)) (string, error) {
	if _, err := gitutil.RunOutput(ctx, workDir, "rev-parse", "--verify", "--quiet", sha+"^{commit}"); err != nil {
		return "", domain.Error(domain.ErrNotFound, "commit to revert not found", slog.String("sha", sha))
	}

	if err := gitutil.Run(ctx, workDir, "revert", "--no-edit", sha); err != nil {
		if err := finishStoppedRevert(ctx, workDir, sha, ignore); err != nil {
			return "", err
		}
	}
	recordCommit(ctx)

	return Head(ctx, workDir)
}

func finishStoppedRevert(ctx context.Context, workDir, sha string, ignore func(path string, content []byte) ([]byte, bool)) error {
	conflict := domain.Error(domain.ErrConflict, "revert conflicts with later changes or is empty", slog.String("sha", sha))
	if _, err := os.Stat(filepath.Join(workDir, ".git", "REVERT_HEAD")); err != nil {
		return conflict
	}

	failure := conflict
	if ignore != nil {
		failure = commitIgnoring(ctx, workDir, conflict, ignore)
	}
	if failure == nil {
		return nil
	}
	if err := gitutil.Run(ctx, workDir, "revert", "--abort"); err != nil {
		return domain.Error(err, "abort failed revert failed", slog.String("sha", sha))
	}
	return failure
}

func commitIgnoring(ctx context.Context, workDir string, conflict error, ignore func(path string, content []byte) ([]byte, bool)) error {
	stages, err := unmergedStages(ctx, workDir)
	if err != nil {
		return err
	}
	if len(stages) == 0 {
		return conflict
	}

	for path, count := range stages {
		if count != indexStages {
			return conflict
		}
		if err := mergeIgnoring(ctx, workDir, path, conflict, ignore); err != nil {
			return err
		}
	}

	staged, err := gitutil.HasStagedChanges(ctx, workDir)
	if err != nil {
		return domain.Error(err, "check staged changes failed")
	}
	if !staged {
		return conflict
	}
	if err := gitutil.Run(ctx, workDir, "commit", "--no-edit", "--cleanup=strip"); err != nil {
		return domain.Error(err, "commit revert failed")
	}
	return nil
}

func unmergedStages(ctx context.Context, workDir string) (map[string]int, error) {
	listed, err := gitutil.RunInput(ctx, workDir, nil, "ls-files", "-u", "-z")
	if err != nil {
		return nil, domain.WrapError(err)
	}
	stages := map[string]int{}
	for record := range strings.SplitSeq(string(listed), "\x00") {
		if _, path, ok := strings.Cut(record, "\t"); ok {
			stages[path]++
		}
	}
	return stages, nil
}

func mergeIgnoring(ctx context.Context, workDir, path string, conflict error, ignore func(path string, content []byte) ([]byte, bool)) error {
	scratch, err := os.MkdirTemp("", "revert-merge-*")
	if err != nil {
		return domain.Error(err, "create merge directory failed")
	}
	defer func() { _ = os.RemoveAll(scratch) }()

	for _, stage := range []string{stageBase, stageOurs, stageTheirs} {
		content, err := gitutil.RunInput(ctx, workDir, nil, "show", ":"+stage+":"+path)
		if err != nil {
			return domain.WrapError(err, slog.String("path", path))
		}
		kept, covered := ignore(path, content)
		if !covered {
			return conflict
		}
		if err := os.WriteFile(filepath.Join(scratch, stage), kept, 0o600); err != nil {
			return domain.Error(err, "write merge input failed", slog.String("path", path))
		}
	}
	merged, err := gitutil.MergeFile(ctx, scratch, stageOurs, stageBase, stageTheirs)
	if errors.Is(err, domain.ErrConflict) {
		return conflict
	}
	if err != nil {
		return domain.WrapError(err, slog.String("path", path))
	}
	return stageMerged(ctx, workDir, path, merged)
}

func stageMerged(ctx context.Context, workDir, path string, merged []byte) error {
	root, err := os.OpenRoot(workDir)
	if err != nil {
		return domain.Error(err, "open work tree failed")
	}
	defer root.Close()

	if err := root.WriteFile(path, merged, 0o600); err != nil {
		return domain.Error(err, "write merged file failed", slog.String("path", path))
	}
	if err := gitutil.Run(ctx, workDir, "add", "-f", "--", path); err != nil {
		return domain.Error(err, "git add failed", slog.String("path", path))
	}
	return nil
}
