package corrections

import (
	"encoding/json"
	"slices"
	"strings"
	"unicode/utf8"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/habits"
)

const (
	maxNameRunes       = 100
	maxDefinitionRunes = 4000
	maxInsteadRunes    = 2000
	maxReasonRunes     = 2000
	maxEntries         = 20
	maxEntryRunes      = 1000
	maxSuggestionCases = 500
)

type Pattern struct {
	habits.HabitText
	Reason string `json:"why_not_covered"`
	Cases  []int  `json:"cases"`
}

type textSchema struct {
	Type string `json:"type"`
}

type textsSchema struct {
	Type  string     `json:"type"`
	Items textSchema `json:"items"`
}

type numbersSchema struct {
	Type  string       `json:"type"`
	Items numberSchema `json:"items"`
}

type patternSchema struct {
	Type                 string   `json:"type"`
	AdditionalProperties bool     `json:"additionalProperties"`
	Required             []string `json:"required"`
	Properties           struct {
		Name          textSchema    `json:"name"`
		Definition    textSchema    `json:"definition"`
		Instead       textSchema    `json:"instead"`
		Signs         textsSchema   `json:"signs"`
		NotThis       textsSchema   `json:"not_this"`
		WhyNotCovered textSchema    `json:"why_not_covered"`
		Cases         numbersSchema `json:"cases"`
	} `json:"properties"`
}

type patternsSchema struct {
	Type                 string   `json:"type"`
	AdditionalProperties bool     `json:"additionalProperties"`
	Required             []string `json:"required"`
	Properties           struct {
		Patterns struct {
			Type  string        `json:"type"`
			Items patternSchema `json:"items"`
		} `json:"patterns"`
	} `json:"properties"`
}

type changeSchema struct {
	Type                 string   `json:"type"`
	AdditionalProperties bool     `json:"additionalProperties"`
	Required             []string `json:"required"`
	Properties           struct {
		Habit      choiceSchema  `json:"habit"`
		Name       textSchema    `json:"name"`
		Definition textSchema    `json:"definition"`
		Instead    textSchema    `json:"instead"`
		Signs      textsSchema   `json:"signs"`
		NotThis    textsSchema   `json:"not_this"`
		Reason     textSchema    `json:"reason"`
		Cases      numbersSchema `json:"cases"`
	} `json:"properties"`
}

type changesSchema struct {
	Type                 string   `json:"type"`
	AdditionalProperties bool     `json:"additionalProperties"`
	Required             []string `json:"required"`
	Properties           struct {
		Changes struct {
			Type  string       `json:"type"`
			Items changeSchema `json:"items"`
		} `json:"changes"`
	} `json:"properties"`
}

func PatternSchema(count int) (string, error) {
	text := textSchema{Type: schemaString}
	texts := textsSchema{Type: schemaArray, Items: text}
	item := patternSchema{Type: schemaObject, Required: []string{"name", "definition", "instead", "signs", "not_this", "why_not_covered", "cases"}}
	item.Properties.Name = text
	item.Properties.Definition = text
	item.Properties.Instead = text
	item.Properties.Signs = texts
	item.Properties.NotThis = texts
	item.Properties.WhyNotCovered = text
	item.Properties.Cases = numbersSchema{Type: schemaArray, Items: numberSchema{Type: schemaInteger, Minimum: 1, Maximum: count}}
	schema := patternsSchema{Type: schemaObject, Required: []string{"patterns"}}
	schema.Properties.Patterns.Type = schemaArray
	schema.Properties.Patterns.Items = item
	out, err := json.Marshal(schema)
	if err != nil {
		return "", domain.Error(err, "encode habit review schema failed")
	}
	return string(out), nil
}

func DefineSchema(list []habits.Habit, count int) (string, error) {
	ids := make([]string, 0, len(list))
	for _, habit := range list {
		ids = append(ids, habit.ID)
	}
	text := textSchema{Type: schemaString}
	texts := textsSchema{Type: schemaArray, Items: text}
	item := changeSchema{Type: schemaObject, Required: []string{"habit", "name", "definition", "instead", "signs", "not_this", "reason", "cases"}}
	item.Properties.Habit = choiceSchema{Type: schemaString, Enum: ids}
	item.Properties.Name = text
	item.Properties.Definition = text
	item.Properties.Instead = text
	item.Properties.Signs = texts
	item.Properties.NotThis = texts
	item.Properties.Reason = text
	item.Properties.Cases = numbersSchema{Type: schemaArray, Items: numberSchema{Type: schemaInteger, Minimum: 1, Maximum: count}}
	schema := changesSchema{Type: schemaObject, Required: []string{"changes"}}
	schema.Properties.Changes.Type = schemaArray
	schema.Properties.Changes.Items = item
	out, err := json.Marshal(schema)
	if err != nil {
		return "", domain.Error(err, "encode habit definition schema failed")
	}
	return string(out), nil
}

func ParsePatterns(output string, count int) ([]Pattern, error) {
	var answer struct {
		Patterns []Pattern `json:"patterns"`
	}
	decoder := json.NewDecoder(strings.NewReader(output))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&answer); err != nil || !json.Valid([]byte(output)) || answer.Patterns == nil {
		return nil, domain.Error(domain.ErrValidation, "habit review answer is not the expected JSON")
	}
	for i := range answer.Patterns {
		pattern := &answer.Patterns[i]
		cases, err := checkedEntry(&pattern.HabitText, &pattern.Reason, pattern.Cases, count)
		if err != nil {
			return nil, err
		}
		pattern.Cases = cases
	}
	return answer.Patterns, nil
}

func ParseDefinitions(output string, list []habits.Habit, suggestions []habits.Suggestion, moved []habits.Case) ([]habits.NewSuggestion, error) {
	var answer struct {
		Changes []struct {
			habits.HabitText
			Habit  string `json:"habit"`
			Reason string `json:"reason"`
			Cases  []int  `json:"cases"`
		} `json:"changes"`
	}
	decoder := json.NewDecoder(strings.NewReader(output))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&answer); err != nil || !json.Valid([]byte(output)) || answer.Changes == nil {
		return nil, domain.Error(domain.ErrValidation, "habit definition answer is not the expected JSON")
	}

	open := openDefinitions(suggestions)
	known := map[string]habits.Habit{}
	for _, habit := range list {
		if !slices.Contains(open, habit.ID) {
			known[habit.ID] = habit
		}
	}
	var changes []habits.NewSuggestion
	for _, change := range answer.Changes {
		habit, ok := known[change.Habit]
		if !ok {
			return nil, domain.Error(domain.ErrValidation, "habit definition answer names an unknown, open or repeated habit")
		}
		delete(known, change.Habit)
		numbers, err := checkedEntry(&change.HabitText, &change.Reason, change.Cases, len(moved))
		if err != nil {
			return nil, err
		}
		if sameTexts(habit, change.HabitText) {
			continue
		}
		changes = append(changes, habits.NewSuggestion{
			Kind:      habits.SuggestionDefinition,
			HabitID:   &habit.ID,
			HabitText: change.HabitText,
			Reason:    change.Reason,
			CaseIDs:   caseIDs(casesAt(moved, numbers)),
			RunsFound: 1,
		})
	}
	return changes, nil
}

func checkedEntry(text *habits.HabitText, reason *string, cases []int, count int) ([]int, error) {
	if err := cleanTexts(text, reason); err != nil {
		return nil, err
	}
	return indexes(cases, count)
}

func cleanTexts(text *habits.HabitText, reason *string) error {
	for _, value := range []*string{&text.Name, &text.Definition, &text.Instead, reason} {
		*value = strings.TrimSpace(*value)
	}
	for _, entries := range [][]string{text.Signs, text.NotThis} {
		for i := range entries {
			entries[i] = strings.TrimSpace(entries[i])
		}
	}
	entries := slices.Concat(text.Signs, text.NotThis)
	texts := slices.Concat([]string{text.Name, text.Definition, text.Instead}, entries)
	if slices.Contains(texts, "") {
		return domain.Error(domain.ErrValidation, "model answer has an empty text")
	}
	excess := []int{
		utf8.RuneCountInString(text.Name) - maxNameRunes,
		utf8.RuneCountInString(text.Definition) - maxDefinitionRunes,
		utf8.RuneCountInString(text.Instead) - maxInsteadRunes,
		utf8.RuneCountInString(*reason) - maxReasonRunes,
		max(len(text.Signs), len(text.NotThis)) - maxEntries,
	}
	for _, entry := range entries {
		excess = append(excess, utf8.RuneCountInString(entry)-maxEntryRunes)
	}
	if slices.Max(excess) > 0 {
		return domain.Error(domain.ErrValidation, "model answer is too long")
	}
	if strings.Contains(strings.Join(texts, "")+*reason, "\x00") {
		return domain.Error(domain.ErrValidation, "model answer has a NUL character")
	}
	return nil
}

func sameTexts(habit habits.Habit, text habits.HabitText) bool {
	return strings.TrimSpace(habit.Name) == text.Name &&
		strings.TrimSpace(habit.Definition) == text.Definition &&
		strings.TrimSpace(habit.Instead) == text.Instead &&
		slices.Equal(habit.Signs, text.Signs) &&
		slices.Equal(habit.NotThis, text.NotThis)
}
