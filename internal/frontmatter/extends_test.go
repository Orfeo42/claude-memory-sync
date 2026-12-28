package frontmatter_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/frontmatter"
)

func TestExtends(t *testing.T) {
	base := "---\nname: n\nextra:\n  claude:\n    a: 1\n  codex:\n    b: 2\n---\nbody\n"

	t.Run("superset with extra keys extends", func(t *testing.T) {
		updated := "---\nname: n\ntype: feedback\nextra:\n  claude:\n    a: 1\n    c: 3\n  codex:\n    b: 2\n---\nbody\n"
		assert.True(t, frontmatter.Extends([]byte(base), []byte(updated)))
	})

	t.Run("identical content extends", func(t *testing.T) {
		assert.True(t, frontmatter.Extends([]byte(base), []byte(base)))
	})

	t.Run("missing key does not extend", func(t *testing.T) {
		updated := "---\nextra:\n  claude:\n    a: 1\n  codex:\n    b: 2\n---\nbody\n"
		assert.False(t, frontmatter.Extends([]byte(base), []byte(updated)))
	})

	t.Run("changed value does not extend", func(t *testing.T) {
		updated := "---\nname: other\nextra:\n  claude:\n    a: 1\n  codex:\n    b: 2\n---\nbody\n"
		assert.False(t, frontmatter.Extends([]byte(base), []byte(updated)))
	})

	t.Run("removed nested section does not extend", func(t *testing.T) {
		updated := "---\nname: n\nextra:\n  claude:\n    a: 1\n---\nbody\n"
		assert.False(t, frontmatter.Extends([]byte(base), []byte(updated)))
	})

	t.Run("changed body does not extend", func(t *testing.T) {
		updated := "---\nname: n\nextra:\n  claude:\n    a: 1\n  codex:\n    b: 2\n---\nother\n"
		assert.False(t, frontmatter.Extends([]byte(base), []byte(updated)))
	})

	t.Run("unparseable frontmatter does not extend", func(t *testing.T) {
		broken := "---\nname: [\n---\nbody\n"
		assert.False(t, frontmatter.Extends([]byte(broken), []byte(base)))
		assert.False(t, frontmatter.Extends([]byte(base), []byte(broken)))
	})
}

func TestExtendsBesides(t *testing.T) {
	old := []byte("---\nname: a\nextra:\n  claude:\n    a: 1\n---\nbody\n")

	t.Run("the named tool section may change", func(t *testing.T) {
		require.True(t, frontmatter.ExtendsBesides(old, []byte("---\nname: a\n---\nbody\n"), "claude"))
	})

	t.Run("another tool section must survive", func(t *testing.T) {
		withOther := []byte("---\nname: a\nextra:\n  codex:\n    a: 1\n---\nbody\n")
		require.False(t, frontmatter.ExtendsBesides(withOther, []byte("---\nname: a\n---\nbody\n"), "claude"))
	})

	t.Run("other keys must survive", func(t *testing.T) {
		require.False(t, frontmatter.ExtendsBesides(old, []byte("---\ndescription: d\n---\nbody\n"), "claude"))
	})

	t.Run("body must be identical", func(t *testing.T) {
		require.False(t, frontmatter.ExtendsBesides(old, []byte("---\nname: a\n---\nother\n"), "claude"))
	})

	t.Run("unreadable old content", func(t *testing.T) {
		require.False(t, frontmatter.ExtendsBesides([]byte("---\n:\n  - [\n---\n"), old, "claude"))
	})

	t.Run("unreadable new content", func(t *testing.T) {
		require.False(t, frontmatter.ExtendsBesides(old, []byte("---\n:\n  - [\n---\n"), "claude"))
	})
}
