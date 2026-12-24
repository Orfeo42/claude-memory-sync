package changeundo

import (
	"context"
	"log/slog"

	"claude-memory-sync/internal/changes"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitutil"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/topics"
	"claude-memory-sync/internal/workrepo"
)

//go:generate go tool moq -out undo_mock.go . Pipeline:MockPipeline

type Pipeline interface {
	GetChange(ctx context.Context, id string) (changes.Change, error)
	MarkChangeUndone(ctx context.Context, id, undoSHA string) (changes.Change, error)
}

type Options struct {
	WorkDir  string
	ReposDir string
	Lock     string
}

func Undo(ctx context.Context, p Pipeline, opts Options, id string) (changes.Change, error) {
	var result changes.Change

	err := gitutil.WithFileLock(opts.Lock, func() error {
		change, err := p.GetChange(ctx, id)
		if err != nil {
			return err
		}
		if change.UndoneAt != nil {
			return domain.Error(domain.ErrConflict, "change already undone", slog.String("change_id", id))
		}

		if err := workrepo.EnsureWork(ctx, opts.ReposDir, opts.WorkDir); err != nil {
			return err
		}

		before, err := gitutil.RunOutput(ctx, opts.WorkDir, "rev-parse", "HEAD")
		if err != nil {
			return domain.Error(err, "resolve HEAD before revert failed")
		}

		undoSHA, err := workrepo.RevertIgnoring(ctx, opts.WorkDir, change.CommitSHA, withoutTopicFacts)
		if err != nil {
			return domain.WrapError(err, slog.String("change_id", id))
		}

		if err := pushOrDrop(ctx, opts.WorkDir, before, undoSHA); err != nil {
			return domain.WrapError(err, slog.String("change_id", id))
		}

		result, err = p.MarkChangeUndone(ctx, id, undoSHA)
		if err != nil {
			return domain.WrapError(err, slog.String("change_id", id), slog.String("undo_sha", undoSHA))
		}
		return nil
	})
	if err != nil {
		return changes.Change{}, err
	}
	return result, nil
}

func withoutTopicFacts(path string, content []byte) ([]byte, bool) {
	if layout.Classify(path).Kind != layout.KindTopic {
		return nil, false
	}
	return topics.WithoutFacts(content), true
}

func pushOrDrop(ctx context.Context, workDir, before, undoSHA string) error {
	pushErr := workrepo.PushMain(ctx, workDir)
	if pushErr == nil {
		return nil
	}
	if err := gitutil.Run(ctx, workDir, "reset", "--hard", before); err != nil {
		return domain.Error(err, "drop unpushed revert failed", slog.String("undo_sha", undoSHA))
	}
	return pushErr
}

type Service struct {
	Pipeline Pipeline
	Options  Options
}

func (s Service) Undo(ctx context.Context, id string) (changes.Change, error) {
	return Undo(ctx, s.Pipeline, s.Options, id)
}
