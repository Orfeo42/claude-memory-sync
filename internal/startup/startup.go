package startup

import (
	"context"
	"log/slog"
	"time"

	"github.com/sethvargo/go-retry"

	"claude-memory-sync/internal/domain"
)

const (
	firstPause     = 500 * time.Millisecond
	maxPause       = 5 * time.Second
	totalWait      = 2 * time.Minute
	attemptTimeout = 5 * time.Second
)

func WaitFor(ctx context.Context, dependency string, check func(context.Context) error) error {
	waitCtx, cancel := context.WithTimeout(ctx, totalWait)
	defer cancel()

	failed := false
	backoff := retry.WithCappedDuration(maxPause, retry.NewExponential(firstPause))
	err := retry.Do(waitCtx, backoff, func(retryCtx context.Context) error {
		attemptCtx, cancelAttempt := context.WithTimeout(retryCtx, attemptTimeout)
		defer cancelAttempt()

		err := check(attemptCtx)
		if err == nil {
			return nil
		}
		if ctx.Err() == nil {
			failed = true
			domain.LogWarn(ctx, "dependency not ready", err, slog.String("dependency", dependency))
		}
		return retry.RetryableError(err)
	})
	if err != nil {
		return domain.Error(err, "wait for dependency failed", slog.String("dependency", dependency))
	}
	if failed {
		slog.InfoContext(ctx, "dependency ready", slog.String("dependency", dependency))
	}
	return nil
}
