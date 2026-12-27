package workrepo

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitutil"
)

func HasClone(workDir string) (bool, error) {
	_, err := os.Stat(filepath.Join(workDir, ".git"))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, domain.Error(err, "stat work clone failed", slog.String("work_dir", workDir))
	}
	return true, nil
}

func EnsureWork(ctx context.Context, reposDir, workDir string) error {
	if err := ensureWorkClone(ctx, reposDir, workDir); err != nil {
		return err
	}

	if err := gitutil.Run(ctx, workDir, "config", "user.name", "memory-synthesizer"); err != nil {
		return domain.Error(err, "set git user.name failed")
	}
	if err := gitutil.Run(ctx, workDir, "config", "user.email", "memory-synthesizer@local"); err != nil {
		return domain.Error(err, "set git user.email failed")
	}

	return nil
}

func ensureWorkClone(ctx context.Context, reposDir, workDir string) error {
	canonicalRepo := filepath.Join(reposDir, "canonical.git")

	cloned, err := HasClone(workDir)
	if err != nil {
		return err
	}
	if !cloned {
		if err := gitutil.Run(ctx, "", "clone", canonicalRepo, workDir); err != nil {
			return domain.Error(err, "clone canonical repo failed")
		}
	}

	return syncWork(ctx, workDir)
}

func syncWork(ctx context.Context, workDir string) error {
	if err := gitutil.Run(ctx, workDir, "fetch", "origin"); err != nil {
		return domain.Error(err, "fetch origin failed")
	}

	local, err := gitutil.HasCommit(ctx, workDir, "HEAD")
	if err != nil {
		return err
	}
	remote, err := gitutil.HasCommit(ctx, workDir, "origin/main")
	if err != nil {
		return err
	}
	switch {
	case !local:
		return startMain(ctx, workDir, remote)
	case !remote:
		return keepUnpushed(ctx, workDir, "HEAD")
	default:
		return followOrigin(ctx, workDir)
	}
}

func followOrigin(ctx context.Context, workDir string) error {
	behind, err := gitutil.IsAncestor(ctx, workDir, "HEAD", "origin/main")
	if err != nil {
		return domain.Error(err, "check work dir behind origin failed")
	}
	if behind {
		if err := gitutil.Run(ctx, workDir, "reset", "--hard", "origin/main"); err != nil {
			return domain.Error(err, "reset to origin/main failed")
		}
		return nil
	}

	ahead, err := gitutil.IsAncestor(ctx, workDir, "origin/main", "HEAD")
	if err != nil {
		return domain.Error(err, "check work dir ahead of origin failed")
	}
	if !ahead {
		head, err := gitutil.RunOutput(ctx, workDir, "rev-parse", "HEAD")
		if err != nil {
			return domain.Error(err, "resolve HEAD failed")
		}
		origin, err := gitutil.RunOutput(ctx, workDir, "rev-parse", "origin/main")
		if err != nil {
			return domain.Error(err, "resolve origin/main failed")
		}
		return domain.Error(domain.ErrConflict, "work dir diverged from origin/main",
			slog.String("head", head), slog.String("origin", origin))
	}

	return keepUnpushed(ctx, workDir, "origin/main..HEAD")
}

func startMain(ctx context.Context, workDir string, remote bool) error {
	if err := gitutil.Run(ctx, workDir, "symbolic-ref", "HEAD", "refs/heads/main"); err != nil {
		return domain.Error(err, "switch to main failed")
	}
	if remote {
		if err := gitutil.Run(ctx, workDir, "reset", "--hard", "origin/main"); err != nil {
			return domain.Error(err, "reset to origin/main failed")
		}
	}

	return Discard(ctx, workDir)
}

func keepUnpushed(ctx context.Context, workDir, unpushedRange string) error {
	count, err := gitutil.RunOutput(ctx, workDir, "rev-list", "--count", unpushedRange)
	if err != nil {
		return domain.Error(err, "count unpushed commits failed")
	}
	unpushed, err := strconv.Atoi(count)
	if err != nil {
		return domain.Error(err, "parse unpushed commit count failed", slog.String("count", count))
	}
	slog.WarnContext(ctx, "work dir ahead of origin, keeping unpushed commits", slog.Int("unpushed_commits", unpushed))

	return Discard(ctx, workDir)
}

func Discard(ctx context.Context, workDir string) error {
	ctx = context.WithoutCancel(ctx)
	if _, err := gitutil.HasCommit(ctx, workDir, "HEAD"); err != nil {
		return err
	}
	if err := gitutil.Run(ctx, workDir, "reset", "--hard"); err != nil {
		return domain.Error(err, "reset to HEAD failed")
	}
	if err := gitutil.Run(ctx, workDir, "clean", "-fdx"); err != nil {
		return domain.Error(err, "clean work dir failed")
	}

	return nil
}

func FetchRefs(ctx context.Context, workDir string, refs []string) error {
	listed, err := gitutil.RunOutput(ctx, workDir, append([]string{"ls-remote", "origin"}, refs...)...)
	if err != nil {
		return domain.Error(err, "list origin refs failed")
	}
	var refspecs []string
	for line := range strings.SplitSeq(listed, "\n") {
		_, ref, found := strings.Cut(line, "\t")
		if found {
			refspecs = append(refspecs, "+"+ref+":"+ref)
		}
	}
	if len(refspecs) == 0 {
		return nil
	}
	if err := gitutil.Run(ctx, workDir, append([]string{"fetch", "origin"}, refspecs...)...); err != nil {
		return domain.Error(err, "fetch origin refs failed")
	}
	return nil
}
