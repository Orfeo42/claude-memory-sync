package habits

import (
	"math"
	"slices"
)

type Trend string

const (
	TrendBetter  Trend = "better"
	TrendWorse   Trend = "worse"
	TrendSame    Trend = "same"
	TrendUnknown Trend = "unknown"
)

const (
	trendEarlierWeeks = 4
	trendSignificance = 1.64
)

func TrendOf(habitID string, weeks []Week) Trend {
	usable := slices.DeleteFunc(slices.Clone(weeks), func(week Week) bool {
		return !week.Complete || week.Messages < minRateBase
	})
	if len(usable) < 2 {
		return TrendUnknown
	}
	newest := len(usable) - 1
	var recentCases, earlierCases, earlierMessages int
	for i := max(0, newest-trendEarlierWeeks); i <= newest; i++ {
		cases := 0
		if j := slices.IndexFunc(usable[i].Habits, func(count HabitCount) bool { return count.HabitID == habitID }); j >= 0 {
			cases = usable[i].Habits[j].Cases
		}
		if i == newest {
			recentCases = cases
			continue
		}
		earlierCases += cases
		earlierMessages += usable[i].Messages
	}
	recentMessages := usable[newest].Messages
	pooled := float64(recentCases+earlierCases) / float64(recentMessages+earlierMessages)
	deviation := math.Sqrt(pooled * (1/float64(recentMessages) + 1/float64(earlierMessages)))
	difference := float64(recentCases)/float64(recentMessages) - float64(earlierCases)/float64(earlierMessages)
	switch {
	case deviation == 0 || math.Abs(difference) <= trendSignificance*deviation:
		return TrendSame
	case difference > 0:
		return TrendWorse
	default:
		return TrendBetter
	}
}
