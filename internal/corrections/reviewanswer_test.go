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
		require.Len(t, got, 1)
		assert.Equal(t, "Guesses facts", got[0].Name)
		assert.Equal(t, "w", got[0].Reason)
		assert.Equal(t, []int{0, 1}, got[0].Cases)
	})

	t.Run("an empty list is an answer", func(t *testing.T) {
		got, err := corrections.ParsePatterns(`{"patterns":[]}`, 2)

		require.NoError(t, err)
		assert.Empty(t, got)
	})

	invalid := map[string]string{
		"prose":            "prose",
		"missing list":     `{}`,
		"unknown field":    `{"patterns":[],"other":1}`,
		"trailing text":    `{"patterns":[]} x`,
		"unknown number":   `{"patterns":[` + strings.Replace(goodPattern, "[2,1,2]", "[3]", 1) + `]}`,
		"empty name":       `{"patterns":[` + strings.Replace(goodPattern, " Guesses facts ", "  ", 1) + `]}`,
		"empty definition": `{"patterns":[` + strings.Replace(goodPattern, `"definition":"d"`, `"definition":""`, 1) + `]}`,
		"empty instead":    `{"patterns":[` + strings.Replace(goodPattern, `"instead":"i"`, `"instead":""`, 1) + `]}`,
		"empty sign":       `{"patterns":[` + strings.Replace(goodPattern, `["s"]`, `[""]`, 1) + `]}`,
		"long name":        `{"patterns":[` + strings.Replace(goodPattern, " Guesses facts ", strings.Repeat("a", 101), 1) + `]}`,
		"long definition":  `{"patterns":[` + strings.Replace(goodPattern, `"definition":"d"`, `"definition":"`+strings.Repeat("a", 4001)+`"`, 1) + `]}`,
		"long instead":     `{"patterns":[` + strings.Replace(goodPattern, `"instead":"i"`, `"instead":"`+strings.Repeat("a", 2001)+`"`, 1) + `]}`,
		"long reason":      `{"patterns":[` + strings.Replace(goodPattern, `"why_not_covered":"w"`, `"why_not_covered":"`+strings.Repeat("a", 2001)+`"`, 1) + `]}`,
		"too many signs":   `{"patterns":[` + strings.Replace(goodPattern, `["s"]`, `[`+strings.Repeat(`"s",`, 20)+`"s"]`, 1) + `]}`,
		"long entry":       `{"patterns":[` + strings.Replace(goodPattern, `["n"]`, `["`+strings.Repeat("a", 1001)+`"]`, 1) + `]}`,
		"a NUL character":  `{"patterns":[` + strings.Replace(goodPattern, `"instead":"i"`, `"instead":"i\u0000"`, 1) + `]}`,
	}
	for name, output := range invalid {
		t.Run(name+" is rejected", func(t *testing.T) {
			_, err := corrections.ParsePatterns(output, 2)

			require.ErrorIs(t, err, domain.ErrValidation)
		})
	}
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
		}}, got)
	})

	t.Run("drops a change equal to the current texts", func(t *testing.T) {
		got, err := corrections.ParseDefinitions(`{"changes":[`+strings.Replace(change, "clearer", " d ", 1)+`]}`, list, open, moved)

		require.NoError(t, err)
		assert.Empty(t, got)
	})

	invalid := map[string]string{
		"prose":           "prose",
		"missing list":    `{}`,
		"unknown field":   `{"changes":[],"other":1}`,
		"unknown habit":   `{"changes":[` + strings.Replace(change, "h-a", "h-x", 1) + `]}`,
		"open habit":      `{"changes":[` + strings.Replace(change, "h-a", "h-b", 1) + `]}`,
		"repeated habit":  `{"changes":[` + change + `,` + change + `]}`,
		"unknown number":  `{"changes":[` + strings.Replace(change, "[2]", "[3]", 1) + `]}`,
		"empty text":      `{"changes":[` + strings.Replace(change, "clearer", "", 1) + `]}`,
		"too long reason": `{"changes":[` + strings.Replace(change, " why ", strings.Repeat("a", 2001), 1) + `]}`,
	}
	for name, output := range invalid {
		t.Run(name+" is rejected", func(t *testing.T) {
			_, err := corrections.ParseDefinitions(output, list, open, moved)

			require.ErrorIs(t, err, domain.ErrValidation)
		})
	}
}
