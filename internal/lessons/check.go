package lessons

import (
	"cmp"
	"encoding/json"
	"log/slog"
	"slices"
	"strconv"
	"strings"

	"claude-memory-sync/internal/domain"
)

const (
	relatedPassages    = 5
	lessonLabelPrefix  = "L"
	passageLabelPrefix = "P"
	schemaObject       = "object"
	schemaArray        = "array"
	schemaString       = "string"
)

type Check struct {
	lessons  []checkedLesson
	passages []checkedPassage
}

type checkedLesson struct {
	label    string
	lesson   Lesson
	passages []checkedPassage
}

type checkedPassage struct {
	label   string
	passage knownPassage
}

type passageKey struct {
	file string
	text string
}

type checkSchema struct {
	Type                 string   `json:"type"`
	AdditionalProperties bool     `json:"additionalProperties"`
	Required             []string `json:"required"`
	Properties           struct {
		Known knownSchema `json:"known"`
	} `json:"properties"`
}

type knownSchema struct {
	Type  string     `json:"type"`
	Items pairSchema `json:"items"`
}

type pairSchema struct {
	Type                 string   `json:"type"`
	AdditionalProperties bool     `json:"additionalProperties"`
	Required             []string `json:"required"`
	Properties           struct {
		Lesson labelSchema `json:"lesson"`
		By     labelSchema `json:"by"`
	} `json:"properties"`
}

type labelSchema struct {
	Type string   `json:"type"`
	Enum []string `json:"enum"`
}

func NewCheck(found []Lesson, known Known) Check {
	check := Check{}
	labels := map[passageKey]string{}
	for i, lesson := range found {
		checked := checkedLesson{label: lessonLabelPrefix + strconv.Itoa(i+1), lesson: lesson}
		for _, passage := range known.related(lesson, relatedPassages) {
			key := passageKey{file: passage.file, text: passage.text}
			label, shown := labels[key]
			if !shown {
				label = passageLabelPrefix + strconv.Itoa(len(check.passages)+1)
				labels[key] = label
				check.passages = append(check.passages, checkedPassage{label: label, passage: passage})
			}
			checked.passages = append(checked.passages, checkedPassage{label: label, passage: passage})
		}
		check.lessons = append(check.lessons, checked)
	}
	return check
}

func (c Check) Input() string {
	var out strings.Builder
	for _, checked := range c.lessons {
		out.WriteString("--- " + checked.label + " ---\n")
		out.WriteString(checked.lesson.Description + "\n")
		out.WriteString(checked.lesson.Text + "\n")
		out.WriteString("RELATED:\n")
		for _, related := range checked.passages {
			out.WriteString("--- " + related.label + " " + related.passage.file + " ---\n")
			out.WriteString(related.passage.text + "\n")
		}
		out.WriteString("\n")
	}
	return out.String()
}

func (c Check) Schema() (string, error) {
	lessonLabels := make([]string, 0, len(c.lessons))
	for _, checked := range c.lessons {
		lessonLabels = append(lessonLabels, checked.label)
	}
	passageLabels := make([]string, 0, len(c.passages))
	for _, shown := range c.passages {
		passageLabels = append(passageLabels, shown.label)
	}

	pair := pairSchema{Type: schemaObject, Required: []string{"lesson", "by"}}
	pair.Properties.Lesson = labelSchema{Type: schemaString, Enum: lessonLabels}
	pair.Properties.By = labelSchema{Type: schemaString, Enum: slices.Concat(passageLabels, lessonLabels)}
	schema := checkSchema{Type: schemaObject, Required: []string{"known"}}
	schema.Properties.Known = knownSchema{Type: schemaArray, Items: pair}

	out, err := json.Marshal(schema)
	if err != nil {
		return "", domain.Error(err, "encode lesson check schema failed")
	}
	return string(out), nil
}

func (c Check) Parse(output string) (map[string]string, error) {
	var answer struct {
		Known []struct {
			Lesson string `json:"lesson"`
			By     string `json:"by"`
		} `json:"known"`
	}
	decoder := json.NewDecoder(strings.NewReader(output))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&answer); err != nil || !json.Valid([]byte(output)) || answer.Known == nil {
		return nil, domain.Error(domain.ErrValidation, "lesson check answer is not the expected JSON")
	}

	covers := map[string]string{}
	passageCovered := map[string]bool{}
	for i, pair := range answer.Known {
		index := slices.IndexFunc(c.lessons, func(checked checkedLesson) bool { return checked.label == pair.Lesson })
		if index < 0 {
			return nil, domain.Error(domain.ErrValidation, "lesson check names an unknown lesson", slog.Int("entry", i+1))
		}
		name := c.lessons[index].lesson.Name
		passage := slices.IndexFunc(c.passages, func(shown checkedPassage) bool { return shown.label == pair.By })
		other := slices.IndexFunc(c.lessons, func(candidate checkedLesson) bool { return candidate.label == pair.By })
		switch {
		case passage >= 0:
			if !passageCovered[name] {
				covers[name] = c.passages[passage].passage.file
				passageCovered[name] = true
			}
		case other < 0:
			return nil, domain.Error(domain.ErrValidation, "lesson check names an unknown cover", slog.Int("entry", i+1))
		case other != index:
			covers[name] = cmp.Or(covers[name], c.lessons[other].lesson.Name)
		}
	}
	c.breakCoverCycles(covers)
	return covers, nil
}

func (c Check) breakCoverCycles(covers map[string]string) {
	for _, checked := range c.lessons {
		next := covers[checked.lesson.Name]
		for range len(covers) {
			if next == checked.lesson.Name {
				delete(covers, checked.lesson.Name)
				break
			}
			next = covers[next]
		}
	}
}
