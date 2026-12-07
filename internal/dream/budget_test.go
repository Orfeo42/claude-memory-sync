package dream

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const indexTestMaxBytes = 18000

func TestArchiveCap(t *testing.T) {
	t.Run("percent of entries", func(t *testing.T) {
		assert.Equal(t, 5, ArchiveCap(50, 10))
	})

	t.Run("at least one", func(t *testing.T) {
		assert.Equal(t, 1, ArchiveCap(3, 10))
	})

	t.Run("zero entries", func(t *testing.T) {
		assert.Equal(t, 1, ArchiveCap(0, 10))
	})
}

func TestCheckIndex(t *testing.T) {
	writeIndex := func(t *testing.T, content string) string {
		t.Helper()
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "MEMORY.md"), []byte(content), 0o600))
		return dir
	}

	t.Run("missing index", func(t *testing.T) {
		budget, err := CheckIndex(t.TempDir(), indexTestMaxBytes)
		require.NoError(t, err)
		assert.Equal(t, IndexBudget{}, budget)
	})

	t.Run("within budget", func(t *testing.T) {
		budget, err := CheckIndex(writeIndex(t, "a\nb\nc"), indexTestMaxBytes)
		require.NoError(t, err)
		assert.Equal(t, IndexBudget{Lines: 3, Bytes: 5}, budget)
	})

	t.Run("over lines", func(t *testing.T) {
		budget, err := CheckIndex(writeIndex(t, strings.Repeat("x\n", IndexMaxLines+1)), indexTestMaxBytes)
		require.NoError(t, err)
		assert.Equal(t, IndexMaxLines+1, budget.Lines)
		assert.True(t, budget.Over)
	})

	t.Run("exactly at lines limit", func(t *testing.T) {
		budget, err := CheckIndex(writeIndex(t, strings.Repeat("x\n", IndexMaxLines)), indexTestMaxBytes)
		require.NoError(t, err)
		assert.False(t, budget.Over)
	})

	t.Run("over bytes", func(t *testing.T) {
		budget, err := CheckIndex(writeIndex(t, strings.Repeat("x", indexTestMaxBytes+1)), indexTestMaxBytes)
		require.NoError(t, err)
		assert.Equal(t, 1, budget.Lines)
		assert.True(t, budget.Over)
	})
}
