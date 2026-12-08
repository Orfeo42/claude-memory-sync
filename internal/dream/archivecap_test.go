package dream

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestArchiveCap(t *testing.T) {
	t.Run("percent of entries", func(t *testing.T) {
		assert.Equal(t, 5, ArchiveCap(50, 10))
	})

	t.Run("at least one", func(t *testing.T) {
		assert.Equal(t, 1, ArchiveCap(3, 10))
	})

	t.Run("zero entries", func(t *testing.T) {
		assert.Equal(t, 1, ArchiveCap(0, 10))
	})
}
