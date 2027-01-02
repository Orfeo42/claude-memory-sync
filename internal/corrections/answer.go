package corrections

import (
	"encoding/json"
	"slices"
	"strings"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/habits"
)

const (
	answerNone          = habits.NoHabitID
	answerNotCorrection = string(habits.VerdictNotCorrection)
	schemaObject        = "object"
	schemaArray         = "array"
	schemaString        = "string"
	schemaInteger       = "integer"
)

type numberSchema struct {
	Type    string `json:"type"`
	Minimum int    `json:"minimum"`
	Maximum int    `json:"maximum"`
}

type choiceSchema struct {
	Type string   `json:"type"`
	Enum []string `json:"enum"`
}

type markSchema struct {
	Type                 string   `json:"type"`
	AdditionalProperties bool     `json:"additionalProperties"`
	Required             []string `json:"required"`
	Properties           struct {
		Corrections struct {
			Type  string       `json:"type"`
			Items numberSchema `json:"items"`
		} `json:"corrections"`
	} `json:"properties"`
}

type sortSchema struct {
	Type                 string   `json:"type"`
	AdditionalProperties bool     `json:"additionalProperties"`
	Required             []string `json:"required"`
	Properties           struct {
		Moments struct {
			Type  string       `json:"type"`
			Items placedSchema `json:"items"`
		} `json:"moments"`
	} `json:"properties"`
}

type placedSchema struct {
	Type                 string   `json:"type"`
	AdditionalProperties bool     `json:"additionalProperties"`
	Required             []string `json:"required"`
	Properties           struct {
		Number numberSchema `json:"number"`
		Habit  choiceSchema `json:"habit"`
		Second choiceSchema `json:"second"`
	} `json:"properties"`
}

func MarkSchema(count int) (string, error) {
	schema := markSchema{Type: schemaObject, Required: []string{"corrections"}}
	schema.Properties.Corrections.Type = schemaArray
	schema.Properties.Corrections.Items = numberSchema{Type: schemaInteger, Minimum: 1, Maximum: count}
	out, err := json.Marshal(schema)
	if err != nil {
		return "", domain.Error(err, "encode correction mark schema failed")
	}
	return string(out), nil
}

func SortSchema(list []habits.Habit, count int) (string, error) {
	ids := make([]string, 0, len(list))
	for _, habit := range list {
		ids = append(ids, habit.ID)
	}
	placed := placedSchema{Type: schemaObject, Required: []string{"number", "habit", "second"}}
	placed.Properties.Number = numberSchema{Type: schemaInteger, Minimum: 1, Maximum: count}
	placed.Properties.Habit = choiceSchema{Type: schemaString, Enum: slices.Concat(ids, []string{answerNone, answerNotCorrection})}
	placed.Properties.Second = choiceSchema{Type: schemaString, Enum: slices.Concat(ids, []string{answerNone})}
	schema := sortSchema{Type: schemaObject, Required: []string{"moments"}}
	schema.Properties.Moments.Type = schemaArray
	schema.Properties.Moments.Items = placed
	out, err := json.Marshal(schema)
	if err != nil {
		return "", domain.Error(err, "encode correction sort schema failed")
	}
	return string(out), nil
}

func ParseMarks(output string, count int) ([]int, error) {
	var answer struct {
		Corrections []int `json:"corrections"`
	}
	decoder := json.NewDecoder(strings.NewReader(output))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&answer); err != nil || !json.Valid([]byte(output)) || answer.Corrections == nil {
		return nil, domain.Error(domain.ErrValidation, "correction mark answer is not the expected JSON")
	}
	return indexes(answer.Corrections, count)
}

func indexes(numbers []int, count int) ([]int, error) {
	found := make([]int, 0, len(numbers))
	for _, number := range numbers {
		if number < 1 || number > count {
			return nil, domain.Error(domain.ErrValidation, "model answer names an unknown number")
		}
		found = append(found, number-1)
	}
	slices.Sort(found)
	return slices.Compact(found), nil
}

func ParseSorted(output string, list []habits.Habit, count int) ([]Sorted, error) {
	var answer struct {
		Moments []struct {
			Number int    `json:"number"`
			Habit  string `json:"habit"`
			Second string `json:"second"`
		} `json:"moments"`
	}
	decoder := json.NewDecoder(strings.NewReader(output))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&answer); err != nil || !json.Valid([]byte(output)) {
		return nil, domain.Error(domain.ErrValidation, "correction sort answer is not the expected JSON")
	}
	if len(answer.Moments) != count {
		return nil, domain.Error(domain.ErrValidation, "correction sort answer does not have one entry per moment")
	}

	choices := map[string]*string{answerNone: nil}
	for _, habit := range list {
		choices[habit.ID] = &habit.ID
	}
	sorted := make([]Sorted, count)
	for _, placed := range answer.Moments {
		if placed.Number < 1 || placed.Number > count || sorted[placed.Number-1].Verdict != "" {
			return nil, domain.Error(domain.ErrValidation, "correction sort answer has an unknown or repeated number")
		}
		result, err := sortedAs(choices, placed.Habit, placed.Second)
		if err != nil {
			return nil, err
		}
		sorted[placed.Number-1] = result
	}
	return sorted, nil
}

func sortedAs(choices map[string]*string, habit, second string) (Sorted, error) {
	habitID, habitKnown := choices[habit]
	secondID, secondKnown := choices[second]
	if (!habitKnown && habit != answerNotCorrection) || !secondKnown {
		return Sorted{}, domain.Error(domain.ErrValidation, "correction sort answer names an unknown habit")
	}
	result := Sorted{HabitID: habitID, Verdict: habits.VerdictCounted}
	switch {
	case habit == answerNotCorrection:
		result.Verdict = habits.VerdictNotCorrection
	case second != habit:
		result.SecondHabitID = secondID
	}
	return result, nil
}
