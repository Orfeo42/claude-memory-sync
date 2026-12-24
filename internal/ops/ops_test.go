package ops

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/layout"
)

func TestParse(t *testing.T) {
	t.Run("single FILE", func(t *testing.T) {
		input := "===FILE: notes.md===\nhello\nworld\n===END===\n"

		result, err := Parse(strings.NewReader(input))

		require.NoError(t, err)
		require.Len(t, result.Files, 1)
		assert.Equal(t, "notes.md", result.Files[0].Name)
		assert.Equal(t, "hello\nworld\n", string(result.Files[0].Content))
		assert.False(t, result.Nothing)
	})

	t.Run("multiple FILE", func(t *testing.T) {
		input := "===FILE: a.md===\ncontent a\n===END===\n===FILE: b.md===\ncontent b\n===END===\n"

		result, err := Parse(strings.NewReader(input))

		require.NoError(t, err)
		require.Len(t, result.Files, 2)
		assert.Equal(t, "a.md", result.Files[0].Name)
		assert.Equal(t, "content a\n", string(result.Files[0].Content))
		assert.Equal(t, "b.md", result.Files[1].Name)
		assert.Equal(t, "content b\n", string(result.Files[1].Content))
	})

	t.Run("DELETE", func(t *testing.T) {
		input := "===DELETE: old-notes.md===\n"

		result, err := Parse(strings.NewReader(input))

		require.NoError(t, err)
		require.Len(t, result.Deletes, 1)
		assert.Equal(t, "old-notes.md", result.Deletes[0])
	})

	t.Run("PROPOSAL with slash path", func(t *testing.T) {
		input := "===PROPOSAL: " + layout.Rule("x.md") + "===\nproposed content\n===END===\n"

		result, err := Parse(strings.NewReader(input))

		require.NoError(t, err)
		require.Len(t, result.Proposals, 1)
		assert.Equal(t, layout.Rule("x.md"), result.Proposals[0].Name)
		assert.Equal(t, "proposed content\n", string(result.Proposals[0].Content))
	})

	t.Run("mixed ops with chatter lines", func(t *testing.T) {
		input := "Sure, here are the changes:\n" +
			"===FILE: a.md===\n" +
			"content a\n" +
			"===END===\n" +
			"Some commentary in between.\n" +
			"===DELETE: b.md===\n" +
			"===PROPOSAL: c/d.md===\n" +
			"proposed\n" +
			"===END===\n" +
			"Done.\n"

		result, err := Parse(strings.NewReader(input))

		require.NoError(t, err)
		require.Len(t, result.Files, 1)
		assert.Equal(t, "a.md", result.Files[0].Name)
		require.Len(t, result.Deletes, 1)
		assert.Equal(t, "b.md", result.Deletes[0])
		require.Len(t, result.Proposals, 1)
		assert.Equal(t, "c/d.md", result.Proposals[0].Name)
	})

	t.Run("NOTHING alone", func(t *testing.T) {
		input := "  \nNOTHING\n  \n"

		result, err := Parse(strings.NewReader(input))

		require.NoError(t, err)
		assert.True(t, result.Nothing)
		assert.Empty(t, result.Files)
		assert.Empty(t, result.Deletes)
		assert.Empty(t, result.Proposals)
	})

	t.Run("NOTHING alongside ops", func(t *testing.T) {
		input := "NOTHING\n===FILE: a.md===\ncontent\n===END===\n"

		result, err := Parse(strings.NewReader(input))

		require.NoError(t, err)
		assert.False(t, result.Nothing)
		require.Len(t, result.Files, 1)
		assert.Equal(t, "a.md", result.Files[0].Name)
	})

	t.Run("unterminated FILE returns ErrUnterminatedBlock", func(t *testing.T) {
		input := "===FILE: a.md===\ncontent without end\n"

		_, err := Parse(strings.NewReader(input))

		require.Error(t, err)
		assert.ErrorIs(t, err, ErrUnterminatedBlock)
	})

	t.Run("empty name returns ErrEmptyOpName", func(t *testing.T) {
		input := "===FILE: ===\ncontent\n===END===\n"

		_, err := Parse(strings.NewReader(input))

		require.Error(t, err)
		assert.ErrorIs(t, err, ErrEmptyOpName)
	})

	t.Run("content verbatim preservation including blank lines", func(t *testing.T) {
		input := "===FILE: a.md===\nfirst line\n\nthird line\n===END===\n"

		result, err := Parse(strings.NewReader(input))

		require.NoError(t, err)
		require.Len(t, result.Files, 1)
		assert.Equal(t, "first line\n\nthird line\n", string(result.Files[0].Content))
	})

	t.Run("header with one source", func(t *testing.T) {
		input := "===FILE: n.md FROM: a.md===\ncontent\n===END===\n"

		result, err := Parse(strings.NewReader(input))

		require.NoError(t, err)
		require.Len(t, result.Files, 1)
		assert.Equal(t, "n.md", result.Files[0].Name)
		assert.Equal(t, []string{"a.md"}, result.Files[0].Sources)
	})

	t.Run("header with two sources and extra spaces", func(t *testing.T) {
		input := "===FILE: n.md FROM: a.md ,  b.md===\ncontent\n===END===\n"

		result, err := Parse(strings.NewReader(input))

		require.NoError(t, err)
		require.Len(t, result.Files, 1)
		assert.Equal(t, "n.md", result.Files[0].Name)
		assert.Equal(t, []string{"a.md", "b.md"}, result.Files[0].Sources)
	})

	t.Run("header without FROM has empty sources", func(t *testing.T) {
		input := "===FILE: n.md===\ncontent\n===END===\n"

		result, err := Parse(strings.NewReader(input))

		require.NoError(t, err)
		require.Len(t, result.Files, 1)
		assert.Equal(t, "n.md", result.Files[0].Name)
		assert.Equal(t, []string{}, result.Files[0].Sources)
	})

	t.Run("header with nothing after FROM has empty sources", func(t *testing.T) {
		input := "===FILE: n.md FROM: ===\ncontent\n===END===\n"

		result, err := Parse(strings.NewReader(input))

		require.NoError(t, err)
		require.Len(t, result.Files, 1)
		assert.Equal(t, "n.md", result.Files[0].Name)
		assert.Equal(t, []string{}, result.Files[0].Sources)
	})

	t.Run("PROPOSAL header with FROM", func(t *testing.T) {
		input := "===PROPOSAL: c/d.md FROM: a.md, b.md===\ncontent\n===END===\n"

		result, err := Parse(strings.NewReader(input))

		require.NoError(t, err)
		require.Len(t, result.Proposals, 1)
		assert.Equal(t, "c/d.md", result.Proposals[0].Name)
		assert.Equal(t, []string{"a.md", "b.md"}, result.Proposals[0].Sources)
	})

	t.Run("empty name before FROM returns ErrEmptyOpName", func(t *testing.T) {
		input := "===FILE:  FROM: a.md===\ncontent\n===END===\n"

		_, err := Parse(strings.NewReader(input))

		require.ErrorIs(t, err, ErrEmptyOpName)
	})

	t.Run("COVERED", func(t *testing.T) {
		result, err := Parse(strings.NewReader("===COVERED: dup.md BY: keeper.md===\n"))

		require.NoError(t, err)
		assert.Equal(t, []CoveredOp{{Name: "dup.md", By: "keeper.md"}}, result.Covered)
		assert.False(t, result.Nothing)
	})

	t.Run("COVERED without BY is ignored", func(t *testing.T) {
		result, err := Parse(strings.NewReader("===COVERED: dup.md===\n"))

		require.NoError(t, err)
		assert.Empty(t, result.Covered)
	})

	t.Run("COVERED with empty BY is ignored", func(t *testing.T) {
		result, err := Parse(strings.NewReader("===COVERED: dup.md BY: ===\n"))

		require.NoError(t, err)
		assert.Empty(t, result.Covered)
	})

	t.Run("COVERED with empty name is ignored", func(t *testing.T) {
		result, err := Parse(strings.NewReader("===COVERED:  BY: keeper.md===\n"))

		require.NoError(t, err)
		assert.Empty(t, result.Covered)
	})

	t.Run("NOTHING alongside COVERED", func(t *testing.T) {
		result, err := Parse(strings.NewReader("NOTHING\n===COVERED: dup.md BY: keeper.md===\n"))

		require.NoError(t, err)
		assert.False(t, result.Nothing)
		assert.Len(t, result.Covered, 1)
	})

	t.Run("COVERED alongside file blocks", func(t *testing.T) {
		result, err := Parse(strings.NewReader("===FILE: a.md===\ncontent\n===END===\n===COVERED: dup.md BY: a.md===\n"))

		require.NoError(t, err)
		assert.Len(t, result.Files, 1)
		assert.Equal(t, []CoveredOp{{Name: "dup.md", By: "a.md"}}, result.Covered)
	})
}
