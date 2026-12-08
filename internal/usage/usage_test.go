package usage_test

import (
	"strings"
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

func TestTokensAdd(t *testing.T) {
	t.Run("sums every field", func(t *testing.T) {
		a := usage.Tokens{Sessions: 1, Requests: 2, Input: 3, CacheWrite: 4, CacheRead: 5, Output: 6, StartContext: 7}
		b := usage.Tokens{Sessions: 10, Requests: 20, Input: 30, CacheWrite: 40, CacheRead: 50, Output: 60, StartContext: 70}
		assert.Equal(t, usage.Tokens{Sessions: 11, Requests: 22, Input: 33, CacheWrite: 44, CacheRead: 55, Output: 66, StartContext: 77}, a.Add(b))
	})

	t.Run("zero value is neutral", func(t *testing.T) {
		a := usage.Tokens{Sessions: 1, Requests: 2}
		assert.Equal(t, a, a.Add(usage.Tokens{}))
	})
}

func TestValidProject(t *testing.T) {
	t.Run("valid key", func(t *testing.T) {
		assert.True(t, usage.ValidProject("HOME-dev-app"))
	})

	t.Run("empty rejected", func(t *testing.T) {
		assert.False(t, usage.ValidProject(""))
	})

	t.Run("slash rejected", func(t *testing.T) {
		assert.False(t, usage.ValidProject("HOME/dev"))
	})

	t.Run("space rejected", func(t *testing.T) {
		assert.False(t, usage.ValidProject("HOME dev"))
	})

	t.Run("control character rejected", func(t *testing.T) {
		assert.False(t, usage.ValidProject("HOME\x00dev"))
	})

	t.Run("too long rejected", func(t *testing.T) {
		assert.False(t, usage.ValidProject(strings.Repeat("a", 201)))
	})

	t.Run("maximum length accepted", func(t *testing.T) {
		assert.True(t, usage.ValidProject(strings.Repeat("a", 200)))
	})
}

func TestParseTokens(t *testing.T) {
	const head = `{"version":1,"since":"2026-01-01","counts":{},`

	t.Run("valid tokens accepted", func(t *testing.T) {
		got, err := usage.Parse([]byte(head + `"tokens":{"HOME-dev-app":{"2026-02-01":{"sessions":1,"requests":3,"input":10,"cache_write":2,"cache_read":4,"output":5,"start_context":6}}}}`))
		require.NoError(t, err)
		assert.Equal(t, usage.Tokens{Sessions: 1, Requests: 3, Input: 10, CacheWrite: 2, CacheRead: 4, Output: 5, StartContext: 6}, got.Tokens["HOME-dev-app"]["2026-02-01"])
	})

	t.Run("file without tokens accepted", func(t *testing.T) {
		got, err := usage.Parse([]byte(head + `"x":0}`))
		require.NoError(t, err)
		assert.Nil(t, got.Tokens)
	})

	t.Run("bad project key rejected", func(t *testing.T) {
		_, err := usage.Parse([]byte(head + `"tokens":{"HOME/dev":{"2026-02-01":{"requests":1}}}}`))
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("bad day rejected", func(t *testing.T) {
		_, err := usage.Parse([]byte(head + `"tokens":{"HOME-dev-app":{"soon":{"requests":1}}}}`))
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("negative field rejected", func(t *testing.T) {
		_, err := usage.Parse([]byte(head + `"tokens":{"HOME-dev-app":{"2026-02-01":{"requests":1,"output":-1}}}}`))
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("zero requests rejected", func(t *testing.T) {
		_, err := usage.Parse([]byte(head + `"tokens":{"HOME-dev-app":{"2026-02-01":{"requests":0,"input":5}}}}`))
		require.ErrorIs(t, err, domain.ErrValidation)
	})
}

func TestMarshalAndParseTokens(t *testing.T) {
	t.Run("round trip keeps tokens", func(t *testing.T) {
		file := usage.File{
			Version: usage.FormatVersion,
			Since:   "2026-01-01",
			Counts:  map[string]map[string]int{},
			Tokens: map[string]map[string]usage.Tokens{
				"HOME-dev-app": {"2026-02-01": {Sessions: 1, Requests: 2, Input: 3, CacheWrite: 4, CacheRead: 5, Output: 6, StartContext: 7}},
			},
		}

		data, err := file.Marshal()
		require.NoError(t, err)

		got, err := usage.Parse(data)
		require.NoError(t, err)
		assert.Equal(t, file, got)
	})
}
