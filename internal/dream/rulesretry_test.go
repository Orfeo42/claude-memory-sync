package dream

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRulesRetry(t *testing.T) {
	t.Run("a missing file means no topics", func(t *testing.T) {
		got, err := LoadRulesRetry(filepath.Join(t.TempDir(), RulesRetryFile))
		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("topics round trip sorted and without duplicates", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "state", RulesRetryFile)

		require.NoError(t, SaveRulesRetry(path, []string{"tooling", "alpha", "tooling"}))

		got, err := LoadRulesRetry(path)
		require.NoError(t, err)
		assert.Equal(t, []string{"alpha", "tooling"}, got)
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.JSONEq(t, `{"topics":["alpha","tooling"]}`, string(raw))
		assert.NoFileExists(t, path+rulesRetrySuffix)
	})

	t.Run("an empty list is stored as an empty array", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), RulesRetryFile)

		require.NoError(t, SaveRulesRetry(path, nil))

		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.JSONEq(t, `{"topics":[]}`, string(raw))
	})

	t.Run("a corrupt file is an error", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), RulesRetryFile)
		require.NoError(t, os.WriteFile(path, []byte("{nope"), 0o600))

		_, err := LoadRulesRetry(path)

		require.Error(t, err)
	})
}
