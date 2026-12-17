package frontmatter_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v4"

	"claude-memory-sync/internal/frontmatter"
)

func TestScalar(t *testing.T) {
	t.Run("plain word unquoted", func(t *testing.T) {
		assert.Equal(t, "feedback", frontmatter.Scalar("feedback"))
	})

	t.Run("colon is quoted and round-trips", func(t *testing.T) {
		got := frontmatter.Scalar("a: b")
		assert.NotEqual(t, "a: b", got)
		var back string
		require.NoError(t, yaml.Unmarshal([]byte(got), &back))
		assert.Equal(t, "a: b", back)
	})

	t.Run("hash prefix round-trips", func(t *testing.T) {
		var back string
		require.NoError(t, yaml.Unmarshal([]byte(frontmatter.Scalar("#x")), &back))
		assert.Equal(t, "#x", back)
	})

	t.Run("leading star round-trips", func(t *testing.T) {
		var back string
		require.NoError(t, yaml.Unmarshal([]byte(frontmatter.Scalar("*x")), &back))
		assert.Equal(t, "*x", back)
	})
}

func TestIsMapping(t *testing.T) {
	t.Run("block mapping", func(t *testing.T) {
		assert.True(t, frontmatter.IsMapping([]byte("metadata:\n  type: x\n"), "metadata"))
	})

	t.Run("flow mapping", func(t *testing.T) {
		assert.True(t, frontmatter.IsMapping([]byte("metadata: {type: x}\n"), "metadata"))
	})

	t.Run("scalar", func(t *testing.T) {
		assert.False(t, frontmatter.IsMapping([]byte("metadata: x\n"), "metadata"))
	})

	t.Run("sequence", func(t *testing.T) {
		assert.False(t, frontmatter.IsMapping([]byte("metadata:\n  - a\n"), "metadata"))
	})

	t.Run("missing", func(t *testing.T) {
		assert.False(t, frontmatter.IsMapping([]byte("other: x\n"), "metadata"))
	})

	t.Run("invalid yaml", func(t *testing.T) {
		assert.False(t, frontmatter.IsMapping([]byte("metadata: [x\n"), "metadata"))
	})
}
