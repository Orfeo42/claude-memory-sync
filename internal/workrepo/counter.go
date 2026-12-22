package workrepo

import (
	"context"
	"sync/atomic"
)

type CommitCounter struct {
	commits atomic.Int64
}

type commitCounterKey struct{}

func (c *CommitCounter) Count() int {
	return int(c.commits.Load())
}

func WithCommitCounter(ctx context.Context, c *CommitCounter) context.Context {
	return context.WithValue(ctx, commitCounterKey{}, c)
}

func recordCommit(ctx context.Context) {
	if c, ok := ctx.Value(commitCounterKey{}).(*CommitCounter); ok {
		c.commits.Add(1)
	}
}
