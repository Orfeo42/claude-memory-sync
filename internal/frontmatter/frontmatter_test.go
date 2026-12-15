package frontmatter

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParse(t *testing.T) {
	t.Run("full memory file with metadata type", func(t *testing.T) {
		doc, err := Parse([]byte("---\nname: Foo\ndescription: A foo\nmetadata:\n  type: feedback\n---\n# Body\n"))
		require.NoError(t, err)
		assert.True(t, doc.Present)
		assert.Equal(t, "Foo", doc.Name)
		assert.Equal(t, "A foo", doc.Description)
		assert.Equal(t, "feedback", doc.Type)
		assert.Nil(t, doc.AppliesTo)
		assert.Equal(t, "# Body\n", doc.Body)
	})

	t.Run("top-level type", func(t *testing.T) {
		doc, err := Parse([]byte("---\nname: Foo\ntype: project\n---\nbody"))
		require.NoError(t, err)
		assert.Equal(t, "project", doc.Type)
	})

	t.Run("metadata type wins over top-level type", func(t *testing.T) {
		doc, err := Parse([]byte("---\ntype: project\nmetadata:\n  type: user\n---\nbody"))
		require.NoError(t, err)
		assert.Equal(t, "user", doc.Type)
	})

	t.Run("paths as list", func(t *testing.T) {
		doc, err := Parse([]byte("---\npaths:\n  - \"**/*.go\"\n  - \"**/go.mod\"\n---\nbody"))
		require.NoError(t, err)
		assert.Equal(t, []string{"**/*.go", "**/go.mod"}, doc.AppliesTo)
	})

	t.Run("applies_to as list", func(t *testing.T) {
		doc, err := Parse([]byte("---\napplies_to:\n  - \"**/*.go\"\n  - \"**/go.mod\"\n---\nbody"))
		require.NoError(t, err)
		assert.Equal(t, []string{"**/*.go", "**/go.mod"}, doc.AppliesTo)
	})

	t.Run("applies_to as string", func(t *testing.T) {
		doc, err := Parse([]byte("---\napplies_to: \"**/*.go\"\n---\nbody"))
		require.NoError(t, err)
		assert.Equal(t, []string{"**/*.go"}, doc.AppliesTo)
	})

	t.Run("applies_to wins over paths", func(t *testing.T) {
		doc, err := Parse([]byte("---\npaths: \"**/*.py\"\napplies_to: \"**/*.go\"\n---\nbody"))
		require.NoError(t, err)
		assert.Equal(t, []string{"**/*.go"}, doc.AppliesTo)
	})

	t.Run("paths as string", func(t *testing.T) {
		doc, err := Parse([]byte("---\npaths: \"**/*.go\"\n---\nbody"))
		require.NoError(t, err)
		assert.Equal(t, []string{"**/*.go"}, doc.AppliesTo)
	})

	t.Run("no frontmatter", func(t *testing.T) {
		doc, err := Parse([]byte("# Title\n---\ntext\n"))
		require.NoError(t, err)
		assert.False(t, doc.Present)
		assert.Equal(t, "# Title\n---\ntext\n", doc.Body)
	})

	t.Run("opening without closing delimiter", func(t *testing.T) {
		content := "---\nname: Foo\nbody without close\n"
		doc, err := Parse([]byte(content))
		require.NoError(t, err)
		assert.False(t, doc.Present)
		assert.Equal(t, content, doc.Body)
	})

	t.Run("CRLF delimiters", func(t *testing.T) {
		doc, err := Parse([]byte("---\r\nname: Foo\r\ntype: user\r\n---\r\nbody\r\n"))
		require.NoError(t, err)
		assert.True(t, doc.Present)
		assert.Equal(t, "Foo", doc.Name)
		assert.Equal(t, "user", doc.Type)
		assert.Equal(t, "body\r\n", doc.Body)
	})

	t.Run("malformed yaml", func(t *testing.T) {
		doc, err := Parse([]byte("---\nname: [unclosed\n---\nbody\n"))
		require.ErrorIs(t, err, ErrMalformed)
		assert.True(t, doc.Present)
		assert.Equal(t, "body\n", doc.Body)
	})

	t.Run("body preserved exactly", func(t *testing.T) {
		body := "\n\n  indented\n\n---\nsecond rule\n\n\n"
		doc, err := Parse([]byte("---\nname: Foo\n---\n" + body))
		require.NoError(t, err)
		assert.Equal(t, body, doc.Body)
	})
}

func TestSummary(t *testing.T) {
	t.Run("frontmatter description wins over the heading", func(t *testing.T) {
		doc, err := Parse([]byte("---\ndescription: Use when  committing\n---\n# Heading\n"))
		require.NoError(t, err)
		assert.Equal(t, "Use when committing", doc.Summary())
	})

	t.Run("first heading when there is no description", func(t *testing.T) {
		assert.Equal(t, "Go style", Document{Body: "intro\n## Go style\nbody\n"}.Summary())
	})

	t.Run("empty when nothing describes the document", func(t *testing.T) {
		assert.Empty(t, Document{Body: "just text\n"}.Summary())
	})
}

func TestComplete(t *testing.T) {
	t.Run("absent frontmatter", func(t *testing.T) {
		assert.ErrorIs(t, Document{Name: "a", Description: "b", Type: "c"}.Complete(), ErrAbsent)
	})

	t.Run("missing name", func(t *testing.T) {
		assert.ErrorIs(t, Document{Present: true, Description: "b", Type: "c"}.Complete(), ErrNoName)
	})

	t.Run("missing description", func(t *testing.T) {
		assert.ErrorIs(t, Document{Present: true, Name: "a", Type: "c"}.Complete(), ErrNoDescription)
	})

	t.Run("missing type", func(t *testing.T) {
		assert.ErrorIs(t, Document{Present: true, Name: "a", Description: "b"}.Complete(), ErrNoType)
	})

	t.Run("complete document", func(t *testing.T) {
		require.NoError(t, Document{Present: true, Name: "a", Description: "b", Type: "c"}.Complete())
	})
}
