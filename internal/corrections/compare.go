package corrections

import (
	"cmp"
	"regexp"
	"slices"
	"strings"

	"claude-memory-sync/internal/habits"
)

const (
	minPatternRuns     = 2
	minPatternCases    = 5
	minPatternSessions = 3
)

var nameSeparators = regexp.MustCompile(`[^a-z0-9]+`)

type patternRef struct {
	run   int
	index int
}

type patternPair struct {
	first   patternRef
	second  patternRef
	shared  int
	smaller int
}

func SharedPatterns(runs [][]Pattern, list []habits.Habit, cases []habits.Case) []habits.NewSuggestion {
	taken := map[string]bool{}
	for _, habit := range list {
		taken[slug(habit.Name)] = true
	}
	var found []habits.NewSuggestion
	for _, group := range groupPatterns(runs) {
		members := casesAt(cases, agreedNumbers(runs, group))
		if len(members) < minPatternCases || SessionCount(members) < minPatternSessions {
			continue
		}
		pattern := centralPattern(runs, group)
		if taken[slug(pattern.Name)] {
			continue
		}
		found = append(found, habits.NewSuggestion{
			Kind:      habits.SuggestionNew,
			HabitText: pattern.HabitText,
			Reason:    pattern.Reason,
			CaseIDs:   caseIDs(members),
			RunsFound: len(group),
		})
	}
	return found
}

func agreedNumbers(runs [][]Pattern, group []patternRef) []int {
	named := map[int]int{}
	for _, ref := range group {
		for _, number := range runs[ref.run][ref.index].Cases {
			named[number]++
		}
	}
	var numbers []int
	for number, count := range named {
		if count >= minPatternRuns {
			numbers = append(numbers, number)
		}
	}
	slices.Sort(numbers)
	return numbers
}

func slug(name string) string {
	return strings.Trim(nameSeparators.ReplaceAllString(strings.ToLower(name), "-"), "-")
}

func sharedCount(first, second []int) int {
	count := 0
	for _, number := range first {
		if slices.Contains(second, number) {
			count++
		}
	}
	return count
}

func matchingPairs(runs [][]Pattern) []patternPair {
	var refs []patternRef
	for run, patterns := range runs {
		for index := range patterns {
			refs = append(refs, patternRef{run: run, index: index})
		}
	}
	var pairs []patternPair
	for i, first := range refs {
		for _, second := range refs[i+1:] {
			if first.run == second.run {
				continue
			}
			a, b := runs[first.run][first.index].Cases, runs[second.run][second.index].Cases
			shared, smaller := sharedCount(a, b), min(len(a), len(b))
			if shared > 0 && shared*2 >= smaller {
				pairs = append(pairs, patternPair{first: first, second: second, shared: shared, smaller: smaller})
			}
		}
	}
	slices.SortStableFunc(pairs, func(a, b patternPair) int {
		return cmp.Or(cmp.Compare(b.shared*a.smaller, a.shared*b.smaller), cmp.Compare(b.shared, a.shared))
	})
	return pairs
}

func groupPatterns(runs [][]Pattern) [][]patternRef {
	var groups [][]patternRef
	groupOf := map[patternRef]int{}
	for _, pair := range matchingPairs(runs) {
		first, firstGrouped := groupOf[pair.first]
		second, secondGrouped := groupOf[pair.second]
		switch {
		case !firstGrouped && !secondGrouped:
			groupOf[pair.first], groupOf[pair.second] = len(groups), len(groups)
			groups = append(groups, []patternRef{pair.first, pair.second})
		case firstGrouped && !secondGrouped:
			if !slices.ContainsFunc(groups[first], func(ref patternRef) bool { return ref.run == pair.second.run }) {
				groupOf[pair.second] = first
				groups[first] = append(groups[first], pair.second)
			}
		case secondGrouped && !firstGrouped:
			if !slices.ContainsFunc(groups[second], func(ref patternRef) bool { return ref.run == pair.first.run }) {
				groupOf[pair.first] = second
				groups[second] = append(groups[second], pair.first)
			}
		}
	}
	return groups
}

func centralPattern(runs [][]Pattern, group []patternRef) Pattern {
	ordered := slices.Clone(group)
	slices.SortFunc(ordered, func(a, b patternRef) int { return cmp.Compare(a.run, b.run) })
	var best Pattern
	bestShared := -1
	for _, ref := range ordered {
		pattern := runs[ref.run][ref.index]
		shared := 0
		for _, other := range ordered {
			if other != ref {
				shared += sharedCount(pattern.Cases, runs[other.run][other.index].Cases)
			}
		}
		if shared > bestShared {
			best, bestShared = pattern, shared
		}
	}
	return best
}
