package notelinks

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTargets(t *testing.T) {
	t.Run("plain alias and heading forms", func(t *testing.T) {
		assert.Equal(t, []string{"a", "b", "c"}, Targets("[[a]] [[b|alias]] [[c#heading]]\n"))
	})

	t.Run("spaces trimmed and empty ignored", func(t *testing.T) {
		assert.Equal(t, []string{"a"}, Targets("[[  a  ]] [[ ]] [[#only-heading]] [[|alias]]\n"))
	})

	t.Run("deduped in first seen order", func(t *testing.T) {
		assert.Equal(t, []string{"b", "a"}, Targets("[[b]] [[a]] [[b|x]] [[a#h]]\n"))
	})

	t.Run("backtick fence ignored", func(t *testing.T) {
		assert.Equal(t, []string{"after"}, Targets("```go\n[[inside]]\n```\n[[after]]\n"))
	})

	t.Run("tilde fence ignored", func(t *testing.T) {
		assert.Equal(t, []string{"after"}, Targets("~~~\n[[inside]]\n~~~\n[[after]]\n"))
	})

	t.Run("other fence marker does not close fence", func(t *testing.T) {
		assert.Empty(t, Targets("```\n~~~\n[[inside]]\n"))
	})

	t.Run("inline code ignored", func(t *testing.T) {
		assert.Equal(t, []string{"real"}, Targets("`[[code]]` and ``[[double]]`` and [[real]]\n"))
	})

	t.Run("unclosed backtick keeps text", func(t *testing.T) {
		assert.Equal(t, []string{"a"}, Targets("tick ` [[a]]\n"))
	})

	t.Run("escaped bar in table cell", func(t *testing.T) {
		assert.Equal(t, []string{"a"}, Targets("| [[a\\|label]] |\n"))
	})
}

func TestRetarget(t *testing.T) {
	t.Run("plain link", func(t *testing.T) {
		assert.Equal(t, "see [[new]] now\n", Retarget("see [[old]] now\n", []string{"old"}, "new"))
	})

	t.Run("keeps label and anchor", func(t *testing.T) {
		assert.Equal(t, "[[new#part|shown]]", Retarget("[[old#part|shown]]", []string{"old"}, "new"))
	})

	t.Run("keeps escaped bar", func(t *testing.T) {
		assert.Equal(t, "| [[new\\|shown]] |", Retarget("| [[old\\|shown]] |", []string{"old"}, "new"))
	})

	t.Run("any of several old slugs", func(t *testing.T) {
		assert.Equal(t, "[[new]] [[new]]", Retarget("[[a]] [[b]]", []string{"a", "b"}, "new"))
	})

	t.Run("other links untouched", func(t *testing.T) {
		assert.Equal(t, "[[keep]]", Retarget("[[keep]]", []string{"old"}, "new"))
	})

	t.Run("code fence and inline code untouched", func(t *testing.T) {
		body := "```\n[[old]]\n```\n`[[old]]` [[old]]\n"
		assert.Equal(t, "```\n[[old]]\n```\n`[[old]]` [[new]]\n", Retarget(body, []string{"old"}, "new"))
	})
}

func TestUnlink(t *testing.T) {
	t.Run("plain link becomes slug", func(t *testing.T) {
		assert.Equal(t, "see old now\n", Unlink("see [[old]] now\n", []string{"old"}))
	})

	t.Run("label becomes visible text", func(t *testing.T) {
		assert.Equal(t, "see shown now", Unlink("see [[old|shown]] now", []string{"old"}))
	})

	t.Run("anchor is dropped", func(t *testing.T) {
		assert.Equal(t, "old", Unlink("[[old#part]]", []string{"old"}))
	})

	t.Run("other links untouched", func(t *testing.T) {
		assert.Equal(t, "[[keep]] old", Unlink("[[keep]] [[old]]", []string{"old"}))
	})

	t.Run("code fence and inline code untouched", func(t *testing.T) {
		body := "~~~\n[[old]]\n~~~\n`[[old]]` [[old]]"
		assert.Equal(t, "~~~\n[[old]]\n~~~\n`[[old]]` old", Unlink(body, []string{"old"}))
	})
}
