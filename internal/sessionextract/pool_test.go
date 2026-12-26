package sessionextract_test

import (
	"context"
	"runtime"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/sessionextract"
)

func TestNewPool(t *testing.T) {
	t.Run("never returns an empty pool", func(t *testing.T) {
		pool, err := sessionextract.NewPool(nil, 0)

		require.NoError(t, err)
		assert.Len(t, pool, 1)
	})

	t.Run("has no more extractors than items or processors", func(t *testing.T) {
		pool, err := sessionextract.NewPool(nil, 2)

		require.NoError(t, err)
		assert.Len(t, pool, min(2, runtime.NumCPU()))
	})

	t.Run("gives every extractor the known secrets", func(t *testing.T) {
		pool, err := sessionextract.NewPool([]string{"alpha-secret-" + "value"}, 2)

		require.NoError(t, err)
		for _, extractor := range pool {
			assert.Equal(t, 1, extractor.KnownSecrets())
		}
	})
}

func TestEach(t *testing.T) {
	items := []int{1, 2, 3, 4, 5, 6, 7, 8}
	pool := make([]*sessionextract.Extractor, 3)

	t.Run("keeps the order of the items", func(t *testing.T) {
		got := sessionextract.Each(context.Background(), pool, items, func(_ context.Context, _ *sessionextract.Extractor, item int) string {
			return strconv.Itoa(item)
		})

		assert.Equal(t, []string{"1", "2", "3", "4", "5", "6", "7", "8"}, got)
	})

	t.Run("handles every item once with fewer workers than items", func(t *testing.T) {
		var calls atomic.Int64
		var sum atomic.Int64

		sessionextract.Each(context.Background(), pool, items, func(_ context.Context, _ *sessionextract.Extractor, item int) bool {
			calls.Add(1)
			sum.Add(int64(item))
			return true
		})

		assert.Equal(t, int64(8), calls.Load())
		assert.Equal(t, int64(36), sum.Load())
	})

	t.Run("stops handing out items once the context is cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		got := sessionextract.Each(ctx, pool[:1], items[:3], func(_ context.Context, _ *sessionextract.Extractor, item int) int {
			cancel()
			return item
		})

		assert.Equal(t, []int{1, 0, 0}, got)
	})

	t.Run("leaves zero values with a cancelled context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		got := sessionextract.Each(ctx, pool, items[:3], func(_ context.Context, _ *sessionextract.Extractor, item int) int {
			return item
		})

		assert.Equal(t, []int{0, 0, 0}, got)
	})
}
