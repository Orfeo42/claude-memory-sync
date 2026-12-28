package lessons

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/guardrails"
)

var (
	parseAsked    = time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC)
	parseAnswered = parseAsked.Add(time.Minute)
	parseBatch    = Batch{Passages: []PlacedPassage{
		{At: parseAsked, Text: "[user] Never restart the **queue** by hand, it\nloses the \"pending\" jobs.\n\nSecond paragraph about alpha-pc and its disk."},
		{At: parseAnswered, Text: "[final answer] The root cause was a stale lock file."},
	}}
)

const (
	goodEvidence    = "never restart the queue by hand, it loses"
	goodDescription = "Do not restart the queue by hand"
	goodBody        = "Restarting the queue loses pending jobs."
)

func lessonsJSON(t *testing.T, answered ...Lesson) string {
	t.Helper()
	out, err := json.Marshal(struct {
		Lessons []Lesson `json:"lessons"`
	}{Lessons: append([]Lesson{}, answered...)})
	require.NoError(t, err)
	return string(out)
}

func answeredLesson(name, description, noteType, evidence, text string) Lesson {
	return Lesson{Name: name, Description: description, Type: noteType, Evidence: evidence, Text: text}
}

func requireDropped(t *testing.T, answered Lesson, name, reason string) {
	t.Helper()
	got, err := Parse(lessonsJSON(t, answered), parseBatch)
	require.NoError(t, err)
	assert.Empty(t, got.Lessons)
	assert.Equal(t, []Dropped{{Name: name, Reason: reason}}, got.Dropped)
}

func TestParse(t *testing.T) {
	good := answeredLesson("a", goodDescription, "project", goodEvidence, goodBody)

	t.Run("usable lesson", func(t *testing.T) {
		got, err := Parse(lessonsJSON(t, answeredLesson("Queue_Restart", "  Do not restart\nthe queue by hand ", "feedback", " "+goodEvidence+" ", goodBody+"\n")), parseBatch)

		require.NoError(t, err)
		assert.Empty(t, got.Dropped)
		assert.Equal(t, []Lesson{{Name: "queue-restart", Description: goodDescription, Type: "feedback", Evidence: goodEvidence, Text: goodBody, SaidAt: parseAsked}}, got.Lessons)
	})

	t.Run("empty list", func(t *testing.T) {
		got, err := Parse(`{"lessons":[]}`, parseBatch)

		require.NoError(t, err)
		assert.Equal(t, Parsed{}, got)
	})

	t.Run("evidence with quotes, backslashes and backticks", func(t *testing.T) {
		source := Batch{Passages: []PlacedPassage{{At: parseAsked, Text: "[user] The pattern \\d matches \"digits\" only in `grep` here."}}}
		evidence := "The pattern \\d matches \"digits\" only in `grep`"

		got, err := Parse(lessonsJSON(t, answeredLesson("a", goodDescription, "project", evidence, goodBody)), source)

		require.NoError(t, err)
		require.Len(t, got.Lessons, 1)
		assert.Equal(t, evidence, got.Lessons[0].Evidence)
	})

	t.Run("quote in one passage takes the time of that passage", func(t *testing.T) {
		got, err := Parse(lessonsJSON(t, answeredLesson("a", goodDescription, "project", "The root cause was a stale lock", goodBody)), parseBatch)

		require.NoError(t, err)
		require.Len(t, got.Lessons, 1)
		assert.Equal(t, parseAnswered, got.Lessons[0].SaidAt)
	})

	t.Run("quote in two sessions takes the newest time", func(t *testing.T) {
		newest := parseAsked.Add(time.Hour)
		batch := Batch{Passages: []PlacedPassage{
			{At: newest, Text: "[user] " + goodEvidence},
			{At: parseAsked, Text: "[user] " + goodEvidence},
		}}

		got, err := Parse(lessonsJSON(t, good), batch)

		require.NoError(t, err)
		require.Len(t, got.Lessons, 1)
		assert.Equal(t, newest, got.Lessons[0].SaidAt)
	})

	t.Run("quote across the lines of one passage", func(t *testing.T) {
		got, err := Parse(lessonsJSON(t, answeredLesson("a", goodDescription, "project", "by hand, it loses the pending jobs.", goodBody)), parseBatch)

		require.NoError(t, err)
		require.Len(t, got.Lessons, 1)
		assert.Equal(t, parseAsked, got.Lessons[0].SaidAt)
	})

	t.Run("prose instead of an answer", func(t *testing.T) {
		_, err := Parse("I found no lasting lesson.\n", parseBatch)

		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("empty answer", func(t *testing.T) {
		_, err := Parse("", parseBatch)

		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("missing list", func(t *testing.T) {
		_, err := Parse(`{}`, parseBatch)

		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("unknown field", func(t *testing.T) {
		_, err := Parse(`{"lessons":[],"deletes":["a"]}`, parseBatch)

		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("text after the answer", func(t *testing.T) {
		_, err := Parse(`{"lessons":[]} done`, parseBatch)

		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("long name", func(t *testing.T) {
		name := strings.Repeat("a", maxNameRunes+1)

		requireDropped(t, answeredLesson(name, goodDescription, "project", goodEvidence, goodBody), "lesson 1", reasonLongName)
	})

	t.Run("long description", func(t *testing.T) {
		requireDropped(t, answeredLesson("a", strings.Repeat("è", maxDescriptionRunes+1), "project", goodEvidence, goodBody), "a", reasonLongDesc)
	})

	t.Run("long evidence", func(t *testing.T) {
		requireDropped(t, answeredLesson("a", goodDescription, "project", strings.Repeat("è", maxEvidenceRunes+1), goodBody), "a", reasonLongEvidence)
	})

	t.Run("evidence after a blank line inside one passage", func(t *testing.T) {
		got, err := Parse(lessonsJSON(t, answeredLesson("a", goodDescription, "project", "loses the pending jobs. Second paragraph", goodBody)), parseBatch)

		require.NoError(t, err)
		assert.Len(t, got.Lessons, 1)
	})

	t.Run("evidence across two passages", func(t *testing.T) {
		requireDropped(t, answeredLesson("a", goodDescription, "project", "and its disk. [final answer] The root", goodBody), "a", reasonUnseenEvidence)
	})

	t.Run("evidence not in source", func(t *testing.T) {
		requireDropped(t, answeredLesson("a", goodDescription, "project", "something that nobody ever said", goodBody), "a", reasonUnseenEvidence)
	})

	t.Run("short evidence", func(t *testing.T) {
		requireDropped(t, answeredLesson("a", goodDescription, "project", "stale lock", goodBody), "a", reasonShortEvidence)
	})

	t.Run("evidence of ignored characters only", func(t *testing.T) {
		requireDropped(t, answeredLesson("a", goodDescription, "project", strings.Repeat("*", minEvidenceRunes), goodBody), "a", reasonShortEvidence)
	})

	t.Run("missing evidence", func(t *testing.T) {
		requireDropped(t, answeredLesson("a", goodDescription, "project", "", goodBody), "a", reasonShortEvidence)
	})

	t.Run("name with an extension, spaces and signs becomes a file name", func(t *testing.T) {
		got, err := Parse(lessonsJSON(t, answeredLesson(" ../Retry_limit: node.js.md", goodDescription, "project", goodEvidence, goodBody)), parseBatch)
		require.NoError(t, err)
		require.Len(t, got.Lessons, 1)
		assert.Equal(t, "retry-limit-node-js", got.Lessons[0].Name)
	})

	t.Run("name without a letter or digit", func(t *testing.T) {
		requireDropped(t, answeredLesson("../", goodDescription, "project", goodEvidence, goodBody), "lesson 1", reasonBadName)
	})

	t.Run("reserved name", func(t *testing.T) {
		requireDropped(t, answeredLesson("MEMORY", goodDescription, "project", goodEvidence, goodBody), "lesson 1", reasonBadName)
	})

	t.Run("secret in the name", func(t *testing.T) {
		name := "ghp_" + strings.Repeat("a1B2", 9)

		requireDropped(t, answeredLesson(name, goodDescription, "project", goodEvidence, goodBody), "lesson 1", reasonLeak)
	})

	t.Run("hidden character in the name", func(t *testing.T) {
		requireDropped(t, answeredLesson("a\u202eb", goodDescription, "project", goodEvidence, goodBody), "lesson 1", reasonHidden)
	})

	t.Run("dropped name is the position in the answer", func(t *testing.T) {
		got, err := Parse(lessonsJSON(t, good, answeredLesson("...", goodDescription, "project", goodEvidence, goodBody)), parseBatch)

		require.NoError(t, err)
		assert.Len(t, got.Lessons, 1)
		assert.Equal(t, []Dropped{{Name: "lesson 2", Reason: reasonBadName}}, got.Dropped)
	})

	t.Run("missing description", func(t *testing.T) {
		requireDropped(t, answeredLesson("a", " ", "project", goodEvidence, goodBody), "a", reasonNoDescription)
	})

	t.Run("wrong type", func(t *testing.T) {
		requireDropped(t, answeredLesson("a", goodDescription, "reference", goodEvidence, goodBody), "a", reasonBadType)
	})

	t.Run("empty text", func(t *testing.T) {
		requireDropped(t, answeredLesson("a", goodDescription, "project", goodEvidence, "  "), "a", reasonNoText)
	})

	t.Run("secret", func(t *testing.T) {
		token := "ghp_" + strings.Repeat("a1B2", 9)

		requireDropped(t, answeredLesson("a", goodDescription, "project", goodEvidence, "token "+token), "lesson 1", reasonLeak)
	})

	t.Run("hidden character", func(t *testing.T) {
		requireDropped(t, answeredLesson("a", goodDescription, "project", goodEvidence, "bo\u202edy"), "lesson 1", reasonHidden)
	})

	t.Run("hidden character in the description", func(t *testing.T) {
		requireDropped(t, answeredLesson("a", "bo\u202edy", "project", goodEvidence, goodBody), "lesson 1", reasonHidden)
	})

	t.Run("same name twice keeps the first", func(t *testing.T) {
		second := answeredLesson("A", goodDescription, "project", goodEvidence, "second")

		got, err := Parse(lessonsJSON(t, good, second), parseBatch)

		require.NoError(t, err)
		require.Len(t, got.Lessons, 1)
		assert.Equal(t, goodBody, got.Lessons[0].Text)
		assert.Equal(t, []Dropped{{Name: "a", Reason: reasonDuplicate}}, got.Dropped)
	})
}

func TestLessonNote(t *testing.T) {
	t.Run("neutral note without evidence", func(t *testing.T) {
		got := Lesson{Name: "a", Description: "d: with colon", Type: "project", Evidence: "hidden words", Text: "body"}.Note()

		assert.Equal(t, "---\nname: a\ndescription: 'd: with colon'\ntype: project\n---\n\nbody\n", string(got))
		require.NoError(t, guardrails.ValidateFrontmatter(got))
	})

	t.Run("carries the time the lesson was said", func(t *testing.T) {
		got := Lesson{Name: "a", Description: "d", Type: "project", Text: "body", SaidAt: parseAsked}.Note()

		assert.Equal(t, "---\nname: a\ndescription: d\ntype: project\nupdated: 2026-01-02T10:00:00.000Z\n---\n\nbody\n", string(got))
		require.NoError(t, guardrails.ValidateFrontmatter(got))
	})

	t.Run("long description stays valid", func(t *testing.T) {
		got := Lesson{Name: "true", Description: strings.Repeat("long words: here ", 30) + "end", Type: "feedback", Text: "body"}.Note()

		require.NoError(t, guardrails.ValidateFrontmatter(got))
	})
}
