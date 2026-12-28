package frontmatter_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/frontmatter"
)

func TestSetUpdated(t *testing.T) {
	at := time.Date(2026, 12, 15, 16, 58, 33, 482000000, time.FixedZone("plus one", int(time.Hour.Seconds())))
	set := func(content string) string {
		return string(frontmatter.SetUpdated([]byte(content), at))
	}

	t.Run("replaces the line in place", func(t *testing.T) {
		got := set("---\nupdated: x\ntype: user\n---\nbody\n")
		require.Equal(t, "---\nupdated: 2026-12-15T15:58:33.482Z\ntype: user\n---\nbody\n", got)
	})

	t.Run("leaves exactly one line", func(t *testing.T) {
		got := set("---\nupdated: x\nname: a\nupdated: y\n---\n")
		require.Equal(t, "---\nupdated: 2026-12-15T15:58:33.482Z\nname: a\n---\n", got)
	})

	t.Run("inserts after type", func(t *testing.T) {
		got := set("---\ntype: user\nname: a\nextra:\n  claude:\n    a: 1\n---\n")
		require.Equal(t, "---\ntype: user\nupdated: 2026-12-15T15:58:33.482Z\nname: a\nextra:\n  claude:\n    a: 1\n---\n", got)
	})

	t.Run("inserts before extra without type", func(t *testing.T) {
		got := set("---\nname: a\nextra:\n  claude:\n    a: 1\n---\n")
		require.Equal(t, "---\nname: a\nupdated: 2026-12-15T15:58:33.482Z\nextra:\n  claude:\n    a: 1\n---\n", got)
	})

	t.Run("inserts at the end of the block", func(t *testing.T) {
		got := set("---\nname: a\n---\nbody\n")
		require.Equal(t, "---\nname: a\nupdated: 2026-12-15T15:58:33.482Z\n---\nbody\n", got)
	})

	t.Run("keeps CRLF", func(t *testing.T) {
		got := set("---\r\ntype: user\r\n---\r\nbody\r\n")
		require.Equal(t, "---\r\ntype: user\r\nupdated: 2026-12-15T15:58:33.482Z\r\n---\r\nbody\r\n", got)
	})

	t.Run("zero time removes the key", func(t *testing.T) {
		got := frontmatter.SetUpdated([]byte("---\nname: a\nupdated: x\n---\nupdated: body\n"), time.Time{})
		require.Equal(t, "---\nname: a\n---\nupdated: body\n", string(got))
	})

	t.Run("zero time without the key changes nothing", func(t *testing.T) {
		got := frontmatter.SetUpdated([]byte("---\nname: a\n---\n"), time.Time{})
		require.Equal(t, "---\nname: a\n---\n", string(got))
	})

	t.Run("nested updated is not touched", func(t *testing.T) {
		got := set("---\ntype: user\nextra:\n  claude:\n    updated: x\n---\n")
		require.Equal(t, "---\ntype: user\nupdated: 2026-12-15T15:58:33.482Z\nextra:\n  claude:\n    updated: x\n---\n", got)
	})

	t.Run("no frontmatter is unchanged", func(t *testing.T) {
		require.Equal(t, "updated: x\n", set("updated: x\n"))
	})

	t.Run("unterminated block is unchanged", func(t *testing.T) {
		require.Equal(t, "---\nname: a\n", set("---\nname: a\n"))
	})

	parsed := func(t *testing.T, content string) {
		t.Helper()
		doc, err := frontmatter.Parse([]byte(content))
		require.NoError(t, err)
		require.Equal(t, "user", doc.Type)
		require.True(t, at.Equal(doc.Updated))
	}

	t.Run("replaces a quoted key", func(t *testing.T) {
		got := set("---\ntype: user\n\"updated\": 2026-01-01\n---\n")
		require.Equal(t, "---\ntype: user\nupdated: 2026-12-15T15:58:33.482Z\n---\n", got)
		parsed(t, got)
	})

	t.Run("replaces a key with a space before the colon", func(t *testing.T) {
		got := set("---\ntype: user\nupdated : x\n---\n")
		require.Equal(t, "---\ntype: user\nupdated: 2026-12-15T15:58:33.482Z\n---\n", got)
		parsed(t, got)
	})

	t.Run("replaces a value on the next line", func(t *testing.T) {
		got := set("---\ntype: user\nupdated:\n  2026-01-01T00:00:00Z\n---\n")
		require.Equal(t, "---\ntype: user\nupdated: 2026-12-15T15:58:33.482Z\n---\n", got)
		parsed(t, got)
	})

	t.Run("removes both of two updated keys", func(t *testing.T) {
		got := set("---\ntype: user\nupdated:\n  x\nname: a\n\"updated\": y\n---\n")
		require.Equal(t, "---\ntype: user\nupdated: 2026-12-15T15:58:33.482Z\nname: a\n---\n", got)
		parsed(t, got)
	})

	t.Run("keeps a comment line after the item", func(t *testing.T) {
		got := set("---\ntype: user\nupdated:\n  x\n\n# note\nname: a\n---\n")
		require.Equal(t, "---\ntype: user\nupdated: 2026-12-15T15:58:33.482Z\n\n# note\nname: a\n---\n", got)
		parsed(t, got)
	})

	t.Run("inserts after a type with its value on the next line", func(t *testing.T) {
		got := set("---\ntype:\n  user\nname: a\n---\n")
		require.Equal(t, "---\ntype:\n  user\nupdated: 2026-12-15T15:58:33.482Z\nname: a\n---\n", got)
		parsed(t, got)
	})

	t.Run("inserts into an empty block", func(t *testing.T) {
		require.Equal(t, "---\nupdated: 2026-12-15T15:58:33.482Z\n---\n", set("---\n---\n"))
	})

	t.Run("flow mapping is unchanged", func(t *testing.T) {
		require.Equal(t, "---\n{name: a}\n---\n", set("---\n{name: a}\n---\n"))
	})

	t.Run("invalid YAML is unchanged", func(t *testing.T) {
		require.Equal(t, "---\nname: [\n---\n", set("---\nname: [\n---\n"))
	})

	t.Run("a header with a line separator stays unchanged", func(t *testing.T) {
		content := "---\nname: a\ndescription: \"one\u2028two\"\ntype: user\nupdated: 2026-01-02T10:00:00.000Z\n---\nbody\n"

		got := frontmatter.SetUpdated([]byte(content), time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))

		require.Equal(t, content, string(got))
	})

	t.Run("an edit that would break the header is not made", func(t *testing.T) {
		content := "---\nname: a\nupdated: &when 2026-01-02T10:00:00.000Z\ndescription: *when\n---\nbody\n"

		got := frontmatter.SetUpdated([]byte(content), time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))

		require.Equal(t, content, string(got))
	})

	t.Run("a header that is not UTF-8 stays unchanged", func(t *testing.T) {
		content := "---\n\xfe\xff\x00\n---\nbody\n"

		got := frontmatter.SetUpdated([]byte(content), time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))

		require.Equal(t, content, string(got))
	})
}

func TestUpdatedOf(t *testing.T) {
	at := time.Date(2026, 12, 15, 15, 58, 33, 0, time.UTC)

	t.Run("reads the date", func(t *testing.T) {
		require.Equal(t, at, frontmatter.UpdatedOf([]byte("---\nupdated: 2026-12-15T15:58:33Z\n---\n")))
	})

	t.Run("reads the date of a tool-shaped note", func(t *testing.T) {
		require.Equal(t, at, frontmatter.UpdatedOf([]byte("---\nupdated: 2026-12-15T15:58:33Z\nmetadata:\n  a: 1\n---\n")))
	})

	t.Run("unreadable frontmatter gives the zero time", func(t *testing.T) {
		require.True(t, frontmatter.UpdatedOf([]byte("---\nupdated: 2026-12-15T15:58:33Z\nname: [\n---\n")).IsZero())
	})

	t.Run("no frontmatter gives the zero time", func(t *testing.T) {
		require.True(t, frontmatter.UpdatedOf([]byte("body\n")).IsZero())
	})
}

func TestNewest(t *testing.T) {
	older := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	newer := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)

	t.Run("all dated gives the newest", func(t *testing.T) {
		require.Equal(t, newer, frontmatter.Newest(older, newer, older))
	})

	t.Run("one zero date gives the zero time", func(t *testing.T) {
		require.True(t, frontmatter.Newest(newer, time.Time{}).IsZero())
	})

	t.Run("no dates gives the zero time", func(t *testing.T) {
		require.True(t, frontmatter.Newest().IsZero())
	})
}
