package corrections

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"claude-memory-sync/internal/habits"
)

const (
	headingMoment    = "MOMENT "
	headingAsked     = "USER ASKED BEFORE"
	headingDid       = "ASSISTANT DID"
	headingSaid      = "ASSISTANT SAID"
	headingUser      = "USER"
	headingAfterward = "ASSISTANT ANSWERED AFTERWARDS"
	headingHabits    = "HABITS:"
	headingMoments   = "MOMENTS:"
	earlierWins      = "When two habits fit, the earlier one in this list wins."
	indent           = "  "
	maxCallChars     = 400_000
)

func MarkInput(moments []habits.Moment) string {
	var out strings.Builder
	for i, moment := range moments {
		out.WriteString(markBlock(i+1, moment))
	}
	return out.String()
}

func SortInput(list []habits.Habit, moments []habits.Moment) string {
	var out strings.Builder
	writeHabits(&out, list)
	out.WriteString(headingMoments + "\n")
	for i, moment := range moments {
		out.WriteString(sortBlock(i+1, moment))
	}
	return out.String()
}

func writeHabits(out *strings.Builder, list []habits.Habit) {
	out.WriteString(headingHabits + "\n")
	for i, habit := range list {
		out.WriteString(strconv.Itoa(i+1) + ". " + habit.Name + "\n")
		out.WriteString(indent + "id: " + habit.ID + "\n")
		out.WriteString(indent + "Definition: " + habit.Definition + "\n")
		out.WriteString(indent + "Signs: " + strings.Join(habit.Signs, "; ") + "\n")
		out.WriteString(indent + "Not this: " + strings.Join(habit.NotThis, "; ") + "\n")
	}
	out.WriteString(earlierWins + "\n\n")
}

func SortGroups(moments []habits.Moment) [][]habits.Moment {
	var groups [][]habits.Moment
	chars := 0
	for _, moment := range moments {
		size := utf8.RuneCountInString(sortBlock(len(moments), moment))
		if len(groups) == 0 || chars+size > maxBatchChars {
			groups = append(groups, nil)
			chars = 0
		}
		groups[len(groups)-1] = append(groups[len(groups)-1], moment)
		chars += size
	}
	return groups
}

func markBlock(number int, moment habits.Moment) string {
	fitCall(maxCallChars, &moment.Did, &moment.Said, &moment.User)
	var out strings.Builder
	out.WriteString(headingMoment + strconv.Itoa(number) + "\n")
	writeField(&out, headingDid, moment.Did)
	writeField(&out, headingSaid, moment.Said)
	writeField(&out, headingUser, moment.User)
	out.WriteString("\n")
	return out.String()
}

func sortBlock(number int, moment habits.Moment) string {
	fitCall(maxCallChars, &moment.Asked, &moment.Did, &moment.Said, &moment.User, &moment.Afterward)
	var out strings.Builder
	out.WriteString(headingMoment + strconv.Itoa(number) + "\n")
	writeExchange(&out, moment)
	return out.String()
}

func writeExchange(out *strings.Builder, moment habits.Moment) {
	writeField(out, headingAsked, moment.Asked)
	writeField(out, headingDid, moment.Did)
	writeField(out, headingSaid, moment.Said)
	writeField(out, headingUser, moment.User)
	writeField(out, headingAfterward, moment.Afterward)
	out.WriteString("\n")
}

func fitCall(limit int, fields ...*string) {
	total := 0
	for _, field := range fields {
		total += utf8.RuneCountInString(*field)
	}
	if total <= limit {
		return
	}
	floor := limit / len(fields)
	excess := total - limit
	slices.SortStableFunc(fields, func(a, b *string) int {
		return cmp.Compare(utf8.RuneCountInString(*b), utf8.RuneCountInString(*a))
	})
	for _, field := range fields {
		runes := []rune(*field)
		keep := max(len(runes)-excess, floor)
		if keep >= len(runes) {
			return
		}
		head := keep / 2
		*field = string(runes[:head]) +
			"\n[... " + strconv.Itoa(len(runes)-keep) + " characters missing ...]\n" +
			string(runes[len(runes)-(keep-head):])
		excess -= len(runes) - keep
	}
}

func writeField(out *strings.Builder, heading, text string) {
	out.WriteString(heading + "\n" + indent + indented(text) + "\n")
}

func indented(text string) string {
	lines := strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	return strings.ReplaceAll(lines, "\n", "\n"+indent)
}
