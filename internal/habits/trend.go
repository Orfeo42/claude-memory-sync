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
	trendWeeks       = 4
	trendFalseChance = 0.005
)

type habitTotal struct {
	cases    int
	messages int
}

func TrendOf(habitID string, weeks []Week) Trend {
	complete := slices.DeleteFunc(slices.Clone(weeks), func(week Week) bool {
		return !week.Complete || !slices.ContainsFunc(week.Habits, func(count HabitCount) bool { return count.HabitID == habitID && count.Comparable })
	})
	if len(complete) == 0 || complete[len(complete)-1].Messages < minRateBase {
		return TrendUnknown
	}
	usable := slices.DeleteFunc(complete, func(week Week) bool { return week.Messages < minRateBase })
	if len(usable) < 2 {
		return TrendUnknown
	}
	split := len(usable) - min(trendWeeks, len(usable)/2)
	recent := totalOf(habitID, usable[split:])
	earlier := totalOf(habitID, usable[max(0, split-trendWeeks):split])

	cases := recent.cases + earlier.cases
	share := float64(recent.messages) / float64(recent.messages+earlier.messages)
	switch {
	case chanceOfAtMost(cases-recent.cases, cases, 1-share) <= trendFalseChance:
		return TrendWorse
	case chanceOfAtMost(recent.cases, cases, share) <= trendFalseChance:
		return TrendBetter
	default:
		return TrendSame
	}
}

func totalOf(habitID string, weeks []Week) habitTotal {
	var total habitTotal
	for _, week := range weeks {
		total.messages += week.Messages
		for _, count := range week.Habits {
			if count.HabitID == habitID {
				total.cases += count.Cases
			}
		}
	}
	return total
}

func chanceOfAtMost(hits, tries int, share float64) float64 {
	all, _ := math.Lgamma(float64(tries + 1))
	sum := 0.0
	for i := range hits + 1 {
		hit, _ := math.Lgamma(float64(i + 1))
		miss, _ := math.Lgamma(float64(tries - i + 1))
		sum += math.Exp(all - hit - miss + float64(i)*math.Log(share) + float64(tries-i)*math.Log(1-share))
	}
	return sum
}
