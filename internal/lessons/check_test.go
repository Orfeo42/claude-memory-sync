package lessons

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/layout"
)

const (
	queuePassage  = "Drain the queue before a restart, or jobs are lost."
	workerPassage = "Workers read the settings file once at start."
)

func checkLessons() []Lesson {
	return []Lesson{{Name: "one", Description: "queue restart", Text: "Drain it."}, {Name: "two"}, {Name: "three"}}
}

func queueCheck(t *testing.T) Check {
	t.Helper()
	workDir := t.TempDir()
	writeKnownFile(t, workDir, layout.Rule("go.md"), queuePassage+"\n")
	return NewCheck(checkLessons(), readKnownStore(t, workDir))
}

func TestNewCheck(t *testing.T) {
	t.Run("a passage listed by several lessons has one label", func(t *testing.T) {
		workDir := t.TempDir()
		writeKnownFile(t, workDir, layout.Rule("go.md"), queuePassage+"\n")
		found := []Lesson{{Name: "one", Description: "queue restart"}, {Name: "two", Description: "queue restart"}}

		got := NewCheck(found, readKnownStore(t, workDir)).Input()

		assert.Equal(t, 2, strings.Count(got, "--- P1 "+layout.Rule("go.md")+" ---\n"+queuePassage))
		assert.NotContains(t, got, "--- P2 ")
	})

	t.Run("different passages have different labels", func(t *testing.T) {
		workDir := t.TempDir()
		writeKnownFile(t, workDir, layout.Rule("go.md"), queuePassage+"\n\n"+workerPassage+"\n")
		found := []Lesson{{Name: "one", Description: "queue restart"}, {Name: "two", Description: "workers settings"}}

		got := NewCheck(found, readKnownStore(t, workDir)).Input()

		assert.Contains(t, got, "--- P1 "+layout.Rule("go.md")+" ---\n"+queuePassage)
		assert.Contains(t, got, "--- P2 "+layout.Rule("go.md")+" ---\n"+workerPassage)
	})
}

func TestCheckInput(t *testing.T) {
	t.Run("lessons with and without related passages", func(t *testing.T) {
		got := queueCheck(t).Input()

		assert.Equal(t, "--- L1 ---\nqueue restart\nDrain it.\nRELATED:\n--- P1 "+layout.Rule("go.md")+" ---\n"+queuePassage+"\n\n"+
			"--- L2 ---\n\n\nRELATED:\n\n--- L3 ---\n\n\nRELATED:\n\n", got)
	})
}

func TestCheckSchema(t *testing.T) {
	t.Run("labels that exist are the only values", func(t *testing.T) {
		got, err := queueCheck(t).Schema()

		require.NoError(t, err)
		assert.JSONEq(t, `{"type":"object","additionalProperties":false,"required":["known"],"properties":{"known":{"type":"array","items":{`+
			`"type":"object","additionalProperties":false,"required":["lesson","by"],"properties":{`+
			`"lesson":{"type":"string","enum":["L1","L2","L3"]},"by":{"type":"string","enum":["P1","L1","L2","L3"]}}}}}}`, got)
	})

	t.Run("a passage listed by several lessons is one value", func(t *testing.T) {
		workDir := t.TempDir()
		writeKnownFile(t, workDir, layout.Rule("go.md"), queuePassage+"\n")
		found := []Lesson{{Name: "one", Description: "queue restart"}, {Name: "two", Description: "queue restart"}}

		got, err := NewCheck(found, readKnownStore(t, workDir)).Schema()

		require.NoError(t, err)
		assert.Contains(t, got, `"by":{"type":"string","enum":["P1","L1","L2"]}`)
	})

	t.Run("without passages only lessons can cover", func(t *testing.T) {
		got, err := NewCheck(checkLessons()[:2], Known{}).Schema()

		require.NoError(t, err)
		assert.Contains(t, got, `"by":{"type":"string","enum":["L1","L2"]}`)
	})
}

func TestCheckParse(t *testing.T) {
	t.Run("nothing known", func(t *testing.T) {
		got, err := queueCheck(t).Parse(`{"known":[]}`)

		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("passage and lesson covers", func(t *testing.T) {
		got, err := queueCheck(t).Parse(`{"known":[{"lesson":"L1","by":"P1"},{"lesson":"L2","by":"L3"}]}`)

		require.NoError(t, err)
		assert.Equal(t, map[string]string{"one": layout.Rule("go.md"), "two": "three"}, got)
	})

	t.Run("not JSON", func(t *testing.T) {
		_, err := queueCheck(t).Parse("NOTHING")

		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("missing list", func(t *testing.T) {
		_, err := queueCheck(t).Parse(`{}`)

		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("unknown field", func(t *testing.T) {
		_, err := queueCheck(t).Parse(`{"known":[],"more":1}`)

		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("unknown lesson", func(t *testing.T) {
		_, err := queueCheck(t).Parse(`{"known":[{"lesson":"L4","by":"L1"}]}`)

		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("unknown cover", func(t *testing.T) {
		_, err := queueCheck(t).Parse(`{"known":[{"lesson":"L1","by":"P9"}]}`)

		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("passage shown under another lesson", func(t *testing.T) {
		got, err := queueCheck(t).Parse(`{"known":[{"lesson":"L2","by":"P1"}]}`)

		require.NoError(t, err)
		assert.Equal(t, map[string]string{"two": layout.Rule("go.md")}, got)
	})

	t.Run("lesson covering itself is not known", func(t *testing.T) {
		got, err := queueCheck(t).Parse(`{"known":[{"lesson":"L1","by":"L1"}]}`)

		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("passage cover wins over an earlier lesson cover", func(t *testing.T) {
		got, err := queueCheck(t).Parse(`{"known":[{"lesson":"L1","by":"L2"},{"lesson":"L1","by":"P1"},{"lesson":"L2","by":"L1"}]}`)

		require.NoError(t, err)
		assert.Equal(t, map[string]string{"one": layout.Rule("go.md"), "two": "one"}, got)
	})

	t.Run("passage cover wins over a later lesson cover", func(t *testing.T) {
		got, err := queueCheck(t).Parse(`{"known":[{"lesson":"L1","by":"P1"},{"lesson":"L1","by":"L2"}]}`)

		require.NoError(t, err)
		assert.Equal(t, map[string]string{"one": layout.Rule("go.md")}, got)
	})

	t.Run("pair keeps the first", func(t *testing.T) {
		got, err := queueCheck(t).Parse(`{"known":[{"lesson":"L2","by":"L1"},{"lesson":"L1","by":"L2"}]}`)

		require.NoError(t, err)
		assert.Equal(t, map[string]string{"two": "one"}, got)
	})

	t.Run("longer chain keeps the first", func(t *testing.T) {
		got, err := queueCheck(t).Parse(`{"known":[{"lesson":"L1","by":"L2"},{"lesson":"L2","by":"L3"},{"lesson":"L3","by":"L1"}]}`)

		require.NoError(t, err)
		assert.Equal(t, map[string]string{"two": "three", "three": "one"}, got)
	})

	t.Run("cycle not holding the first lesson", func(t *testing.T) {
		got, err := queueCheck(t).Parse(`{"known":[{"lesson":"L1","by":"L2"},{"lesson":"L2","by":"L3"},{"lesson":"L3","by":"L2"}]}`)

		require.NoError(t, err)
		assert.Equal(t, map[string]string{"one": "two", "three": "two"}, got)
	})
}
