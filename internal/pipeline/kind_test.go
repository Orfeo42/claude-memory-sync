package pipeline

import (
	"testing"

	"claude-memory-sync/internal/layout"

	"claude-memory-sync/internal/domain"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseKind(t *testing.T) {
	t.Run("accepts every known kind", func(t *testing.T) {
		got, err := ParseKind("skill")
		require.NoError(t, err)
		assert.Equal(t, KindSkill, got)

		got, err = ParseKind("rule")
		require.NoError(t, err)
		assert.Equal(t, KindRule, got)

		got, err = ParseKind("agent")
		require.NoError(t, err)
		assert.Equal(t, KindAgent, got)

		got, err = ParseKind("global")
		require.NoError(t, err)
		assert.Equal(t, KindGlobal, got)

		got, err = ParseKind("project-entry")
		require.NoError(t, err)
		assert.Equal(t, KindProjectEntry, got)

		got, err = ParseKind("bug")
		require.NoError(t, err)
		assert.Equal(t, KindBug, got)

		got, err = ParseKind("one-time-task")
		require.NoError(t, err)
		assert.Equal(t, KindOneTimeTask, got)

		got, err = ParseKind("code-change")
		require.NoError(t, err)
		assert.Equal(t, KindCodeChange, got)
	})

	t.Run("rejects unknown kind", func(t *testing.T) {
		_, err := ParseKind("bogus")
		require.ErrorIs(t, err, domain.ErrValidation)
	})
}

func TestKindOf(t *testing.T) {
	t.Run("skill", func(t *testing.T) {
		assert.Equal(t, KindSkill, KindOf(layout.Skill("foo")))
	})

	t.Run("rule", func(t *testing.T) {
		assert.Equal(t, KindRule, KindOf(layout.Rule("go.md")))
	})

	t.Run("agent", func(t *testing.T) {
		assert.Equal(t, KindAgent, KindOf(layout.Agent("impl.md")))
	})

	t.Run("global", func(t *testing.T) {
		assert.Equal(t, KindGlobal, KindOf(layout.Instructions()))
	})

	t.Run("project entry", func(t *testing.T) {
		assert.Equal(t, KindProjectEntry, KindOf(layout.Note("p", "note.md")))
	})

	t.Run("bug prefix", func(t *testing.T) {
		assert.Equal(t, KindBug, KindOf(layout.Note("p", "bug-x.md")))
	})

	t.Run("task prefix", func(t *testing.T) {
		assert.Equal(t, KindOneTimeTask, KindOf(layout.Note("p", "task-x.md")))
	})

	t.Run("todo prefix", func(t *testing.T) {
		assert.Equal(t, KindCodeChange, KindOf(layout.Note("p", "todo-x.md")))
	})
}

func TestGroupOf(t *testing.T) {
	t.Run("skill group is the skill directory", func(t *testing.T) {
		assert.Equal(t, "foo", GroupOf(layout.Skill("foo")))
		assert.Equal(t, "foo", GroupOf(layout.SkillFile("foo", "sub/x.md")))
	})

	t.Run("non skill group is the base name", func(t *testing.T) {
		assert.Equal(t, "go.md", GroupOf(layout.Rule("go.md")))
		assert.Equal(t, "note.md", GroupOf(layout.Note("p", "note.md")))
	})

	t.Run("skill path without a file falls back to base name", func(t *testing.T) {
		assert.Equal(t, "foo", GroupOf(layout.SkillDir("foo")))
	})
}

func TestPathspecOf(t *testing.T) {
	t.Run("project target", func(t *testing.T) {
		assert.Equal(t, layout.ProjectDir("p"), PathspecOf(layout.Note("p", "note.md")))
	})

	t.Run("rule target", func(t *testing.T) {
		assert.Equal(t, layout.RulesDir(), PathspecOf(layout.Rule("go.md")))
	})

	t.Run("agent target", func(t *testing.T) {
		assert.Equal(t, layout.AgentsDir(), PathspecOf(layout.Agent("impl.md")))
	})

	t.Run("skill target", func(t *testing.T) {
		assert.Equal(t, layout.SkillsDir(), PathspecOf(layout.Skill("foo")))
	})

	t.Run("instructions target", func(t *testing.T) {
		assert.Equal(t, layout.Instructions(), PathspecOf(layout.Instructions()))
	})
}
