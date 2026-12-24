package lift

import (
	"bytes"
	"log/slog"
	"os"
	"path"
	"slices"
	"time"

	"claude-memory-sync/internal/archive"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/storelinks"
	"claude-memory-sync/internal/topics"
)

type ApplyOptions struct {
	WorkDir string
	RunID   string
	Now     time.Time
	Earlier []storelinks.Replacement
}

type Applied struct {
	Paths    []string
	Replaced []storelinks.Replacement
}

func Apply(opts ApplyOptions, op Op) (Applied, error) {
	var changed []string
	var replaced []storelinks.Replacement
	written := false
	if op.Kind != KindCovered {
		var err error
		written, err = writeTarget(opts.WorkDir, op)
		if err != nil {
			return Applied{}, err
		}
	}
	if written {
		followed, err := storelinks.Follow(opts.WorkDir, opts.Earlier)
		if err != nil {
			return Applied{}, err
		}
		changed = append(changed, op.Target)
		changed = append(changed, followed...)
	}

	for _, cover := range op.Covers {
		key, file, ok := splitCover(cover)
		if !ok {
			return Applied{}, domain.Error(domain.ErrValidation, "invalid cover path", slog.String("cover", cover))
		}
		record := archive.Record{Project: key, File: file, Reason: archive.ReasonLifted, Detail: op.Target, RunID: opts.RunID, At: opts.Now}
		moved, err := archive.Move(opts.WorkDir, record)
		if err != nil {
			return Applied{}, domain.WrapError(err, slog.String("cover", cover))
		}
		repathed, err := topics.Repath(opts.WorkDir, cover, "")
		if err != nil {
			return Applied{}, domain.WrapError(err, slog.String("cover", cover))
		}
		changed = append(changed, cover, archive.Path(key, file))
		changed = append(changed, moved.Changed...)
		replaced = append(replaced, moved.Replacement)
		changed = append(changed, repathed...)
	}

	slices.Sort(changed)
	return Applied{Paths: slices.Compact(changed), Replaced: replaced}, nil
}

func writeTarget(workDir string, op Op) (bool, error) {
	root, err := os.OpenRoot(workDir)
	if err != nil {
		return false, domain.Error(err, "open work tree failed")
	}
	defer root.Close()

	existing, err := root.ReadFile(op.Target)
	if err == nil && bytes.Equal(existing, op.Content) {
		return false, nil
	}
	if err != nil && !os.IsNotExist(err) {
		return false, domain.Error(err, "read target failed", slog.String("target", op.Target))
	}
	if err := root.MkdirAll(path.Dir(op.Target), 0o750); err != nil {
		return false, domain.Error(err, "create target directory failed", slog.String("target", op.Target))
	}
	if err := root.WriteFile(op.Target, op.Content, 0o600); err != nil {
		return false, domain.Error(err, "write target failed", slog.String("target", op.Target))
	}
	return true, nil
}
