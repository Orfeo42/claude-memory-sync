package guardrails_test

import (
	"testing"

	"claude-memory-sync/internal/guardrails"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func reservesNothing(string) bool {
	return false
}

func reservesFile(file string) bool {
	return file == "reserved-file.md"
}

func TestNormalizeFilename(t *testing.T) {
	t.Run("lowercases uppercase input", func(t *testing.T) {
		got, err := guardrails.NormalizeFilename("MyEntry.md", reservesNothing)
		require.NoError(t, err)
		assert.Equal(t, "myentry.md", got)
	})

	t.Run("converts underscores to dashes", func(t *testing.T) {
		got, err := guardrails.NormalizeFilename("my_entry_name.md", reservesNothing)
		require.NoError(t, err)
		assert.Equal(t, "my-entry-name.md", got)
	})

	t.Run("accepts an already normalized name", func(t *testing.T) {
		got, err := guardrails.NormalizeFilename("already-normalized.md", reservesNothing)
		require.NoError(t, err)
		assert.Equal(t, "already-normalized.md", got)
	})

	t.Run("rejects a name containing spaces", func(t *testing.T) {
		_, err := guardrails.NormalizeFilename("my entry.md", reservesNothing)
		require.Error(t, err)
		assert.ErrorIs(t, err, guardrails.ErrInvalidFilename)
	})

	t.Run("rejects a name missing the .md extension", func(t *testing.T) {
		_, err := guardrails.NormalizeFilename("my-entry", reservesNothing)
		require.Error(t, err)
		assert.ErrorIs(t, err, guardrails.ErrInvalidFilename)
	})

	t.Run("rejects a name with double dashes", func(t *testing.T) {
		_, err := guardrails.NormalizeFilename("my--entry.md", reservesNothing)
		require.Error(t, err)
		assert.ErrorIs(t, err, guardrails.ErrInvalidFilename)
	})

	t.Run("rejects a reserved name", func(t *testing.T) {
		_, err := guardrails.NormalizeFilename("reserved-file.md", reservesFile)
		require.Error(t, err)
		assert.ErrorIs(t, err, guardrails.ErrReservedFilename)
	})

	t.Run("rejects a name whose normalized form is reserved", func(t *testing.T) {
		_, err := guardrails.NormalizeFilename("Reserved_File.md", reservesFile)
		require.Error(t, err)
		assert.ErrorIs(t, err, guardrails.ErrReservedFilename)
	})
}

func TestNormalizeFilenameCase(t *testing.T) {
	t.Run("lowercases and converts underscores to dashes", func(t *testing.T) {
		assert.Equal(t, "feedback-x.md", guardrails.NormalizeFilenameCase("Feedback_X.md"))
	})

	t.Run("keeps a name the filename pattern would reject", func(t *testing.T) {
		assert.Equal(t, "v1.2-note.md", guardrails.NormalizeFilenameCase("v1.2_note.md"))
	})
}
