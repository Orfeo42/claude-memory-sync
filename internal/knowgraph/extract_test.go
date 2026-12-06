package knowgraph

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestClassify(t *testing.T) {
	t.Run("memory file", func(t *testing.T) {
		loc, ok := classify("projects/alpha/memory/a.md")
		assert.True(t, ok)
		assert.Equal(t, location{id: "projects/alpha/memory/a.md", kind: KindMemory, project: "alpha"}, loc)
	})

	t.Run("memory index", func(t *testing.T) {
		loc, ok := classify("projects/alpha/memory/MEMORY.md")
		assert.True(t, ok)
		assert.Equal(t, KindIndex, loc.kind)
	})

	t.Run("nested memory path is ignored", func(t *testing.T) {
		_, ok := classify("projects/alpha/memory/sub/a.md")
		assert.False(t, ok)
	})

	t.Run("non markdown memory is ignored", func(t *testing.T) {
		_, ok := classify("projects/alpha/memory/a.txt")
		assert.False(t, ok)
	})

	t.Run("rule agent and claude md", func(t *testing.T) {
		rule, okRule := classify("global/rules/r.md")
		agent, okAgent := classify("global/agents/a.md")
		claude, okClaude := classify("global/CLAUDE.md")
		assert.True(t, okRule && okAgent && okClaude)
		assert.Equal(t, KindRule, rule.kind)
		assert.Equal(t, KindAgent, agent.kind)
		assert.Equal(t, KindClaudeMD, claude.kind)
	})

	t.Run("nested rule is ignored", func(t *testing.T) {
		_, ok := classify("global/rules/sub/r.md")
		assert.False(t, ok)
	})

	t.Run("skill sub file maps to SKILL.md id", func(t *testing.T) {
		loc, ok := classify("global/skills/deploy/scripts/run.sh")
		assert.True(t, ok)
		assert.Equal(t, "global/skills/deploy/SKILL.md", loc.id)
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

func TestIndexTargets(t *testing.T) {
	dir := "projects/alpha/memory"

	t.Run("relative md links resolved in dir", func(t *testing.T) {
		got := indexTargets("[a](a.md) [b](./b.md#anchor) [c](c.md \"title\")", dir)
		assert.Equal(t, []string{dir + "/a.md", dir + "/b.md", dir + "/c.md"}, got)
	})

	t.Run("schemes non md and out of dir are skipped", func(t *testing.T) {
		got := indexTargets("[x](https://e.com/x.md) [y](mailto:a@b.md) [z](z.txt) [up](../x.md) [sub](s/x.md) [self](MEMORY.md)", dir)
		assert.Empty(t, got)
	})

	t.Run("deduped", func(t *testing.T) {
		assert.Equal(t, []string{dir + "/a.md"}, indexTargets("[a](a.md) [again](./a.md)", dir))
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
		loc := location{id: "projects/p/memory/x.md", kind: KindMemory, project: "p"}
		facts := extract(loc, []byte("---\nname: Pretty\ndescription: d\ntype: feedback\n---\n[[t]]\n"), 0)
		assert.Equal(t, "Pretty", facts.Name)
		assert.Equal(t, "d", facts.Description)
		assert.Equal(t, "feedback", facts.Type)
		assert.Equal(t, []string{"t"}, facts.Links)
	})

	t.Run("no frontmatter falls back to stem", func(t *testing.T) {
		loc := location{id: "projects/p/memory/my-note.md", kind: KindMemory, project: "p"}
		facts := extract(loc, []byte("body [[x]]\n"), 0)
		assert.Equal(t, "my-note", facts.Name)
		assert.Equal(t, []string{"x"}, facts.Links)
	})

	t.Run("malformed frontmatter keeps node with fallbacks", func(t *testing.T) {
		loc := location{id: "projects/p/memory/broken.md", kind: KindMemory, project: "p"}
		facts := extract(loc, []byte("---\nname: [unclosed\n---\n[[x]]\n"), 0)
		assert.Equal(t, "broken", facts.Name)
		assert.Empty(t, facts.Type)
		assert.Equal(t, []string{"x"}, facts.Links)
	})

	t.Run("index node is named after its project", func(t *testing.T) {
		loc := location{id: "projects/HOME-foo/memory/MEMORY.md", kind: KindIndex, project: "HOME-foo"}
		facts := extract(loc, []byte("# Memory index\n"), 0)
		assert.Equal(t, "HOME-foo", facts.Name)
	})

	t.Run("index frontmatter name does not override the project", func(t *testing.T) {
		loc := location{id: "projects/HOME-foo/memory/MEMORY.md", kind: KindIndex, project: "HOME-foo"}
		facts := extract(loc, []byte("---\nname: other\n---\n"), 0)
		assert.Equal(t, "HOME-foo", facts.Name)
	})

	t.Run("skill uses directory name and given bytes", func(t *testing.T) {
		loc := location{id: "global/skills/deploy/SKILL.md", kind: KindSkill}
		facts := extract(loc, []byte("body\n"), 99)
		assert.Equal(t, "deploy", facts.Name)
		assert.Equal(t, 99, facts.Bytes)
		assert.Equal(t, 1, facts.Lines)
	})

	t.Run("rule with paths is scoped", func(t *testing.T) {
		loc := location{id: "global/rules/r.md", kind: KindRule}
		scoped := extract(loc, []byte("---\npaths:\n  - \"**/*.go\"\n---\nx\n"), 0)
		unscoped := extract(loc, []byte("x\n"), 0)
		assert.True(t, scoped.Scoped)
		assert.False(t, unscoped.Scoped)
	})
}
