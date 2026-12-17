package frontmatter_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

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
