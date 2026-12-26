package sessionextract

import (
	"context"
	"runtime"
	"sync"
)

const maxWorkers = 4

func NewPool(knownSecrets []string, items int) ([]*Extractor, error) {
	pool := make([]*Extractor, max(1, min(maxWorkers, runtime.GOMAXPROCS(0)/2, items)))
	for i := range pool {
		extractor, err := New(knownSecrets)
		if err != nil {
			return nil, err
		}
		pool[i] = extractor
	}
	return pool, nil
}

func Each[T, R any](ctx context.Context, pool []*Extractor, items []T, work func(context.Context, *Extractor, T) R) []R {
	queue := make(chan int, len(items))
	for i := range items {
		queue <- i
	}
	close(queue)

	results := make([]R, len(items))
	var workers sync.WaitGroup
	for _, extractor := range pool {
		workers.Go(func() {
			for i := range queue {
				if ctx.Err() != nil {
					return
				}
				results[i] = work(ctx, extractor, items[i])
			}
		})
	}
	workers.Wait()
	return results
}
