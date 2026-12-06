package usage_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/usage"
)

func TestValidPath(t *testing.T) {
	t.Run("skill file", func(t *testing.T) {
		assert.True(t, usage.ValidPath("global/skills/deploy/SKILL.md"))
	})

	t.Run("project memory file", func(t *testing.T) {
		assert.True(t, usage.ValidPath("projects/alpha/memory/a.md"))
	})

	t.Run("rule rejected", func(t *testing.T) {
		assert.False(t, usage.ValidPath("global/rules/x.md"))
	})

	t.Run("nested skill file rejected", func(t *testing.T) {
		assert.False(t, usage.ValidPath("global/skills/deploy/sub/SKILL.md"))
	})

	t.Run("memory in subdirectory rejected", func(t *testing.T) {
		assert.False(t, usage.ValidPath("projects/alpha/memory/sub/a.md"))
	})
}

func TestMarshalAndParse(t *testing.T) {
	file := usage.File{
		Version: usage.FormatVersion,
		Since:   "2026-01-01",
		Counts:  map[string]map[string]int{"projects/alpha/memory/a.md": {"2026-02-01": 2}},
	}

	t.Run("round trip", func(t *testing.T) {
		data, err := file.Marshal()
		require.NoError(t, err)

		got, err := usage.Parse(data)
		require.NoError(t, err)
		assert.Equal(t, file, got)
	})

	t.Run("nil counts marshal as empty object and parse as empty map", func(t *testing.T) {
		data, err := usage.File{Version: usage.FormatVersion, Since: "2026-01-01"}.Marshal()
		require.NoError(t, err)
		assert.Contains(t, string(data), `"counts": {}`)

		got, err := usage.Parse(data)
		require.NoError(t, err)
		assert.NotNil(t, got.Counts)
	})

	t.Run("parse fills missing counts", func(t *testing.T) {
		got, err := usage.Parse([]byte(`{"version":1,"since":"2026-01-01"}`))
		require.NoError(t, err)
		assert.Equal(t, map[string]map[string]int{}, got.Counts)
	})

	t.Run("invalid json rejected", func(t *testing.T) {
		_, err := usage.Parse([]byte("nope"))
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("wrong version rejected", func(t *testing.T) {
		_, err := usage.Parse([]byte(`{"version":2,"since":"2026-01-01","counts":{}}`))
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("bad since rejected", func(t *testing.T) {
		_, err := usage.Parse([]byte(`{"version":1,"since":"yesterday","counts":{}}`))
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("disallowed path rejected", func(t *testing.T) {
		_, err := usage.Parse([]byte(`{"version":1,"since":"2026-01-01","counts":{"global/CLAUDE.md":{"2026-02-01":1}}}`))
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("bad day rejected", func(t *testing.T) {
		_, err := usage.Parse([]byte(`{"version":1,"since":"2026-01-01","counts":{"projects/a/memory/a.md":{"soon":1}}}`))
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("non positive count rejected", func(t *testing.T) {
		_, err := usage.Parse([]byte(`{"version":1,"since":"2026-01-01","counts":{"projects/a/memory/a.md":{"2026-02-01":0}}}`))
		require.ErrorIs(t, err, domain.ErrValidation)
	})
}
