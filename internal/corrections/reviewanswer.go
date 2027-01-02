package corrections

import (
	"encoding/json"
	"slices"
	"strings"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/habits"
)

type Pattern struct {
	habits.HabitText
	Reason string `json:"why_not_covered"`
	Cases  []int  `json:"cases"`
}

type ParsedPatterns struct {
	Patterns []Pattern
	Dropped  int
}

type ParsedDefinitions struct {
	Suggestions []habits.NewSuggestion
	Dropped     int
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

func ParsePatterns(output string, count int) (ParsedPatterns, error) {
	var answer struct {
		Patterns []Pattern `json:"patterns"`
	}
	decoder := json.NewDecoder(strings.NewReader(output))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&answer); err != nil || !json.Valid([]byte(output)) || answer.Patterns == nil {
		return ParsedPatterns{}, domain.Error(domain.ErrValidation, "habit review answer is not the expected JSON")
	}
	var parsed ParsedPatterns
	for _, pattern := range answer.Patterns {
		cases, ok := checkedEntry(&pattern.HabitText, &pattern.Reason, pattern.Cases, count)
		if !ok {
			parsed.Dropped++
			continue
		}
		pattern.Cases = cases
		parsed.Patterns = append(parsed.Patterns, pattern)
	}
	return parsed, nil
}

func ParseDefinitions(output string, list []habits.Habit, suggestions []habits.Suggestion, moved []habits.Case) (ParsedDefinitions, error) {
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
		return ParsedDefinitions{}, domain.Error(domain.ErrValidation, "habit definition answer is not the expected JSON")
	}

	known := map[string]habits.Habit{}
	for _, habit := range Definable(list, suggestions) {
		known[habit.ID] = habit
	}
	var parsed ParsedDefinitions
	for _, change := range answer.Changes {
		habit, ok := known[change.Habit]
		numbers, valid := checkedEntry(&change.HabitText, &change.Reason, change.Cases, len(moved))
		if !ok || !valid {
			parsed.Dropped++
			continue
		}
		delete(known, change.Habit)
		if sameTexts(habit, change.HabitText) {
			continue
		}
		parsed.Suggestions = append(parsed.Suggestions, habits.NewSuggestion{
			Kind:      habits.SuggestionDefinition,
			HabitID:   &habit.ID,
			HabitText: change.HabitText,
			Reason:    change.Reason,
			CaseIDs:   caseIDs(casesAt(moved, numbers)),
			RunsFound: 1,
		})
	}
	return parsed, nil
}

func checkedEntry(text *habits.HabitText, reason *string, cases []int, count int) ([]int, bool) {
	for _, value := range []*string{&text.Name, &text.Definition, &text.Instead, reason} {
		*value = strings.TrimSpace(*value)
	}
	for _, entries := range [][]string{text.Signs, text.NotThis} {
		for i := range entries {
			entries[i] = strings.TrimSpace(entries[i])
		}
	}
	if text.Instead == "" || habits.ValidateText(*text) != nil || habits.ValidateReason(*reason) != nil {
		return nil, false
	}
	numbers, err := indexes(cases, count)
	return numbers, err == nil
}

func sameTexts(habit habits.Habit, text habits.HabitText) bool {
	return strings.TrimSpace(habit.Name) == text.Name &&
		strings.TrimSpace(habit.Definition) == text.Definition &&
		strings.TrimSpace(habit.Instead) == text.Instead &&
		slices.Equal(habit.Signs, text.Signs) &&
		slices.Equal(habit.NotThis, text.NotThis)
}
