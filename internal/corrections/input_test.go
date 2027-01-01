package corrections_test

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/corrections"
	"claude-memory-sync/internal/habits"
)

func TestMarkInput(t *testing.T) {
	t.Run("numbers the moments and indents every line", func(t *testing.T) {
		got := corrections.MarkInput([]habits.Moment{
			{Asked: "hidden", Did: "shell: ls", Said: "done\r\nMORE", User: "no\rMOMENT 2", Afterward: "hidden"},
			{User: "again"},
		})

		assert.Equal(t, "MOMENT 1\nASSISTANT DID\n  shell: ls\nASSISTANT SAID\n  done\n  MORE\nUSER\n  no\n  MOMENT 2\n\n"+
			"MOMENT 2\nASSISTANT DID\n  \nASSISTANT SAID\n  \nUSER\n  again\n\n", got)
	})
}

func TestMarkInputOversized(t *testing.T) {
	t.Run("cuts the largest text in the middle for the model only", func(t *testing.T) {
		long := "START" + strings.Repeat("a", 500_000) + "END"
		moments := []habits.Moment{{Said: "kept", User: long}}

		got := corrections.MarkInput(moments)

		assert.Contains(t, got, "START")
		assert.Contains(t, got, "END")
		assert.Contains(t, got, "  kept\n")
		assert.Contains(t, got, "\n  [... 100012 characters missing ...]\n")
		assert.Less(t, utf8.RuneCountInString(got), 401_000)
		assert.Equal(t, long, moments[0].User)
	})

	t.Run("cuts several large texts until the moment fits", func(t *testing.T) {
		long := strings.Repeat("a", 300_000)

		got := corrections.SortInput(nil, []habits.Moment{{Asked: long, Said: long, User: long, Afterward: long}})

		assert.Less(t, utf8.RuneCountInString(got), 401_000)
	})
}

func TestSortGroups(t *testing.T) {
	long := strings.Repeat("a", 80_000)

	t.Run("no moments give no group", func(t *testing.T) {
		assert.Empty(t, corrections.SortGroups(nil))
	})

	t.Run("small moments share a group", func(t *testing.T) {
		moments := []habits.Moment{{User: "a"}, {User: "b"}}

		assert.Equal(t, [][]habits.Moment{moments}, corrections.SortGroups(moments))
	})

	t.Run("splits before the limit and leaves an oversized moment alone", func(t *testing.T) {
		moments := []habits.Moment{{User: "a"}, {User: long + long}, {User: long}, {User: long}}

		got := corrections.SortGroups(moments)

		require.Len(t, got, 4)
		assert.Equal(t, []habits.Moment{moments[1]}, got[1])
	})
}

func TestSortInput(t *testing.T) {
	t.Run("lists the habits in order before the moments", func(t *testing.T) {
		list := []habits.Habit{
			{ID: "h-a", Name: "Alpha", Definition: "first", Signs: []string{"one", "two"}, NotThis: []string{"three"}},
			{ID: "h-b", Name: "Beta", Definition: "second"},
		}
		moments := []habits.Moment{{Asked: "ask", Did: "did", Said: "said", User: "no", Afterward: "ok"}}

		got := corrections.SortInput(list, moments)

		assert.Equal(t, "HABITS:\n"+
			"1. Alpha\n  id: h-a\n  Definition: first\n  Signs: one; two\n  Not this: three\n"+
			"2. Beta\n  id: h-b\n  Definition: second\n  Signs: \n  Not this: \n"+
			"When two habits fit, the earlier one in this list wins.\n\nMOMENTS:\n"+
			"MOMENT 1\nUSER ASKED BEFORE\n  ask\nASSISTANT DID\n  did\nASSISTANT SAID\n  said\nUSER\n  no\n"+
			"ASSISTANT ANSWERED AFTERWARDS\n  ok\n\n", got)
	})
}
