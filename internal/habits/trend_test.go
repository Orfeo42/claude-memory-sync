package habits

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTrendOf(t *testing.T) {
	t.Run("one week only is unknown", func(t *testing.T) {
		weeks := []Week{
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 5}}},
		}

		assert.Equal(t, TrendUnknown, TrendOf("overbuilds", weeks))
	})

	t.Run("earlier week with too few messages is unknown", func(t *testing.T) {
		weeks := []Week{
			{Complete: true, Messages: 49, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 5}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 5}}},
		}

		assert.Equal(t, TrendUnknown, TrendOf("overbuilds", weeks))
	})

	t.Run("small difference is same", func(t *testing.T) {
		weeks := []Week{
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 10}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 12}}},
		}

		assert.Equal(t, TrendSame, TrendOf("overbuilds", weeks))
	})

	t.Run("higher recent rate is worse", func(t *testing.T) {
		weeks := []Week{
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 2}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 30}}},
		}

		assert.Equal(t, TrendWorse, TrendOf("overbuilds", weeks))
	})

	t.Run("lower recent rate is better", func(t *testing.T) {
		weeks := []Week{
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 30}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 2}}},
		}

		assert.Equal(t, TrendBetter, TrendOf("overbuilds", weeks))
	})

	t.Run("incomplete newest week is ignored", func(t *testing.T) {
		weeks := []Week{
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 2}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 30}}},
			{Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 0}}},
		}

		assert.Equal(t, TrendWorse, TrendOf("overbuilds", weeks))
	})

	t.Run("only the 4 newest earlier weeks count", func(t *testing.T) {
		weeks := []Week{
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 100}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 10}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 10}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 10}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 10}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 10}}},
		}

		assert.Equal(t, TrendSame, TrendOf("overbuilds", weeks))
	})

	t.Run("zero cases everywhere is same", func(t *testing.T) {
		weeks := []Week{
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 0}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 0}}},
		}

		assert.Equal(t, TrendSame, TrendOf("overbuilds", weeks))
	})

	t.Run("habit missing in a week counts no cases", func(t *testing.T) {
		weeks := []Week{
			{Complete: true, Messages: 100},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 30}}},
		}

		assert.Equal(t, TrendWorse, TrendOf("overbuilds", weeks))
	})
}
