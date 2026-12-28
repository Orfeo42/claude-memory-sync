package library

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"claude-memory-sync/internal/changes"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/frontmatter"
	"claude-memory-sync/internal/gitutil"
	"claude-memory-sync/internal/guardrails"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/pipeline"
	"claude-memory-sync/internal/pipeline/client"
	"claude-memory-sync/internal/workrepo"

	"github.com/google/uuid"
)

const (
	DefaultReason = "edited in the web UI"
	MaxReason     = 200
	flowName      = "library"
	fileMode      = 0o600
	commitPrefix  = "library: edit "
	summaryPrefix = "edited "
)

type SaveRequest struct {
	Path       string
	Content    string
	BaseSHA256 string
	Reason     string
}

func (s Service) Save(ctx context.Context, req SaveRequest) (changes.Change, error) {
	if err := validate(req.Path, req.Content); err != nil {
		return changes.Change{}, err
	}

	var result changes.Change
	err := gitutil.WithFileLock(s.Options.Lock, func() error {
		var err error
		result, err = s.save(ctx, req)
		return err
	})
	if err != nil {
		return changes.Change{}, err
	}
	return result, nil
}

func validate(p, content string) error {
	if err := pipeline.ValidateTarget(p); err != nil {
		return err
	}
	if strings.TrimSpace(content) == "" {
		return domain.Error(domain.ErrValidation, "content is empty")
	}
	raw := []byte(content)
	if err := guardrails.ScanSecrets(raw); err != nil {
		return domain.Error(domain.ErrValidation, err.Error())
	}
	if err := guardrails.ScanHidden(raw); err != nil {
		return domain.Error(domain.ErrValidation, err.Error())
	}
	if kind := layout.Classify(p).Kind; kind != layout.KindNote {
		return nil
	}
	if err := guardrails.ValidateFrontmatter(raw); err != nil {
		return domain.Error(domain.ErrValidation, err.Error())
	}
	return nil
}

func (s Service) save(ctx context.Context, req SaveRequest) (changes.Change, error) {
	workDir := s.Options.WorkDir
	if err := workrepo.EnsureWork(ctx, s.Options.ReposDir, workDir); err != nil {
		return changes.Change{}, err
	}

	current, err := workrepo.ReadHead(ctx, workDir, req.Path)
	if err != nil {
		return changes.Change{}, err
	}
	if Hash(current) != req.BaseSHA256 {
		return changes.Change{}, domain.Error(domain.ErrConflict, "the file changed since it was loaded", slog.String("path", req.Path))
	}
	if bytes.Equal(current, []byte(req.Content)) {
		return changes.Change{}, domain.Error(domain.ErrValidation, "the content is unchanged", slog.String("path", req.Path))
	}

	before, err := workrepo.Head(ctx, workDir)
	if err != nil {
		return changes.Change{}, err
	}
	sha, err := s.commit(ctx, req, current)
	if err != nil {
		return changes.Change{}, err
	}

	if pushErr := workrepo.PushMain(ctx, workDir); pushErr != nil {
		if resetErr := gitutil.Run(ctx, workDir, "reset", "--hard", before); resetErr != nil {
			return changes.Change{}, errors.Join(pushErr, domain.Error(resetErr, "drop unpushed library edit failed", slog.String("sha", sha)))
		}
		return changes.Change{}, pushErr
	}

	change, err := s.Pipeline.CreateChange(ctx, client.CreateChangeRequest{
		RunID:     uuid.NewString(),
		Flow:      flowName,
		Kind:      changes.KindRewritten,
		Reason:    cmp.Or(req.Reason, DefaultReason),
		Summary:   summaryPrefix + req.Path,
		Paths:     []string{req.Path},
		CommitSHA: sha,
	})
	if err != nil {
		return changes.Change{}, s.undoPushed(ctx, sha, err)
	}
	return change, nil
}

func (s Service) commit(ctx context.Context, req SaveRequest, current []byte) (string, error) {
	workDir := s.Options.WorkDir
	content := []byte(req.Content)
	if layout.Classify(req.Path).Kind == layout.KindNote {
		content = frontmatter.Restated(current, content, time.Now())
	}
	if err := os.WriteFile(filepath.Join(workDir, req.Path), content, fileMode); err != nil {
		return "", s.abort(ctx, domain.Error(err, "write library file failed", slog.String("path", req.Path)))
	}

	sha, err := workrepo.CommitPaths(ctx, workDir, commitPrefix+req.Path, []string{req.Path})
	if err != nil {
		return "", s.abort(ctx, err)
	}
	if sha == "" {
		return "", s.abort(ctx, domain.Error(domain.ErrValidation, "the content is unchanged", slog.String("path", req.Path)))
	}
	return sha, nil
}

func (s Service) undoPushed(ctx context.Context, sha string, cause error) error {
	if _, err := workrepo.Revert(ctx, s.Options.WorkDir, sha); err != nil {
		return errors.Join(domain.WrapError(cause, slog.String("sha", sha)), err)
	}
	if err := workrepo.PushMain(ctx, s.Options.WorkDir); err != nil {
		return errors.Join(domain.WrapError(cause, slog.String("sha", sha)), err)
	}
	return domain.WrapError(cause, slog.String("sha", sha))
}

func (s Service) abort(ctx context.Context, err error) error {
	if discardErr := workrepo.Discard(ctx, s.Options.WorkDir); discardErr != nil {
		return errors.Join(err, discardErr)
	}
	return err
}
