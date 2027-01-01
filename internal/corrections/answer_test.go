package corrections_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/corrections"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/habits"
)

func twoHabits() []habits.Habit {
	return []habits.Habit{{ID: "h-a"}, {ID: "h-b"}}
}

func sortedError(t *testing.T, output string, count int) {
	t.Helper()
	_, err := corrections.ParseSorted(output, twoHabits(), count)
	require.ErrorIs(t, err, domain.ErrValidation)
}

func TestMarkSchema(t *testing.T) {
	t.Run("limits the numbers to the count", func(t *testing.T) {
		got, err := corrections.MarkSchema(3)

		require.NoError(t, err)
		assert.JSONEq(t, `{"type":"object","additionalProperties":false,"required":["corrections"],"properties":{`+
			`"corrections":{"type":"array","items":{"type":"integer","minimum":1,"maximum":3}}}}`, got)
	})
}

func TestSortSchema(t *testing.T) {
	t.Run("builds the choices from the habit ids", func(t *testing.T) {
		got, err := corrections.SortSchema(twoHabits(), 2)

		require.NoError(t, err)
		assert.JSONEq(t, `{"type":"object","additionalProperties":false,"required":["moments"],"properties":{`+
			`"moments":{"type":"array","items":{"type":"object","additionalProperties":false,"required":["number","habit","second"],`+
			`"properties":{"number":{"type":"integer","minimum":1,"maximum":2},`+
			`"habit":{"type":"string","enum":["h-a","h-b","none","not_correction"]},`+
			`"second":{"type":"string","enum":["h-a","h-b","none"]}}}}}}`, got)
	})
}

func TestParseMarks(t *testing.T) {
	t.Run("gives sorted unique positions", func(t *testing.T) {
		got, err := corrections.ParseMarks(`{"corrections":[3,1,3]}`, 3)

		require.NoError(t, err)
		assert.Equal(t, []int{0, 2}, got)
	})

	t.Run("accepts no corrections", func(t *testing.T) {
		got, err := corrections.ParseMarks(`{"corrections":[]}`, 3)

		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("rejects zero", func(t *testing.T) {
		_, err := corrections.ParseMarks(`{"corrections":[0]}`, 3)

		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("rejects a number above the count", func(t *testing.T) {
		_, err := corrections.ParseMarks(`{"corrections":[4]}`, 3)

		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("rejects a missing list", func(t *testing.T) {
		_, err := corrections.ParseMarks(`{}`, 3)

		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("rejects trailing text", func(t *testing.T) {
		_, err := corrections.ParseMarks(`{"corrections":[]} x`, 3)

		require.ErrorIs(t, err, domain.ErrValidation)
	})
}

func TestParseSorted(t *testing.T) {
	first, second := "h-a", "h-b"

	t.Run("returns one result per moment in order", func(t *testing.T) {
		got, err := corrections.ParseSorted(`{"moments":[`+
			`{"number":3,"habit":"none","second":"none"},`+
			`{"number":1,"habit":"h-a","second":"h-b"},`+
			`{"number":2,"habit":"not_correction","second":"h-b"},`+
			`{"number":4,"habit":"h-b","second":"h-b"}]}`, twoHabits(), 4)

		require.NoError(t, err)
		assert.Equal(t, []corrections.Sorted{
			{HabitID: &first, SecondHabitID: &second, Verdict: habits.VerdictCounted},
			{Verdict: habits.VerdictNotCorrection},
			{Verdict: habits.VerdictCounted},
			{HabitID: &second, Verdict: habits.VerdictCounted},
		}, got)
	})

	t.Run("rejects a missing moment", func(t *testing.T) {
		sortedError(t, `{"moments":[{"number":1,"habit":"h-a","second":"none"}]}`, 2)
	})

	t.Run("rejects a repeated number", func(t *testing.T) {
		sortedError(t, `{"moments":[{"number":1,"habit":"h-a","second":"none"},{"number":1,"habit":"h-a","second":"none"}]}`, 2)
	})

	t.Run("rejects an unknown number", func(t *testing.T) {
		sortedError(t, `{"moments":[{"number":2,"habit":"h-a","second":"none"}]}`, 1)
	})

	t.Run("rejects an unknown habit", func(t *testing.T) {
		sortedError(t, `{"moments":[{"number":1,"habit":"h-c","second":"none"}]}`, 1)
	})

	t.Run("rejects an unknown second habit", func(t *testing.T) {
		sortedError(t, `{"moments":[{"number":1,"habit":"h-a","second":"not_correction"}]}`, 1)
	})

	t.Run("rejects text that is not JSON", func(t *testing.T) {
		sortedError(t, `nothing`, 1)
	})
}
