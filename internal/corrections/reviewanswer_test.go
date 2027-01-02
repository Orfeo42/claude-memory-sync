package corrections_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/corrections"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/habits"
)

const goodPattern = `{"name":" Guesses facts ","definition":"d","instead":"i","signs":["s"],"not_this":["n"],"why_not_covered":"w","cases":[2,1,2]}`

func TestPatternSchema(t *testing.T) {
	t.Run("bounds the case numbers and forbids unknown fields", func(t *testing.T) {
		got, err := corrections.PatternSchema(7)

		require.NoError(t, err)
		assert.Contains(t, got, `"additionalProperties":false`)
		assert.Contains(t, got, `"cases":{"type":"array","items":{"type":"integer","minimum":1,"maximum":7}}`)
		assert.Contains(t, got, `"required":["name","definition","instead","signs","not_this","why_not_covered","cases"]`)
	})
}

func TestDefineSchema(t *testing.T) {
	t.Run("limits the habit to the known ids", func(t *testing.T) {
		got, err := corrections.DefineSchema([]habits.Habit{{ID: "h-a"}, {ID: "h-b"}}, 3)

		require.NoError(t, err)
		assert.Contains(t, got, `"habit":{"type":"string","enum":["h-a","h-b"]}`)
		assert.Contains(t, got, `"maximum":3`)
		assert.Contains(t, got, `"additionalProperties":false`)
	})
}

func TestParsePatterns(t *testing.T) {
	t.Run("trims the texts and numbers the cases from zero", func(t *testing.T) {
		got, err := corrections.ParsePatterns(`{"patterns":[`+goodPattern+`]}`, 2)

		require.NoError(t, err)
		require.Len(t, got.Patterns, 1)
		assert.Equal(t, "Guesses facts", got.Patterns[0].Name)
		assert.Equal(t, "w", got.Patterns[0].Reason)
		assert.Equal(t, []int{0, 1}, got.Patterns[0].Cases)
	})

	t.Run("an empty list is an answer", func(t *testing.T) {
		got, err := corrections.ParsePatterns(`{"patterns":[]}`, 2)

		require.NoError(t, err)
		assert.Empty(t, got.Patterns)
		assert.Zero(t, got.Dropped)
	})

	rejected := func(t *testing.T, output string) {
		t.Helper()
		_, err := corrections.ParsePatterns(output, 2)

		require.ErrorIs(t, err, domain.ErrValidation)
	}
	dropped := func(t *testing.T, entry string) {
		t.Helper()
		got, err := corrections.ParsePatterns(`{"patterns":[`+entry+`,`+goodPattern+`]}`, 2)

		require.NoError(t, err)
		assert.Equal(t, 1, got.Dropped)
		require.Len(t, got.Patterns, 1)
		assert.Equal(t, "Guesses facts", got.Patterns[0].Name)
	}

	t.Run("prose is rejected", func(t *testing.T) {
		rejected(t, "prose")
	})

	t.Run("missing list is rejected", func(t *testing.T) {
		rejected(t, `{}`)
	})

	t.Run("unknown field is rejected", func(t *testing.T) {
		rejected(t, `{"patterns":[],"other":1}`)
	})

	t.Run("trailing text is rejected", func(t *testing.T) {
		rejected(t, `{"patterns":[]} x`)
	})

	t.Run("a pattern with unknown number is dropped", func(t *testing.T) {
		dropped(t, strings.Replace(goodPattern, "[2,1,2]", "[3]", 1))
	})

	t.Run("a pattern with empty name is dropped", func(t *testing.T) {
		dropped(t, strings.Replace(goodPattern, " Guesses facts ", "  ", 1))
	})

	t.Run("a pattern with empty definition is dropped", func(t *testing.T) {
		dropped(t, strings.Replace(goodPattern, `"definition":"d"`, `"definition":""`, 1))
	})

	t.Run("a pattern with empty instead is dropped", func(t *testing.T) {
		dropped(t, strings.Replace(goodPattern, `"instead":"i"`, `"instead":" "`, 1))
	})

	t.Run("a pattern with empty sign is dropped", func(t *testing.T) {
		dropped(t, strings.Replace(goodPattern, `["s"]`, `[""]`, 1))
	})

	t.Run("a pattern with long name is dropped", func(t *testing.T) {
		dropped(t, strings.Replace(goodPattern, " Guesses facts ", strings.Repeat("a", 101), 1))
	})

	t.Run("a pattern with long definition is dropped", func(t *testing.T) {
		dropped(t, strings.Replace(goodPattern, `"definition":"d"`, `"definition":"`+strings.Repeat("a", 4001)+`"`, 1))
	})

	t.Run("a pattern with long instead is dropped", func(t *testing.T) {
		dropped(t, strings.Replace(goodPattern, `"instead":"i"`, `"instead":"`+strings.Repeat("a", 2001)+`"`, 1))
	})

	t.Run("a pattern with long reason is dropped", func(t *testing.T) {
		dropped(t, strings.Replace(goodPattern, `"why_not_covered":"w"`, `"why_not_covered":"`+strings.Repeat("a", 2001)+`"`, 1))
	})

	t.Run("a pattern with too many signs is dropped", func(t *testing.T) {
		dropped(t, strings.Replace(goodPattern, `["s"]`, `[`+strings.Repeat(`"s",`, 20)+`"s"]`, 1))
	})

	t.Run("a pattern with long entry is dropped", func(t *testing.T) {
		dropped(t, strings.Replace(goodPattern, `["n"]`, `["`+strings.Repeat("a", 1001)+`"]`, 1))
	})

	t.Run("a pattern with a NUL character is dropped", func(t *testing.T) {
		dropped(t, strings.Replace(goodPattern, `"instead":"i"`, `"instead":"i\u0000"`, 1))
	})
}

func TestParseDefinitions(t *testing.T) {
	habitA, habitB := "h-a", "h-b"
	list := []habits.Habit{
		{ID: habitA, Name: "Alpha", Definition: "d", Instead: "i", Signs: []string{"s"}, NotThis: []string{"n"}},
		{ID: habitB, Name: "Beta"},
	}
	open := []habits.Suggestion{{Status: habits.SuggestionPending, NewSuggestion: habits.NewSuggestion{Kind: habits.SuggestionDefinition, HabitID: &habitB}}}
	moved := []habits.Case{{ID: "c1"}, {ID: "c2"}}
	change := `{"habit":"h-a","name":"Alpha","definition":"clearer","instead":"i","signs":["s"],"not_this":["n"],"reason":" why ","cases":[2]}`

	t.Run("makes a definition suggestion", func(t *testing.T) {
		got, err := corrections.ParseDefinitions(`{"changes":[`+change+`]}`, list, open, moved)

		require.NoError(t, err)
		assert.Equal(t, []habits.NewSuggestion{{
			Kind: habits.SuggestionDefinition, HabitID: &habitA,
			HabitText: habits.HabitText{Name: "Alpha", Definition: "clearer", Instead: "i", Signs: []string{"s"}, NotThis: []string{"n"}},
			Reason:    "why", CaseIDs: []string{"c2"}, RunsFound: 1,
		}}, got.Suggestions)
		assert.Zero(t, got.Dropped)
	})

	t.Run("drops a change equal to the current texts", func(t *testing.T) {
		got, err := corrections.ParseDefinitions(`{"changes":[`+strings.Replace(change, "clearer", " d ", 1)+`]}`, list, open, moved)

		require.NoError(t, err)
		assert.Empty(t, got.Suggestions)
		assert.Zero(t, got.Dropped)
	})

	rejected := func(t *testing.T, output string) {
		t.Helper()
		_, err := corrections.ParseDefinitions(output, list, open, moved)

		require.ErrorIs(t, err, domain.ErrValidation)
	}
	dropped := func(t *testing.T, entry string) {
		t.Helper()
		got, err := corrections.ParseDefinitions(`{"changes":[`+entry+`,`+change+`]}`, list, open, moved)

		require.NoError(t, err)
		assert.Equal(t, 1, got.Dropped)
		require.Len(t, got.Suggestions, 1)
		assert.Equal(t, "clearer", got.Suggestions[0].Definition)
	}

	t.Run("prose is rejected", func(t *testing.T) {
		rejected(t, "prose")
	})

	t.Run("missing list is rejected", func(t *testing.T) {
		rejected(t, `{}`)
	})

	t.Run("unknown field is rejected", func(t *testing.T) {
		rejected(t, `{"changes":[],"other":1}`)
	})

	t.Run("an entry with an unknown habit is dropped", func(t *testing.T) {
		dropped(t, strings.Replace(change, "h-a", "h-x", 1))
	})

	t.Run("an entry with an open habit is dropped", func(t *testing.T) {
		dropped(t, strings.Replace(change, "h-a", "h-b", 1))
	})

	t.Run("an entry with an unknown number is dropped", func(t *testing.T) {
		dropped(t, strings.Replace(change, "[2]", "[3]", 1))
	})

	t.Run("an entry with an empty text is dropped", func(t *testing.T) {
		dropped(t, strings.Replace(change, "clearer", "", 1))
	})

	t.Run("an entry with an empty instead is dropped", func(t *testing.T) {
		dropped(t, strings.Replace(change, `"instead":"i"`, `"instead":""`, 1))
	})

	t.Run("an entry with a too long reason is dropped", func(t *testing.T) {
		dropped(t, strings.Replace(change, " why ", strings.Repeat("a", 2001), 1))
	})

	t.Run("a repeated habit is dropped", func(t *testing.T) {
		got, err := corrections.ParseDefinitions(`{"changes":[`+change+`,`+change+`]}`, list, open, moved)

		require.NoError(t, err)
		assert.Equal(t, 1, got.Dropped)
		assert.Len(t, got.Suggestions, 1)
	})
}
