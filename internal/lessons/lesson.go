package lessons

import (
	"bytes"
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/frontmatter"
	"claude-memory-sync/internal/guardrails"
	"claude-memory-sync/internal/tooladapter/supported"
)

const (
	typeProject         = "project"
	minEvidenceRunes    = 15
	noteExtension       = ".md"
	sessionHeaderPrefix = "=== session "
	frontmatterFence    = "---"
	maxNameRunes        = 120
	maxDescriptionRunes = 500
	maxEvidenceRunes    = 500
	unnamedPrefix       = "lesson "
)

const (
	reasonBadName        = "bad file name"
	reasonDuplicate      = "same name twice in one output"
	reasonLeak           = "contains a secret"
	reasonHidden         = "contains a hidden character"
	reasonNoDescription  = "missing description"
	reasonBadType        = "type is not feedback or project"
	reasonNoText         = "empty body"
	reasonShortEvidence  = "evidence is missing or too short"
	reasonUnseenEvidence = "evidence not found in the sessions"
	reasonLongName       = "name is too long"
	reasonLongDesc       = "description is too long"
	reasonLongEvidence   = "evidence is too long"
)

const ExtractSchema = `{"type":"object","additionalProperties":false,"required":["lessons"],"properties":{` +
	`"lessons":{"type":"array","items":{"type":"object","additionalProperties":false,` +
	`"required":["name","description","type","text","evidence"],"properties":{` +
	`"name":{"type":"string"},"description":{"type":"string"},` +
	`"type":{"type":"string","enum":["` + frontmatter.TypeFeedback + `","` + typeProject + `"]},` +
	`"text":{"type":"string"},"evidence":{"type":"string"}}}}}}`

var nameSeparators = regexp.MustCompile(`[^a-z0-9]+`)

func Parse(output, source string) (Parsed, error) {
	var answer struct {
		Lessons []Lesson `json:"lessons"`
	}
	decoder := json.NewDecoder(strings.NewReader(output))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&answer); err != nil || !json.Valid([]byte(output)) || answer.Lessons == nil {
		return Parsed{}, domain.Error(domain.ErrValidation, "lesson answer is not the expected JSON")
	}

	passages := sourcePassages(source)
	reserved := supported.Registry().ReservesNoteFile
	seen := map[string]bool{}
	parsed := Parsed{}
	for i, answered := range answer.Lessons {
		position := unnamedPrefix + strconv.Itoa(i+1)
		normalized, err := guardrails.NormalizeFilename(fileName(answered.Name), reserved)
		if err != nil {
			parsed.Dropped = append(parsed.Dropped, Dropped{Name: position, Reason: reasonBadName})
			continue
		}
		name := strings.TrimSuffix(normalized, noteExtension)
		if seen[name] {
			parsed.Dropped = append(parsed.Dropped, Dropped{Name: name, Reason: reasonDuplicate})
			continue
		}
		lesson := Lesson{
			Name:        name,
			Description: strings.Join(strings.Fields(answered.Description), " "),
			Type:        answered.Type,
			Text:        strings.TrimSpace(answered.Text),
			Evidence:    strings.TrimSpace(answered.Evidence),
		}
		reason := rejection(answered, lesson, passages)
		if reason != "" {
			if slices.Contains([]string{reasonLeak, reasonHidden, reasonLongName}, reason) {
				name = position
			}
			parsed.Dropped = append(parsed.Dropped, Dropped{Name: name, Reason: reason})
			continue
		}
		seen[name] = true
		parsed.Lessons = append(parsed.Lessons, lesson)
	}
	return parsed, nil
}

func fileName(answered string) string {
	name := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(answered)), noteExtension)
	return strings.Trim(nameSeparators.ReplaceAllString(name, "-"), "-") + noteExtension
}

func rejection(answered, lesson Lesson, passages []string) string {
	quoted := normalizeEvidence(lesson.Evidence)
	scanned := []byte(strings.Join([]string{answered.Name, answered.Description, answered.Text, answered.Evidence, string(lesson.Note())}, "\n"))
	switch {
	case guardrails.ScanSecrets(scanned) != nil:
		return reasonLeak
	case guardrails.ScanHidden(scanned) != nil:
		return reasonHidden
	}
	if reason := fieldRejection(lesson); reason != "" {
		return reason
	}
	switch {
	case utf8.RuneCountInString(quoted) < minEvidenceRunes:
		return reasonShortEvidence
	case !slices.ContainsFunc(passages, func(passage string) bool { return strings.Contains(passage, quoted) }):
		return reasonUnseenEvidence
	}
	return ""
}

func fieldRejection(lesson Lesson) string {
	switch {
	case utf8.RuneCountInString(lesson.Name) > maxNameRunes:
		return reasonLongName
	case utf8.RuneCountInString(lesson.Description) > maxDescriptionRunes:
		return reasonLongDesc
	case utf8.RuneCountInString(lesson.Evidence) > maxEvidenceRunes:
		return reasonLongEvidence
	case lesson.Description == "":
		return reasonNoDescription
	case !slices.Contains([]string{frontmatter.TypeFeedback, typeProject}, lesson.Type):
		return reasonBadType
	case lesson.Text == "":
		return reasonNoText
	}
	return ""
}

func (l Lesson) Note() []byte {
	var note bytes.Buffer
	note.WriteString(frontmatterFence + "\n")
	note.WriteString("name: " + frontmatter.Scalar(l.Name) + "\n")
	note.WriteString("description: " + frontmatter.Scalar(l.Description) + "\n")
	note.WriteString("type: " + frontmatter.Scalar(l.Type) + "\n")
	note.WriteString(frontmatterFence + "\n\n")
	note.WriteString(l.Text + "\n")
	return note.Bytes()
}

func normalizeEvidence(text string) string {
	noise := strings.NewReplacer(`"`, "", "'", "", "’", "", "`", "", "*", "", `\`, "")
	return strings.Join(strings.Fields(noise.Replace(strings.ToLower(text))), " ")
}

func sourcePassages(source string) []string {
	starts := []string{
		"[" + string(CategoryUser) + "] ",
		"[" + string(CategoryAnswer) + "] ",
		"[" + string(CategoryBetween) + "] ",
		sessionHeaderPrefix,
	}
	var passages []string
	var current strings.Builder
	for line := range strings.Lines(source) {
		if slices.ContainsFunc(starts, func(start string) bool { return strings.HasPrefix(line, start) }) {
			passages = append(passages, normalizeEvidence(current.String()))
			current.Reset()
		}
		current.WriteString(line)
	}
	return append(passages, normalizeEvidence(current.String()))
}
