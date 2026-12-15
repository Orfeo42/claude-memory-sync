package flows

import (
	"context"
	"strconv"

	"claude-memory-sync/internal/archive"
	"claude-memory-sync/internal/changes"
	"claude-memory-sync/internal/gitutil"
	"claude-memory-sync/internal/pipeline/client"
	"claude-memory-sync/internal/workrepo"
)

const (
	dreamUnlinkStep    = "unlink_archived"
	dreamUnlinkMessage = "dream: unlink archived notes"
	dreamUnlinkReason  = "links to archived notes"
)

func (r *Runner) dreamUnlinkArchived(ctx context.Context, x *run) error {
	return x.step(ctx, dreamUnlinkStep, func(ctx context.Context) (string, error) {
		var paths []string
		var sha string
		err := gitutil.WithFileLock(r.cfg.Lock, func() error {
			var err error
			paths, err = archive.RewriteAllLinks(r.cfg.WorkDir)
			if err == nil && len(paths) > 0 {
				sha, err = workrepo.CommitPaths(ctx, r.cfg.WorkDir, dreamUnlinkMessage, paths)
			}
			if err == nil {
				return nil
			}
			return r.dreamAbort(ctx, err)
		})
		if err != nil {
			return "", err
		}
		if sha == "" {
			return "no links to archived notes", nil
		}

		summary := "removed links to archived notes in " + strconv.Itoa(len(paths)) + " notes"
		err = r.dreamRecord(ctx, x, client.CreateChangeRequest{
			Kind:      changes.KindRewritten,
			Reason:    dreamUnlinkReason,
			Summary:   summary,
			Paths:     paths,
			CommitSHA: sha,
		})
		if err != nil {
			return "", err
		}
		return summary, nil
	})
}
