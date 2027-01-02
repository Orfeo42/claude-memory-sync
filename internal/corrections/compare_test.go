package corrections_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/corrections"
	"claude-memory-sync/internal/habits"
)

func pattern(name string, cases ...int) corrections.Pattern {
	return corrections.Pattern{HabitText: habits.HabitText{Name: name}, Reason: "why " + name, Cases: cases}
}

func TestSharedPatterns(t *testing.T) {
	cases := reviewCases(20)

	t.Run("two runs with the same cases give one suggestion", func(t *testing.T) {
		got := corrections.SharedPatterns([][]corrections.Pattern{
			{pattern("First", 0, 1, 2, 3, 4)}, {pattern("Second", 0, 1, 2, 3, 4)}, nil,
		}, nil, nil, cases)

		require.Len(t, got, 1)
		assert.Equal(t, habits.SuggestionNew, got[0].Kind)
		assert.Equal(t, "First", got[0].Name)
		assert.Equal(t, "why First", got[0].Reason)
		assert.Equal(t, []string{"c1", "c2", "c3", "c4", "c5"}, got[0].CaseIDs)
		assert.Equal(t, 2, got[0].RunsFound)
		assert.Nil(t, got[0].HabitID)
	})

	t.Run("an overlap of half the smaller list is the same pattern", func(t *testing.T) {
		got := corrections.SharedPatterns([][]corrections.Pattern{
			{pattern("A", 0, 1, 2, 3, 4, 5, 6, 7, 8, 9)}, {pattern("B", 0, 1, 2, 3, 4, 10, 11, 12, 13, 14)}, nil,
		}, nil, nil, cases)

		require.Len(t, got, 1)
		assert.Len(t, got[0].CaseIDs, 5)
	})

	t.Run("less than half is not", func(t *testing.T) {
		got := corrections.SharedPatterns([][]corrections.Pattern{
			{pattern("A", 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10)}, {pattern("B", 0, 1, 2, 3, 4, 11, 12, 13, 14, 15, 16)}, nil,
		}, nil, nil, cases)

		assert.Empty(t, got)
	})

	t.Run("two patterns of one run are never one group", func(t *testing.T) {
		got := corrections.SharedPatterns([][]corrections.Pattern{
			{pattern("A", 0, 1, 2, 3, 4), pattern("B", 0, 1, 2, 3, 4)}, nil, nil,
		}, nil, nil, cases)

		assert.Empty(t, got)
	})

	t.Run("a pattern joins only the group with the best overlap", func(t *testing.T) {
		got := corrections.SharedPatterns([][]corrections.Pattern{
			{pattern("Best", 0, 1, 2, 3, 4)}, {pattern("Worse", 0, 1, 2, 5, 6), pattern("Same", 0, 1, 2, 3, 4)}, {pattern("Third", 0, 1, 2, 3, 4)},
		}, nil, nil, cases)

		require.Len(t, got, 1)
		assert.Equal(t, 3, got[0].RunsFound)
		assert.Len(t, got[0].CaseIDs, 5)
	})

	t.Run("a case named by one pattern only is left out", func(t *testing.T) {
		got := corrections.SharedPatterns([][]corrections.Pattern{
			{pattern("A", 0, 1, 2, 3, 4, 5)}, {pattern("B", 0, 1, 2, 3, 4)}, nil,
		}, nil, nil, cases)

		require.Len(t, got, 1)
		assert.Len(t, got[0].CaseIDs, 5)
	})

	t.Run("fewer than five shared cases are dropped", func(t *testing.T) {
		got := corrections.SharedPatterns([][]corrections.Pattern{
			{pattern("A", 0, 1, 2, 3)}, {pattern("B", 0, 1, 2, 3)}, nil,
		}, nil, nil, cases)

		assert.Empty(t, got)
	})

	t.Run("fewer than three sessions are dropped", func(t *testing.T) {
		two := []int{0, 1, 3, 4, 6}
		got := corrections.SharedPatterns([][]corrections.Pattern{
			{pattern("A", two...)}, {pattern("B", two...)}, nil,
		}, nil, nil, cases)

		assert.Empty(t, got)
	})

	t.Run("the texts come from the most shared pattern and a tie from the lower run", func(t *testing.T) {
		got := corrections.SharedPatterns([][]corrections.Pattern{
			{pattern("Narrow", 0, 1, 2, 3, 4)}, {pattern("Central", 0, 1, 2, 3, 4, 5, 6)}, {pattern("Other", 2, 3, 4, 5, 6)},
		}, nil, nil, cases)

		require.Len(t, got, 1)
		assert.Equal(t, "Central", got[0].Name)
		assert.Len(t, got[0].CaseIDs, 7)

		tie := corrections.SharedPatterns([][]corrections.Pattern{
			nil, {pattern("Lower", 0, 1, 2, 3, 4)}, {pattern("Higher", 0, 1, 2, 3, 4)},
		}, nil, nil, cases)

		require.Len(t, tie, 1)
		assert.Equal(t, "Lower", tie[0].Name)
	})

	t.Run("the name of an existing habit is dropped", func(t *testing.T) {
		got := corrections.SharedPatterns([][]corrections.Pattern{
			{pattern("guesses FACTS", 0, 1, 2, 3, 4)}, {pattern("x", 0, 1, 2, 3, 4)}, nil,
		}, []habits.Habit{{Name: "Guesses facts"}}, nil, cases)

		assert.Empty(t, got)
	})

	same := func(name string, list []habits.Habit, suggestions []habits.Suggestion) []habits.NewSuggestion {
		return corrections.SharedPatterns([][]corrections.Pattern{
			{pattern(name, 0, 1, 2, 3, 4)}, {pattern(name, 0, 1, 2, 3, 4)}, nil,
		}, list, suggestions, cases)
	}
	suggested := func(kind habits.SuggestionKind, status habits.SuggestionStatus) []habits.Suggestion {
		return []habits.Suggestion{{Status: status, NewSuggestion: habits.NewSuggestion{Kind: kind, HabitText: habits.HabitText{Name: "Guesses facts"}}}}
	}

	t.Run("a name that matches only the id of a renamed habit is kept", func(t *testing.T) {
		assert.Len(t, same("guesses-facts", []habits.Habit{{ID: "guesses-facts", Name: "Renamed"}}, nil), 1)
	})

	t.Run("the current title of a habit in another case is dropped", func(t *testing.T) {
		assert.Empty(t, same("  RENAMED ", []habits.Habit{{ID: "guesses-facts", Name: "Renamed"}}, nil))
	})

	t.Run("the name of a pending new suggestion is dropped", func(t *testing.T) {
		assert.Empty(t, same("guesses FACTS", nil, suggested(habits.SuggestionNew, habits.SuggestionPending)))
	})

	t.Run("the name of a rejected new suggestion is dropped", func(t *testing.T) {
		assert.Empty(t, same("guesses FACTS", nil, suggested(habits.SuggestionNew, habits.SuggestionRejected)))
	})

	t.Run("the name of an approved new suggestion is kept", func(t *testing.T) {
		assert.Len(t, same("Guesses facts", nil, suggested(habits.SuggestionNew, habits.SuggestionApproved)), 1)
	})

	t.Run("the name of a definition suggestion is kept", func(t *testing.T) {
		assert.Len(t, same("Guesses facts", nil, suggested(habits.SuggestionDefinition, habits.SuggestionPending)), 1)
	})

	t.Run("an empty name is dropped", func(t *testing.T) {
		assert.Empty(t, same("   ", nil, nil))
	})

	t.Run("two patterns with the same name give one suggestion", func(t *testing.T) {
		got := corrections.SharedPatterns([][]corrections.Pattern{
			{pattern("Same", 0, 1, 2, 3, 4), pattern("SAME", 5, 6, 7, 8, 9)},
			{pattern("Same", 0, 1, 2, 3, 4), pattern("SAME", 5, 6, 7, 8, 9)},
			nil,
		}, nil, nil, cases)

		require.Len(t, got, 1)
		assert.Equal(t, []string{"c1", "c2", "c3", "c4", "c5"}, got[0].CaseIDs)
	})
}
