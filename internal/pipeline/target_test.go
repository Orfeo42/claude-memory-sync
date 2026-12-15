package pipeline

import (
	"testing"

	"claude-memory-sync/internal/layout"

	"claude-memory-sync/internal/domain"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateTarget(t *testing.T) {
	t.Run("accepts instructions file", func(t *testing.T) {
		require.NoError(t, ValidateTarget(layout.Instructions()))
	})

	t.Run("accepts markdown rule", func(t *testing.T) {
		require.NoError(t, ValidateTarget(layout.Rule("go.md")))
	})

	t.Run("rejects non markdown rule", func(t *testing.T) {
		require.ErrorIs(t, ValidateTarget(layout.Rule("go.txt")), domain.ErrValidation)
	})

	t.Run("accepts skill file", func(t *testing.T) {
		require.NoError(t, ValidateTarget(layout.SkillFile("foo", "run.sh")))
	})

	t.Run("accepts agent file", func(t *testing.T) {
		require.NoError(t, ValidateTarget(layout.Agent("impl.md")))
	})

	t.Run("accepts project memory entry", func(t *testing.T) {
		require.NoError(t, ValidateTarget(layout.Note("p", "note.md")))
	})

	t.Run("rejects project non markdown entry", func(t *testing.T) {
		require.ErrorIs(t, ValidateTarget(layout.Note("p", "note.txt")), domain.ErrValidation)
	})

	t.Run("rejects nested project memory path", func(t *testing.T) {
		require.ErrorIs(t, ValidateTarget(layout.NotesDir("p")+"/sub/note.md"), domain.ErrValidation)
	})

	t.Run("rejects empty path", func(t *testing.T) {
		require.ErrorIs(t, ValidateTarget(""), domain.ErrValidation)
	})

	t.Run("rejects traversal", func(t *testing.T) {
		require.ErrorIs(t, ValidateTarget(layout.RulesDir()+"/../../x.md"), domain.ErrValidation)
	})

	t.Run("rejects absolute path", func(t *testing.T) {
		require.ErrorIs(t, ValidateTarget("/"+layout.Rule("x.md")), domain.ErrValidation)
	})

	t.Run("rejects unclean path", func(t *testing.T) {
		require.ErrorIs(t, ValidateTarget(layout.RulesDir()+"//x.md"), domain.ErrValidation)
	})

	t.Run("rejects path outside whitelist", func(t *testing.T) {
		err := ValidateTarget("other/x.md")
		require.ErrorIs(t, err, domain.ErrValidation)
		assert.Contains(t, err.Error(), "not in an allowed location")
	})
}
