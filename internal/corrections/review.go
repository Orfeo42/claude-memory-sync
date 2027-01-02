package corrections

import (
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"claude-memory-sync/internal/habits"
)

const (
	headingSuggested = "SUGGESTED BEFORE:"
	headingCases     = "CASES:"
	headingOpen      = "OPEN:"
	headingMoved     = "MOVED CASES:"
	headingRejected  = "REJECTED BEFORE:"
	headingCase      = "CASE "
	headingSorted    = "SORTED INTO "
	headingChose     = "USER CHOSE "
	emptyList        = "none"
	exchangeFields   = 5
	cutMarkerChars   = 50
)

func SessionCount(cases []habits.Case) int {
	seen := map[string]bool{}
	for _, item := range cases {
		seen[sessionID(item.Machine, item.Project, item.Session)] = true
	}
	return len(seen)
}

func ReviewInputs(list []habits.Habit, suggestions []habits.Suggestion, cases []habits.Case) []string {
	var head strings.Builder
	head.WriteString(headingHabits + "\n")
	names := map[string]string{}
	for i, habit := range list {
		names[habit.ID] = habit.Name
		head.WriteString(strconv.Itoa(i+1) + ". " + habit.Name + "\n")
		head.WriteString(indent + "Definition: " + habit.Definition + "\n")
	}
	head.WriteString("\n" + headingSuggested + "\n")
	suggested := 0
	for _, suggestion := range suggestions {
		if suggestion.Kind != habits.SuggestionNew || suggestion.Status == habits.SuggestionApproved {
			continue
		}
		suggested++
		writeSuggestion(&head, strconv.Itoa(suggested)+". "+suggestion.Name, suggestion)
	}
	if suggested == 0 {
		head.WriteString(emptyList + "\n")
	}
	head.WriteString("\n" + headingCases + "\n")

	sessions := map[string]int{}
	headers := make([]string, len(cases))
	for i, item := range cases {
		key := sessionID(item.Machine, item.Project, item.Session)
		if sessions[key] == 0 {
			sessions[key] = len(sessions) + 1
		}
		name := names[answer(item)]
		if name == "" {
			name = emptyList
		}
		headers[i] = headingCase + strconv.Itoa(i+1) + " (session " + strconv.Itoa(sessions[key]) + ", sorted into: " + name + ")\n"
	}

	blocks := caseBlocks(utf8.RuneCountInString(head.String()), headers, cases)
	reversed := slices.Clone(blocks)
	slices.Reverse(reversed)
	rotated := slices.Concat(blocks[len(blocks)/2:], blocks[:len(blocks)/2])
	inputs := make([]string, 0, 3)
	for _, order := range [][]string{blocks, reversed, rotated} {
		inputs = append(inputs, head.String()+strings.Join(order, ""))
	}
	return inputs
}

func DefineInput(list []habits.Habit, suggestions []habits.Suggestion, moved []habits.Case) string {
	var head strings.Builder
	writeHabits(&head, list)
	head.WriteString(headingOpen + "\n")
	open := openDefinitions(suggestions)
	if len(open) == 0 {
		head.WriteString(emptyList + "\n")
	}
	for _, id := range open {
		head.WriteString(id + "\n")
	}
	head.WriteString("\n" + headingRejected + "\n")
	rejected := 0
	for _, suggestion := range suggestions {
		if suggestion.Kind != habits.SuggestionDefinition || suggestion.Status != habits.SuggestionRejected || suggestion.HabitID == nil {
			continue
		}
		rejected++
		writeSuggestion(&head, *suggestion.HabitID, suggestion)
	}
	if rejected == 0 {
		head.WriteString(emptyList + "\n")
	}
	head.WriteString("\n" + headingMoved + "\n")

	headers := make([]string, len(moved))
	for i, item := range moved {
		headers[i] = headingCase + strconv.Itoa(i+1) + "\n" + headingSorted + sortedAnswer(item) + "\n" + headingChose + answer(item) + "\n"
	}
	return head.String() + strings.Join(caseBlocks(utf8.RuneCountInString(head.String()), headers, moved), "")
}

func writeSuggestion(out *strings.Builder, title string, suggestion habits.Suggestion) {
	out.WriteString(title + "\n")
	out.WriteString(indent + "Definition: " + indented(suggestion.Definition) + "\n")
	if suggestion.DecidedReason != "" {
		out.WriteString(indent + "Reason of the user: " + indented(suggestion.DecidedReason) + "\n")
	}
}

func Definable(list []habits.Habit, suggestions []habits.Suggestion) []habits.Habit {
	open := openDefinitions(suggestions)
	return slices.DeleteFunc(slices.Clone(list), func(habit habits.Habit) bool { return slices.Contains(open, habit.ID) })
}

func Moved(item habits.Case, list []habits.Habit, after *time.Time, until time.Time) bool {
	if item.SortedVerdict == nil || item.DecidedAt == nil || item.DecidedAt.After(until) || after != nil && !item.DecidedAt.After(*after) {
		return false
	}
	younger := slices.ContainsFunc(list, func(habit habits.Habit) bool {
		return item.HabitID != nil && habit.ID == *item.HabitID && habit.CreatedAt.After(item.CreatedAt)
	})
	return !younger && answer(item) != sortedAnswer(item)
}

func sortedAnswer(item habits.Case) string {
	item.HabitID = item.SortedHabitID
	if item.SortedVerdict != nil {
		item.Verdict = *item.SortedVerdict
	}
	return answer(item)
}

func answer(item habits.Case) string {
	switch {
	case item.Verdict == habits.VerdictNotCorrection:
		return answerNotCorrection
	case item.HabitID == nil:
		return answerNone
	}
	return *item.HabitID
}

func openDefinitions(suggestions []habits.Suggestion) []string {
	var open []string
	for _, suggestion := range suggestions {
		if suggestion.Kind == habits.SuggestionDefinition && suggestion.Status == habits.SuggestionPending && suggestion.HabitID != nil {
			open = append(open, *suggestion.HabitID)
		}
	}
	slices.Sort(open)
	return slices.Compact(open)
}

func casesAt(cases []habits.Case, numbers []int) []habits.Case {
	found := make([]habits.Case, 0, len(numbers))
	for _, number := range numbers {
		found = append(found, cases[number])
	}
	return found
}

func caseIDs(cases []habits.Case) []string {
	ids := make([]string, 0, len(cases))
	for _, item := range cases {
		ids = append(ids, item.ID)
	}
	return ids[max(len(ids)-habits.MaxSuggestionCases, 0):]
}

func caseBlocks(headChars int, headers []string, cases []habits.Case) []string {
	blocks := make([]string, len(cases))
	total := headChars
	for i, item := range cases {
		blocks[i] = caseBlock(headers[i], item.Moment)
		total += utf8.RuneCountInString(blocks[i])
	}
	if total <= maxCallChars {
		return blocks
	}
	share := (maxCallChars - headChars) / len(cases)
	for i, item := range cases {
		moment := item.Moment
		frame := utf8.RuneCountInString(caseBlock(headers[i], habits.Moment{})) + exchangeFields*cutMarkerChars
		fitCall(max(share-frame, 0), &moment.Asked, &moment.Did, &moment.Said, &moment.User, &moment.Afterward)
		blocks[i] = caseBlock(headers[i], moment)
	}
	return blocks
}

func caseBlock(header string, moment habits.Moment) string {
	var out strings.Builder
	out.WriteString(header)
	writeExchange(&out, moment)
	return out.String()
}
