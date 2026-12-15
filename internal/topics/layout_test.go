package topics_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/topics"
)

func TestExportedNamesFollowLayout(t *testing.T) {
	t.Run("directory", func(t *testing.T) {
		assert.Equal(t, topics.Dir, layout.TopicsDir())
	})

	t.Run("index path", func(t *testing.T) {
		assert.Equal(t, topics.Dir+"/"+topics.IndexFile, layout.TopicsIndex())
		assert.Equal(t, layout.TopicsIndex(), topics.IndexPath())
	})

	t.Run("topic path", func(t *testing.T) {
		assert.Equal(t, layout.Topic("auth"), topics.Path("auth"))
	})
}
