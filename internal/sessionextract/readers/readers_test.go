package readers_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"claude-memory-sync/internal/sessionextract/claudelog"
	"claude-memory-sync/internal/sessionextract/readers"
)

func TestFor(t *testing.T) {
	t.Run("returns the claude reader", func(t *testing.T) {
		reader, ok := readers.For(claudelog.Tool, "-home-alice")

		assert.True(t, ok)
		assert.Equal(t, claudelog.New("-home-alice"), reader)
	})

	t.Run("knows no other tool", func(t *testing.T) {
		reader, ok := readers.For("other", "-home-alice")

		assert.False(t, ok)
		assert.Nil(t, reader)
	})
}
