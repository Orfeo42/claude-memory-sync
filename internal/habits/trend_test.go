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

	t.Run("only the 8 newest weeks count", func(t *testing.T) {
		weeks := []Week{
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 100}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 5}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 5}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 5}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 5}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 5}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 5}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 5}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 5}}},
		}

		assert.Equal(t, TrendSame, TrendOf("overbuilds", weeks))
	})

	t.Run("one case after quiet weeks is same", func(t *testing.T) {
		weeks := []Week{
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 0}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 0}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 0}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 0}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 1}}},
		}

		assert.Equal(t, TrendSame, TrendOf("overbuilds", weeks))
	})

	t.Run("one case after three quiet weeks is same", func(t *testing.T) {
		weeks := []Week{
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 0}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 0}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 0}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 1}}},
		}

		assert.Equal(t, TrendSame, TrendOf("overbuilds", weeks))
	})

	t.Run("a habit that stopped for 4 weeks is better", func(t *testing.T) {
		weeks := []Week{
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 3}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 3}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 3}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 3}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 0}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 0}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 0}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 0}}},
		}

		assert.Equal(t, TrendBetter, TrendOf("overbuilds", weeks))
	})

	t.Run("a habit that rises over 4 weeks is worse", func(t *testing.T) {
		weeks := []Week{
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 2}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 2}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 2}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 2}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 7}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 7}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 7}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 7}}},
		}

		assert.Equal(t, TrendWorse, TrendOf("overbuilds", weeks))
	})

	t.Run("more cases with more messages is same", func(t *testing.T) {
		weeks := []Week{
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 5}}},
			{Complete: true, Messages: 400, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 20}}},
		}

		assert.Equal(t, TrendSame, TrendOf("overbuilds", weeks))
	})

	t.Run("newest complete week with too few messages is unknown", func(t *testing.T) {
		weeks := []Week{
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 2}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 30}}},
			{Complete: true, Messages: 10, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 1}}},
		}

		assert.Equal(t, TrendUnknown, TrendOf("overbuilds", weeks))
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
