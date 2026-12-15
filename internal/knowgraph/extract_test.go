package knowgraph

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"claude-memory-sync/internal/layout"
)

func TestClassify(t *testing.T) {
	t.Run("memory file", func(t *testing.T) {
		loc, ok := classify(layout.Note("alpha", "a.md"))
		assert.True(t, ok)
		assert.Equal(t, location{id: layout.Note("alpha", "a.md"), kind: KindMemory, project: "alpha"}, loc)
	})

	t.Run("nested memory path is ignored", func(t *testing.T) {
		_, ok := classify(layout.NotesDir("alpha") + "/sub/a.md")
		assert.False(t, ok)
	})

	t.Run("non markdown memory is ignored", func(t *testing.T) {
		_, ok := classify(layout.Note("alpha", "a.txt"))
		assert.False(t, ok)
	})

	t.Run("rule agent and instructions", func(t *testing.T) {
		rule, okRule := classify(layout.Rule("r.md"))
		agent, okAgent := classify(layout.Agent("a.md"))
		claude, okClaude := classify(layout.Instructions())
		assert.True(t, okRule && okAgent && okClaude)
		assert.Equal(t, KindRule, rule.kind)
		assert.Equal(t, KindAgent, agent.kind)
		assert.Equal(t, KindInstructions, claude.kind)
	})

	t.Run("nested rule is ignored", func(t *testing.T) {
		_, ok := classify(layout.RulesDir() + "/sub/r.md")
		assert.False(t, ok)
	})

	t.Run("skill sub file maps to the skill file id", func(t *testing.T) {
		loc, ok := classify(layout.SkillFile("deploy", "scripts/run.sh"))
		assert.True(t, ok)
		assert.Equal(t, layout.Skill("deploy"), loc.id)
		assert.Equal(t, KindSkill, loc.kind)
	})

	t.Run("unrelated path", func(t *testing.T) {
		_, ok := classify("other/file.md")
		assert.False(t, ok)
	})
}

func TestWikiLinks(t *testing.T) {
	t.Run("plain alias and heading forms", func(t *testing.T) {
		assert.Equal(t, []string{"a", "b", "c"}, wikiLinks("[[a]] [[b|alias]] [[c#heading]]\n"))
	})

	t.Run("spaces trimmed and empty ignored", func(t *testing.T) {
		assert.Equal(t, []string{"a"}, wikiLinks("[[  a  ]] [[ ]] [[#only-heading]] [[|alias]]\n"))
	})

	t.Run("deduped in first seen order", func(t *testing.T) {
		assert.Equal(t, []string{"b", "a"}, wikiLinks("[[b]] [[a]] [[b|x]] [[a#h]]\n"))
	})

	t.Run("backtick fence ignored", func(t *testing.T) {
		assert.Equal(t, []string{"after"}, wikiLinks("```go\n[[inside]]\n```\n[[after]]\n"))
	})

	t.Run("tilde fence ignored", func(t *testing.T) {
		assert.Equal(t, []string{"after"}, wikiLinks("~~~\n[[inside]]\n~~~\n[[after]]\n"))
	})

	t.Run("other fence marker does not close fence", func(t *testing.T) {
		assert.Empty(t, wikiLinks("```\n~~~\n[[inside]]\n"))
	})

	t.Run("inline code ignored", func(t *testing.T) {
		assert.Equal(t, []string{"real"}, wikiLinks("`[[code]]` and ``[[double]]`` and [[real]]\n"))
	})

	t.Run("unclosed backtick keeps text", func(t *testing.T) {
		assert.Equal(t, []string{"a"}, wikiLinks("tick ` [[a]]\n"))
	})
}

func TestCountLines(t *testing.T) {
	t.Run("empty", func(t *testing.T) {
		assert.Equal(t, 0, countLines(nil))
	})

	t.Run("trailing newline", func(t *testing.T) {
		assert.Equal(t, 2, countLines([]byte("a\nb\n")))
	})

	t.Run("no trailing newline", func(t *testing.T) {
		assert.Equal(t, 2, countLines([]byte("a\nb")))
	})
}

func TestExtract(t *testing.T) {
	t.Run("frontmatter fields", func(t *testing.T) {
		loc := location{id: layout.Note("p", "x.md"), kind: KindMemory, project: "p"}
		facts := extract(loc, []byte("---\nname: Pretty\ndescription: d\ntype: feedback\n---\n[[t]]\n"), 0)
		assert.Equal(t, "Pretty", facts.Name)
		assert.Equal(t, "d", facts.Description)
		assert.Equal(t, "feedback", facts.Type)
		assert.Equal(t, []string{"t"}, facts.Links)
	})

	t.Run("no frontmatter falls back to stem", func(t *testing.T) {
		loc := location{id: layout.Note("p", "my-note.md"), kind: KindMemory, project: "p"}
		facts := extract(loc, []byte("body [[x]]\n"), 0)
		assert.Equal(t, "my-note", facts.Name)
		assert.Equal(t, []string{"x"}, facts.Links)
	})

	t.Run("malformed frontmatter keeps node with fallbacks", func(t *testing.T) {
		loc := location{id: layout.Note("p", "broken.md"), kind: KindMemory, project: "p"}
		facts := extract(loc, []byte("---\nname: [unclosed\n---\n[[x]]\n"), 0)
		assert.Equal(t, "broken", facts.Name)
		assert.Empty(t, facts.Type)
		assert.Equal(t, []string{"x"}, facts.Links)
	})

	t.Run("skill uses directory name and given bytes", func(t *testing.T) {
		loc := location{id: layout.Skill("deploy"), kind: KindSkill}
		facts := extract(loc, []byte("body\n"), 99)
		assert.Equal(t, "deploy", facts.Name)
		assert.Equal(t, 99, facts.Bytes)
		assert.Equal(t, 1, facts.Lines)
	})

	t.Run("rule with paths is scoped", func(t *testing.T) {
		loc := location{id: layout.Rule("r.md"), kind: KindRule}
		scoped := extract(loc, []byte("---\napplies_to:\n  - \"**/*.go\"\n---\nx\n"), 0)
		unscoped := extract(loc, []byte("x\n"), 0)
		assert.True(t, scoped.Scoped)
		assert.False(t, unscoped.Scoped)
	})
}
