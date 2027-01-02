package corrections_test

import (
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/corrections"
	"claude-memory-sync/internal/habits"
)

func reviewCases(count int) []habits.Case {
	habitID := "h-a"
	cases := make([]habits.Case, count)
	for i := range cases {
		cases[i] = habits.Case{ID: "c" + strconv.Itoa(i+1), NewCase: habits.NewCase{
			Moment:  habits.Moment{Machine: "m", Project: "p", Session: "s" + strconv.Itoa(i%3), User: "user " + strconv.Itoa(i+1)},
			HabitID: &habitID, Verdict: habits.VerdictCounted,
		}}
	}
	return cases
}

func TestSessionCount(t *testing.T) {
	t.Run("counts distinct sessions", func(t *testing.T) {
		assert.Equal(t, 3, corrections.SessionCount(reviewCases(7)))
	})

	t.Run("no cases have no session", func(t *testing.T) {
		assert.Zero(t, corrections.SessionCount(nil))
	})
}

func TestReviewInputs(t *testing.T) {
	list := []habits.Habit{{ID: "h-a", Name: "Alpha", Definition: "first"}}

	t.Run("lists habits, suggestions and cases in three orders", func(t *testing.T) {
		cases := reviewCases(4)
		cases[3].HabitID = nil
		suggestions := []habits.Suggestion{
			{Status: habits.SuggestionPending, NewSuggestion: habits.NewSuggestion{Kind: habits.SuggestionNew, HabitText: habits.HabitText{Name: "Waiting", Definition: "w"}}},
			{Status: habits.SuggestionRejected, NewSuggestion: habits.NewSuggestion{Kind: habits.SuggestionNew, HabitText: habits.HabitText{Name: "Refused", Definition: "r"}}},
			{Status: habits.SuggestionApproved, NewSuggestion: habits.NewSuggestion{Kind: habits.SuggestionNew, HabitText: habits.HabitText{Name: "Taken"}}},
			{Status: habits.SuggestionPending, NewSuggestion: habits.NewSuggestion{Kind: habits.SuggestionDefinition, HabitText: habits.HabitText{Name: "Other"}}},
		}

		got := corrections.ReviewInputs(list, suggestions, cases)

		require.Len(t, got, 3)
		assert.True(t, strings.HasPrefix(got[0], "HABITS:\n1. Alpha\n  Definition: first\n\nSUGGESTED BEFORE:\n1. Waiting\n  Definition: w\n2. Refused\n  Definition: r\n\nCASES:\nCASE 1 (session 1, sorted into: Alpha)\nUSER ASKED BEFORE\n"))
		assert.Contains(t, got[0], "CASE 4 (session 1, sorted into: none)")
		assert.NotContains(t, got[0], "Taken")
		assert.NotContains(t, got[0], "Other")
		order := func(input string) []string {
			var out []string
			for line := range strings.SplitSeq(input, "\n") {
				if strings.HasPrefix(line, "CASE ") {
					out = append(out, strings.Fields(line)[1])
				}
			}
			return out
		}
		assert.Equal(t, []string{"1", "2", "3", "4"}, order(got[0]))
		assert.Equal(t, []string{"4", "3", "2", "1"}, order(got[1]))
		assert.Equal(t, []string{"3", "4", "1", "2"}, order(got[2]))
	})

	t.Run("no earlier suggestion says none", func(t *testing.T) {
		got := corrections.ReviewInputs(list, nil, reviewCases(1))

		assert.Contains(t, got[0], "SUGGESTED BEFORE:\nnone\n")
	})

	t.Run("keeps every case and shortens the texts when too large", func(t *testing.T) {
		cases := reviewCases(10)
		for i := range cases {
			cases[i].Said = "START" + strconv.Itoa(i) + strings.Repeat("a", 100_000) + "END"
		}

		got := corrections.ReviewInputs(list, nil, cases)

		for _, input := range got {
			assert.LessOrEqual(t, utf8.RuneCountInString(input), 400_000)
			assert.Equal(t, 10, strings.Count(input, "characters missing"))
			for i := range cases {
				assert.Contains(t, input, "START"+strconv.Itoa(i))
			}
		}
		assert.Len(t, cases[0].Said, 100_009)
	})

	t.Run("more cases than the room holds still lists every case", func(t *testing.T) {
		cases := reviewCases(2000)
		for i := range cases {
			cases[i].Said = strings.Repeat("a", 1000)
		}

		got := corrections.ReviewInputs(list, nil, cases)

		assert.Contains(t, got[0], "CASE 2000 ")
	})
}

func TestDefineInput(t *testing.T) {
	habitA := "h-a"
	habitB := "h-b"
	counted := habits.VerdictCounted
	list := []habits.Habit{{ID: habitA, Name: "Alpha", Definition: "first", Signs: []string{"one"}, NotThis: []string{"two"}}}

	t.Run("lists habits, open ids and moved cases", func(t *testing.T) {
		moved := []habits.Case{
			{SortedHabitID: &habitA, SortedVerdict: &counted, NewCase: habits.NewCase{Moment: habits.Moment{User: "no"}, Verdict: habits.VerdictNotCorrection}},
			{SortedVerdict: &counted, NewCase: habits.NewCase{HabitID: &habitA, Verdict: habits.VerdictCounted}},
			{SortedHabitID: &habitA, SortedVerdict: &counted, NewCase: habits.NewCase{Verdict: habits.VerdictCounted}},
		}
		suggestions := []habits.Suggestion{
			{Status: habits.SuggestionPending, NewSuggestion: habits.NewSuggestion{Kind: habits.SuggestionDefinition, HabitID: &habitB}},
			{Status: habits.SuggestionRejected, NewSuggestion: habits.NewSuggestion{Kind: habits.SuggestionDefinition, HabitID: &habitA}},
		}

		got := corrections.DefineInput(list, suggestions, moved)

		assert.True(t, strings.HasPrefix(got, "HABITS:\n1. Alpha\n  id: h-a\n  Definition: first\n  Signs: one\n  Not this: two\n"))
		assert.Contains(t, got, "OPEN:\nh-b\n\nMOVED CASES:\nCASE 1\nSORTED INTO h-a\nUSER CHOSE not_correction\nUSER ASKED BEFORE\n")
		assert.Contains(t, got, "CASE 2\nSORTED INTO none\nUSER CHOSE h-a\n")
		assert.Contains(t, got, "CASE 3\nSORTED INTO h-a\nUSER CHOSE none\n")
	})

	t.Run("no open suggestion says none", func(t *testing.T) {
		got := corrections.DefineInput(list, nil, nil)

		assert.Contains(t, got, "OPEN:\nnone\n")
	})

	t.Run("shortens the texts when too large", func(t *testing.T) {
		long := strings.Repeat("a", 300_000)
		moved := []habits.Case{{NewCase: habits.NewCase{Moment: habits.Moment{Said: long}}}, {NewCase: habits.NewCase{Moment: habits.Moment{Said: long}}}}

		got := corrections.DefineInput(list, nil, moved)

		assert.LessOrEqual(t, utf8.RuneCountInString(got), 400_000)
		assert.Contains(t, got, "CASE 2\n")
	})
}

func TestMoved(t *testing.T) {
	habitA := "h-a"
	habitB := "h-b"
	counted := habits.VerdictCounted
	notCorrection := habits.VerdictNotCorrection
	until := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	decided := until.AddDate(0, 0, -1)

	t.Run("another habit than the model chose", func(t *testing.T) {
		item := habits.Case{DecidedAt: &decided, SortedHabitID: &habitA, SortedVerdict: &counted, NewCase: habits.NewCase{HabitID: &habitB, Verdict: counted}}

		assert.True(t, corrections.Moved(item, nil, until))
	})

	t.Run("no correction although the model saw one", func(t *testing.T) {
		item := habits.Case{DecidedAt: &decided, SortedHabitID: &habitA, SortedVerdict: &counted, NewCase: habits.NewCase{Verdict: notCorrection}}

		assert.True(t, corrections.Moved(item, nil, until))
	})

	t.Run("confirming that it is no correction is not moved", func(t *testing.T) {
		item := habits.Case{DecidedAt: &decided, SortedVerdict: &notCorrection, NewCase: habits.NewCase{Verdict: notCorrection}}

		assert.False(t, corrections.Moved(item, nil, until))
	})

	t.Run("unknown choice of the model is not moved", func(t *testing.T) {
		item := habits.Case{DecidedAt: &decided, NewCase: habits.NewCase{HabitID: &habitA, Verdict: counted}}

		assert.False(t, corrections.Moved(item, nil, until))
	})
}
