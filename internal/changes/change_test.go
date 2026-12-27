package changes

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
)

func TestParseKind(t *testing.T) {
	t.Run("accepts merged", func(t *testing.T) {
		got, err := ParseKind("merged")
		require.NoError(t, err)
		assert.Equal(t, KindMerged, got)
	})

	t.Run("accepts moved", func(t *testing.T) {
		got, err := ParseKind("moved")
		require.NoError(t, err)
		assert.Equal(t, KindMoved, got)
	})

	t.Run("accepts lifted", func(t *testing.T) {
		got, err := ParseKind("lifted")
		require.NoError(t, err)
		assert.Equal(t, KindLifted, got)
	})

	t.Run("accepts archived", func(t *testing.T) {
		got, err := ParseKind("archived")
		require.NoError(t, err)
		assert.Equal(t, KindArchived, got)
	})

	t.Run("accepts rewritten", func(t *testing.T) {
		got, err := ParseKind("rewritten")
		require.NoError(t, err)
		assert.Equal(t, KindRewritten, got)
	})

	t.Run("accepts topics", func(t *testing.T) {
		got, err := ParseKind("topics")
		require.NoError(t, err)
		assert.Equal(t, KindTopics, got)
	})

	t.Run("accepts facts", func(t *testing.T) {
		got, err := ParseKind("facts")
		require.NoError(t, err)
		assert.Equal(t, KindFacts, got)
	})

	t.Run("accepts learned", func(t *testing.T) {
		got, err := ParseKind("learned")
		require.NoError(t, err)
		assert.Equal(t, KindLearned, got)
	})

	t.Run("rejects unknown", func(t *testing.T) {
		_, err := ParseKind("deleted")
		require.ErrorIs(t, err, domain.ErrValidation)
	})
}
