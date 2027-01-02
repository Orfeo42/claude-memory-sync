package habits

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTrendOf(t *testing.T) {
	t.Run("one week only is unknown", func(t *testing.T) {
		weeks := []Week{
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 5, Comparable: true}}},
		}

		assert.Equal(t, TrendUnknown, TrendOf("overbuilds", weeks))
	})

	t.Run("earlier week with too few messages is unknown", func(t *testing.T) {
		weeks := []Week{
			{Complete: true, Messages: 49, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 5, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 5, Comparable: true}}},
		}

		assert.Equal(t, TrendUnknown, TrendOf("overbuilds", weeks))
	})

	t.Run("small difference is same", func(t *testing.T) {
		weeks := []Week{
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 10, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 12, Comparable: true}}},
		}

		assert.Equal(t, TrendSame, TrendOf("overbuilds", weeks))
	})

	t.Run("higher recent rate is worse", func(t *testing.T) {
		weeks := []Week{
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 2, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 30, Comparable: true}}},
		}

		assert.Equal(t, TrendWorse, TrendOf("overbuilds", weeks))
	})

	t.Run("lower recent rate is better", func(t *testing.T) {
		weeks := []Week{
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 30, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 2, Comparable: true}}},
		}

		assert.Equal(t, TrendBetter, TrendOf("overbuilds", weeks))
	})

	t.Run("incomplete newest week is ignored", func(t *testing.T) {
		weeks := []Week{
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 2, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 30, Comparable: true}}},
			{Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 0, Comparable: true}}},
		}

		assert.Equal(t, TrendWorse, TrendOf("overbuilds", weeks))
	})

	t.Run("only the 8 newest weeks count", func(t *testing.T) {
		weeks := []Week{
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 100, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 5, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 5, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 5, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 5, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 5, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 5, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 5, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 5, Comparable: true}}},
		}

		assert.Equal(t, TrendSame, TrendOf("overbuilds", weeks))
	})

	t.Run("one case after quiet weeks is same", func(t *testing.T) {
		weeks := []Week{
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 0, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 0, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 0, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 0, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 1, Comparable: true}}},
		}

		assert.Equal(t, TrendSame, TrendOf("overbuilds", weeks))
	})

	t.Run("one case after three quiet weeks is same", func(t *testing.T) {
		weeks := []Week{
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 0, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 0, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 0, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 1, Comparable: true}}},
		}

		assert.Equal(t, TrendSame, TrendOf("overbuilds", weeks))
	})

	t.Run("a habit that stopped for 4 weeks is better", func(t *testing.T) {
		weeks := []Week{
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 3, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 3, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 3, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 3, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 0, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 0, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 0, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 0, Comparable: true}}},
		}

		assert.Equal(t, TrendBetter, TrendOf("overbuilds", weeks))
	})

	t.Run("a habit that rises over 4 weeks is worse", func(t *testing.T) {
		weeks := []Week{
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 2, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 2, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 2, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 2, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 7, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 7, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 7, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 7, Comparable: true}}},
		}

		assert.Equal(t, TrendWorse, TrendOf("overbuilds", weeks))
	})

	t.Run("more cases with more messages is same", func(t *testing.T) {
		weeks := []Week{
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 5, Comparable: true}}},
			{Complete: true, Messages: 400, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 20, Comparable: true}}},
		}

		assert.Equal(t, TrendSame, TrendOf("overbuilds", weeks))
	})

	t.Run("newest complete week with too few messages is unknown", func(t *testing.T) {
		weeks := []Week{
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 2, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 30, Comparable: true}}},
			{Complete: true, Messages: 10, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 1, Comparable: true}}},
		}

		assert.Equal(t, TrendUnknown, TrendOf("overbuilds", weeks))
	})

	t.Run("zero cases everywhere is same", func(t *testing.T) {
		weeks := []Week{
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 0, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 0, Comparable: true}}},
		}

		assert.Equal(t, TrendSame, TrendOf("overbuilds", weeks))
	})

	t.Run("a week without cases counts for the rate", func(t *testing.T) {
		weeks := []Week{
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 0, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 30, Comparable: true}}},
		}

		assert.Equal(t, TrendWorse, TrendOf("overbuilds", weeks))
	})

	t.Run("a habit in no week is unknown", func(t *testing.T) {
		weeks := []Week{
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 5, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 5, Comparable: true}}},
		}

		assert.Equal(t, TrendUnknown, TrendOf("added", weeks))
	})

	t.Run("a habit with entries only in the newest week is unknown", func(t *testing.T) {
		weeks := []Week{
			{Complete: true, Messages: 100},
			{Complete: true, Messages: 100},
			{Complete: true, Messages: 100},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 30, Comparable: true}}},
		}

		assert.Equal(t, TrendUnknown, TrendOf("overbuilds", weeks))
	})

	t.Run("a new habit with an equal rate in its 2 weeks is not worse", func(t *testing.T) {
		weeks := []Week{
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 10, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 10, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 10, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 10, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 10, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 10, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 10, Comparable: true}, {HabitID: "added", Cases: 10, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 10, Comparable: true}, {HabitID: "added", Cases: 10, Comparable: true}}},
		}

		assert.Equal(t, TrendSame, TrendOf("added", weeks))
	})

	t.Run("a habit with 2 weeks of its own gets a trend from these only", func(t *testing.T) {
		weeks := []Week{
			{Complete: true, Messages: 100},
			{Complete: true, Messages: 100},
			{Complete: true, Messages: 100},
			{Complete: true, Messages: 100},
			{Complete: true, Messages: 100},
			{Complete: true, Messages: 100},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 30, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 2, Comparable: true}}},
		}

		assert.Equal(t, TrendBetter, TrendOf("overbuilds", weeks))
	})

	t.Run("weeks that are not comparable give no trend", func(t *testing.T) {
		weeks := []Week{
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 20}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 20}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 20}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 20}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 20}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 2}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 2}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 2}}},
		}

		assert.Equal(t, TrendUnknown, TrendOf("overbuilds", weeks))
	})

	t.Run("only the comparable weeks are used", func(t *testing.T) {
		weeks := []Week{
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 2}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 2}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 2}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 2}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 2}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 2}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 10, Comparable: true}}},
			{Complete: true, Messages: 100, Habits: []HabitCount{{HabitID: "overbuilds", Cases: 10, Comparable: true}}},
		}

		assert.Equal(t, TrendSame, TrendOf("overbuilds", weeks))
	})
}
