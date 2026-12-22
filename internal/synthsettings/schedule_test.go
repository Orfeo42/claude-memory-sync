package synthsettings

import (
	"testing"
	"time"

	"claude-memory-sync/internal/domain"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNextRun(t *testing.T) {
	now := time.Date(2026, 12, 22, 10, 7, 30, 0, time.Local)

	t.Run("returns the next time after now in the local zone", func(t *testing.T) {
		next, err := NextRun("0 1 * * *", now)

		require.NoError(t, err)
		assert.Equal(t, time.Date(2026, 12, 23, 1, 0, 0, 0, time.Local), next)
	})

	t.Run("evaluates a utc now in the local zone", func(t *testing.T) {
		next, err := NextRun("0 1 * * *", now.UTC())

		require.NoError(t, err)
		assert.Equal(t, time.Date(2026, 12, 23, 1, 0, 0, 0, time.Local), next)
	})

	t.Run("honours an explicit zone prefix", func(t *testing.T) {
		next, err := NextRun("CRON_TZ=UTC 0 1 * * *", now.UTC())

		require.NoError(t, err)
		assert.True(t, next.Equal(time.Date(2026, 12, 23, 1, 0, 0, 0, time.UTC)))
	})

	t.Run("a schedule that never fires gives the zero time", func(t *testing.T) {
		next, err := NextRun("0 0 31 2 *", now)

		require.NoError(t, err)
		assert.True(t, next.IsZero())
	})

	t.Run("an invalid expression is a validation error", func(t *testing.T) {
		_, err := NextRun("not a cron", now)

		assert.ErrorIs(t, err, domain.ErrValidation)
	})
}
