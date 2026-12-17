package frontmatter_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/frontmatter"
)

func TestProtected(t *testing.T) {
	t.Run("feedback", func(t *testing.T) {
		assert.True(t, frontmatter.Protected(frontmatter.TypeFeedback))
	})

	t.Run("unknown", func(t *testing.T) {
		assert.True(t, frontmatter.Protected(frontmatter.TypeUnknown))
	})

	t.Run("project", func(t *testing.T) {
		assert.False(t, frontmatter.Protected("project"))
	})

	t.Run("empty", func(t *testing.T) {
		assert.False(t, frontmatter.Protected(""))
	})
}

func TestRepair(t *testing.T) {
	t.Run("complete document unchanged", func(t *testing.T) {
		content := "---\nname: a\ndescription: d\ntype: project\n---\nbody\n"
		got := frontmatter.Repair([]byte(content), "a")
		assert.Equal(t, content, string(got.Content))
		assert.Empty(t, got.Fixes)
	})

	t.Run("missing type only", func(t *testing.T) {
		got := frontmatter.Repair([]byte("---\nname: a\ndescription: d\n---\nbody\n"), "a")
		assert.Equal(t, "---\nname: a\ndescription: d\ntype: unknown\n---\nbody\n", string(got.Content))
		assert.Equal(t, []string{frontmatter.FixType}, got.Fixes)
	})

	t.Run("missing name uses fallback", func(t *testing.T) {
		got := frontmatter.Repair([]byte("---\ndescription: d\ntype: project\n---\nbody\n"), "my-note")
		assert.Equal(t, "---\ndescription: d\ntype: project\nname: my-note\n---\nbody\n", string(got.Content))
		assert.Equal(t, []string{frontmatter.FixName}, got.Fixes)
	})

	t.Run("missing description from heading", func(t *testing.T) {
		got := frontmatter.Repair([]byte("---\nname: a\ntype: project\n---\n# The   Heading\ntext\n"), "a")
		doc, err := frontmatter.Parse(got.Content)
		require.NoError(t, err)
		assert.Equal(t, "The Heading", doc.Description)
		assert.Equal(t, []string{frontmatter.FixDescription}, got.Fixes)
	})

	t.Run("description from first body line when no heading", func(t *testing.T) {
		got := frontmatter.Repair([]byte("---\nname: a\ntype: project\n---\n\n- first item\nsecond\n"), "a")
		doc, err := frontmatter.Parse(got.Content)
		require.NoError(t, err)
		assert.Equal(t, "first item", doc.Description)
	})

	t.Run("description is truncated", func(t *testing.T) {
		long := strings.Repeat("x", 400)
		got := frontmatter.Repair([]byte("---\nname: a\ntype: project\n---\n"+long+"\n"), "a")
		doc, err := frontmatter.Parse(got.Content)
		require.NoError(t, err)
		assert.Equal(t, strings.Repeat("x", 150), doc.Description)
	})

	t.Run("description with colon and quote round-trips", func(t *testing.T) {
		got := frontmatter.Repair([]byte("---\nname: a\ntype: project\n---\n# say: \"hi\" # not a comment\n"), "a")
		doc, err := frontmatter.Parse(got.Content)
		require.NoError(t, err)
		assert.Equal(t, `say: "hi" # not a comment`, doc.Description)
	})

	t.Run("empty body leaves description missing", func(t *testing.T) {
		got := frontmatter.Repair([]byte("---\nname: a\ntype: project\n---\n"), "a")
		assert.Empty(t, got.Fixes)
		assert.Equal(t, "---\nname: a\ntype: project\n---\n", string(got.Content))
	})

	t.Run("no frontmatter creates a block", func(t *testing.T) {
		got := frontmatter.Repair([]byte("# Title\nbody\n"), "note")
		assert.Equal(t, "---\nname: note\ndescription: Title\ntype: unknown\n---\n# Title\nbody\n", string(got.Content))
		assert.Equal(t, []string{frontmatter.FixFrontmatter, frontmatter.FixName, frontmatter.FixDescription, frontmatter.FixType}, got.Fixes)
		doc, err := frontmatter.Parse(got.Content)
		require.NoError(t, err)
		require.NoError(t, doc.Complete())
		assert.Equal(t, "# Title\nbody\n", doc.Body)
	})

	t.Run("malformed yaml unchanged", func(t *testing.T) {
		content := "---\nname: [unclosed\n---\nbody\n"
		got := frontmatter.Repair([]byte(content), "a")
		assert.Equal(t, content, string(got.Content))
		assert.Empty(t, got.Fixes)
	})

	t.Run("tool-shaped unchanged", func(t *testing.T) {
		content := "---\nname: a\nmetadata:\n  type: feedback\n---\nbody\n"
		got := frontmatter.Repair([]byte(content), "a")
		assert.Equal(t, content, string(got.Content))
		assert.Empty(t, got.Fixes)
	})

	t.Run("crlf input", func(t *testing.T) {
		got := frontmatter.Repair([]byte("---\r\nname: a\r\ndescription: d\r\n---\r\nbody\r\n"), "a")
		assert.Equal(t, "---\r\nname: a\r\ndescription: d\r\ntype: unknown\r\n---\r\nbody\r\n", string(got.Content))
		doc, err := frontmatter.Parse(got.Content)
		require.NoError(t, err)
		require.NoError(t, doc.Complete())
	})

	t.Run("empty name line is replaced", func(t *testing.T) {
		got := frontmatter.Repair([]byte("---\nname:\ndescription: d\ntype: project\n---\nbody\n"), "my-note")
		assert.Equal(t, "---\nname: my-note\ndescription: d\ntype: project\n---\nbody\n", string(got.Content))
		assert.Equal(t, []string{frontmatter.FixName}, got.Fixes)
		doc, err := frontmatter.Parse(got.Content)
		require.NoError(t, err)
		require.NoError(t, doc.Complete())
	})

	t.Run("empty description line is replaced", func(t *testing.T) {
		got := frontmatter.Repair([]byte("---\nname: a\ndescription: \"\"\ntype: project\n---\n# Head\n"), "a")
		assert.Equal(t, "---\nname: a\ndescription: Head\ntype: project\n---\n# Head\n", string(got.Content))
		doc, err := frontmatter.Parse(got.Content)
		require.NoError(t, err)
		require.NoError(t, doc.Complete())
	})

	t.Run("empty type line is replaced", func(t *testing.T) {
		got := frontmatter.Repair([]byte("---\nname: a\ndescription: d\ntype:\n---\nbody\n"), "a")
		assert.Equal(t, "---\nname: a\ndescription: d\ntype: unknown\n---\nbody\n", string(got.Content))
		assert.Equal(t, 1, strings.Count(string(got.Content), "type:"))
		doc, err := frontmatter.Parse(got.Content)
		require.NoError(t, err)
		require.NoError(t, doc.Complete())
	})

	t.Run("output that does not parse is rejected", func(t *testing.T) {
		content := "---\nname: a\ntype: project\nother: [1\n---\nbody\n"
		got := frontmatter.Repair([]byte(content), "a")
		assert.Equal(t, content, string(got.Content))
		assert.Empty(t, got.Fixes)
	})

	t.Run("code fence line is skipped for description", func(t *testing.T) {
		got := frontmatter.Repair([]byte("---\nname: a\ntype: project\n---\n```go\n```\nreal text\n"), "a")
		doc, err := frontmatter.Parse(got.Content)
		require.NoError(t, err)
		assert.Equal(t, "real text", doc.Description)
	})

	t.Run("byte order mark before frontmatter is dropped", func(t *testing.T) {
		got := frontmatter.Repair([]byte("\uFEFF---\nname: a\ndescription: d\n---\nbody\n"), "a")
		assert.Equal(t, "---\nname: a\ndescription: d\ntype: unknown\n---\nbody\n", string(got.Content))
		assert.Equal(t, []string{frontmatter.FixBOM, frontmatter.FixType}, got.Fixes)
	})

	t.Run("byte order mark with complete frontmatter is dropped", func(t *testing.T) {
		got := frontmatter.Repair([]byte("\uFEFF---\nname: a\ndescription: d\ntype: project\n---\nbody\n"), "a")
		assert.Equal(t, "---\nname: a\ndescription: d\ntype: project\n---\nbody\n", string(got.Content))
		assert.Equal(t, []string{frontmatter.FixBOM}, got.Fixes)
	})

	t.Run("fence contents are skipped for description", func(t *testing.T) {
		got := frontmatter.Repair([]byte("---\nname: a\ntype: project\n---\n```go\ncode line\n```\nreal text\n"), "a")
		doc, err := frontmatter.Parse(got.Content)
		require.NoError(t, err)
		assert.Equal(t, "real text", doc.Description)
	})

	t.Run("empty name with trailing comment is replaced", func(t *testing.T) {
		got := frontmatter.Repair([]byte("---\nname: \"\" # c\ndescription: d\ntype: project\n---\nbody\n"), "a")
		assert.Equal(t, "---\nname: a\ndescription: d\ntype: project\n---\nbody\n", string(got.Content))
		assert.Equal(t, []string{frontmatter.FixName}, got.Fixes)
	})
}

func TestNestedScalar(t *testing.T) {
	t.Run("two-line metadata", func(t *testing.T) {
		got, ok := frontmatter.NestedScalar([]byte("metadata:\n  type: feedback\n"), "metadata", "type")
		assert.True(t, ok)
		assert.Equal(t, "feedback", got)
	})

	t.Run("type third of four keys", func(t *testing.T) {
		block := []byte("metadata:\n  node_type: memory\n  other: x\n  type: feedback\n  originSessionId: abc\n")
		got, ok := frontmatter.NestedScalar(block, "metadata", "type")
		assert.True(t, ok)
		assert.Equal(t, "feedback", got)
	})

	t.Run("no type key", func(t *testing.T) {
		got, ok := frontmatter.NestedScalar([]byte("metadata:\n  node_type: memory\n"), "metadata", "type")
		assert.False(t, ok)
		assert.Empty(t, got)
	})

	t.Run("inner not scalar", func(t *testing.T) {
		got, ok := frontmatter.NestedScalar([]byte("metadata:\n  type:\n    - a\n"), "metadata", "type")
		assert.False(t, ok)
		assert.Empty(t, got)
	})

	t.Run("outer missing", func(t *testing.T) {
		got, ok := frontmatter.NestedScalar([]byte("other:\n  type: x\n"), "metadata", "type")
		assert.False(t, ok)
		assert.Empty(t, got)
	})

	t.Run("invalid yaml", func(t *testing.T) {
		got, ok := frontmatter.NestedScalar([]byte("metadata: [unclosed\n"), "metadata", "type")
		assert.False(t, ok)
		assert.Empty(t, got)
	})
}
