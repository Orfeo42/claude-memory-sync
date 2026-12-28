package frontmatter_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"claude-memory-sync/internal/frontmatter"
)

func TestRestated(t *testing.T) {
	at := time.Date(2026, 12, 20, 8, 30, 0, 0, time.UTC)
	const (
		undated = "---\ntype: user\n---\nbody\n"
		dated   = "---\ntype: user\nupdated: 2026-01-02T10:00:00.000Z\n---\nbody\n"
		changed = "---\ntype: user\nupdated: 2025-05-05T05:05:05.000Z\n---\nnew body\n"
		stamped = "---\ntype: user\nupdated: 2026-12-20T08:30:00.000Z\n---\nbody\n"
	)
	restated := func(old, updated string) string {
		return string(frontmatter.Restated([]byte(old), []byte(updated), at))
	}

	t.Run("dates an undated note", func(t *testing.T) {
		assert.Equal(t, stamped, restated(undated, undated))
	})

	t.Run("dates a new note without a date", func(t *testing.T) {
		assert.Equal(t, stamped, restated("", undated))
	})

	t.Run("replaces an unchanged date", func(t *testing.T) {
		assert.Equal(t, stamped, restated(dated, dated))
	})

	t.Run("the same instant written differently is unchanged", func(t *testing.T) {
		assert.Equal(t, stamped, restated(dated, "---\ntype: user\nupdated: 2026-01-02T11:00:00+01:00\n---\nbody\n"))
	})

	t.Run("dates a note whose date was removed", func(t *testing.T) {
		assert.Equal(t, stamped, restated(dated, undated))
	})

	t.Run("replaces an unreadable date", func(t *testing.T) {
		assert.Equal(t, stamped, restated(dated, "---\ntype: user\nupdated: yesterday\n---\nbody\n"))
	})

	t.Run("keeps a date changed on purpose", func(t *testing.T) {
		assert.Equal(t, changed, restated(dated, changed))
	})

	t.Run("keeps a date added on purpose", func(t *testing.T) {
		assert.Equal(t, changed, restated(undated, changed))
	})

	t.Run("keeps the date of a new note", func(t *testing.T) {
		assert.Equal(t, changed, restated("", changed))
	})

	t.Run("keeps a date when the old frontmatter is malformed", func(t *testing.T) {
		assert.Equal(t, changed, restated("---\nname: [\n---\n", changed))
	})

	t.Run("leaves a note with malformed frontmatter", func(t *testing.T) {
		assert.Equal(t, "---\nname: [\n---\n", restated(dated, "---\nname: [\n---\n"))
	})

	t.Run("writes a kept date in the standard spelling", func(t *testing.T) {
		assert.Equal(t, changed, restated(dated, "---\ntype: user\n\"updated\": 2025-05-05T07:05:05+02:00\n---\nnew body\n"))
	})

	t.Run("writes a kept plain date in the standard form", func(t *testing.T) {
		assert.Equal(t, changed, restated(dated, "---\ntype: user\nupdated: 2025-05-05T07:05:05+02:00\n---\nnew body\n"))
	})

	t.Run("leaves content without frontmatter", func(t *testing.T) {
		assert.Equal(t, "body\n", restated(dated, "body\n"))
	})

	t.Run("a date cut to milliseconds did not move", func(t *testing.T) {
		old := "---\nname: a\nupdated: 2026-01-02T10:00:00.123456Z\n---\nold\n"
		updated := "---\nname: a\nupdated: 2026-01-02T10:00:00.123Z\n---\nnew\n"

		got := frontmatter.Restated([]byte(old), []byte(updated), at)

		assert.Equal(t, "---\nname: a\nupdated: 2026-12-20T08:30:00.000Z\n---\nnew\n", string(got))
	})
}
