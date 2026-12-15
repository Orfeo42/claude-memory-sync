package layout

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBuilders(t *testing.T) {
	t.Run("Instructions", func(t *testing.T) {
		require.Equal(t, "global/CLAUDE.md", Instructions())
	})
	t.Run("SharedDir", func(t *testing.T) {
		require.Equal(t, "global", SharedDir())
	})
	t.Run("RulesDir", func(t *testing.T) {
		require.Equal(t, "global/rules", RulesDir())
	})
	t.Run("Rule", func(t *testing.T) {
		require.Equal(t, "global/rules/git.md", Rule("git.md"))
		require.Equal(t, Place{Kind: KindRule, Name: "git", File: "git.md"}, Classify(Rule("git.md")))
	})
	t.Run("SkillsDir", func(t *testing.T) {
		require.Equal(t, "global/skills", SkillsDir())
	})
	t.Run("SkillDir", func(t *testing.T) {
		require.Equal(t, "global/skills/x", SkillDir("x"))
	})
	t.Run("Skill", func(t *testing.T) {
		require.Equal(t, "global/skills/x/SKILL.md", Skill("x"))
		require.Equal(t, Place{Kind: KindSkill, Name: "x", File: "SKILL.md"}, Classify(Skill("x")))
	})
	t.Run("SkillFile", func(t *testing.T) {
		require.Equal(t, "global/skills/x/bin/run", SkillFile("x", "bin/run"))
		require.Equal(t, Place{Kind: KindSkillFile, Name: "x", File: "bin/run"}, Classify(SkillFile("x", "bin/run")))
	})
	t.Run("AgentsDir", func(t *testing.T) {
		require.Equal(t, "global/agents", AgentsDir())
	})
	t.Run("Agent", func(t *testing.T) {
		require.Equal(t, "global/agents/a.md", Agent("a.md"))
		require.Equal(t, Place{Kind: KindAgent, Name: "a", File: "a.md"}, Classify(Agent("a.md")))
	})
	t.Run("ProjectsDir", func(t *testing.T) {
		require.Equal(t, "projects", ProjectsDir())
	})
	t.Run("ProjectDir", func(t *testing.T) {
		require.Equal(t, "projects/k", ProjectDir("k"))
	})
	t.Run("NotesDir", func(t *testing.T) {
		require.Equal(t, "projects/k/memory", NotesDir("k"))
	})
	t.Run("Note", func(t *testing.T) {
		require.Equal(t, "projects/k/memory/n.md", Note("k", "n.md"))
		require.Equal(t, Place{Kind: KindNote, Project: "k", Name: "n", File: "n.md"}, Classify(Note("k", "n.md")))
	})
	t.Run("NotesIndex", func(t *testing.T) {
		require.Equal(t, "projects/k/memory/MEMORY.md", NotesIndex("k"))
		require.Equal(t, Place{Kind: KindNotesIndex, Project: "k", File: "MEMORY.md"}, Classify(NotesIndex("k")))
	})
	t.Run("NotesIndexName", func(t *testing.T) {
		require.Equal(t, "MEMORY.md", NotesIndexName())
	})
	t.Run("SkillFileName", func(t *testing.T) {
		require.Equal(t, "SKILL.md", SkillFileName())
	})
	t.Run("TopicsDir", func(t *testing.T) {
		require.Equal(t, "topics", TopicsDir())
	})
	t.Run("Topic", func(t *testing.T) {
		require.Equal(t, "topics/s.md", Topic("s"))
		require.Equal(t, Place{Kind: KindTopic, Name: "s", File: "s.md"}, Classify(Topic("s")))
	})
	t.Run("TopicsIndex", func(t *testing.T) {
		require.Equal(t, "topics/INDEX.md", TopicsIndex())
		require.Equal(t, Place{Kind: KindTopicsIndex, File: "INDEX.md"}, Classify(TopicsIndex()))
	})
	t.Run("ArchiveDir", func(t *testing.T) {
		require.Equal(t, "archive", ArchiveDir())
	})
	t.Run("ArchivedNote", func(t *testing.T) {
		require.Equal(t, "archive/projects/k/memory/n.md", ArchivedNote("k", "n.md"))
		require.Equal(t, Place{Kind: KindArchivedNote, Project: "k", Name: "n", File: "n.md"}, Classify(ArchivedNote("k", "n.md")))
	})
	t.Run("PlainDir", func(t *testing.T) {
		require.Equal(t, "roots", PlainDir())
	})
	t.Run("PlainFile", func(t *testing.T) {
		require.Equal(t, "roots/tool/a/b", PlainFile("tool", "a/b"))
		require.Equal(t, Place{Kind: KindPlain, Name: "tool", File: "a/b"}, Classify(PlainFile("tool", "a/b")))
	})
	t.Run("ListsFile", func(t *testing.T) {
		require.Equal(t, "sync.yaml", ListsFile())
	})
	t.Run("NotesGlob", func(t *testing.T) {
		require.Equal(t, "projects/*/memory", NotesGlob())
	})
	t.Run("Instructions round trip", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindInstructions, File: "CLAUDE.md"}, Classify(Instructions()))
	})
}

func TestConfigAreas(t *testing.T) {
	t.Run("values", func(t *testing.T) {
		require.Equal(t, []string{"global", "roots"}, ConfigAreas())
	})
	t.Run("independent slices", func(t *testing.T) {
		first := ConfigAreas()
		first[0] = "changed"
		require.Equal(t, []string{"global", "roots"}, ConfigAreas())
	})
}

func TestClassify(t *testing.T) {
	t.Run("instructions", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindInstructions, File: "CLAUDE.md"}, Classify("global/CLAUDE.md"))
	})
	t.Run("rule", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindRule, Name: "git", File: "git.md"}, Classify("global/rules/git.md"))
	})
	t.Run("rule nested is other", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("global/rules/sub/git.md"))
	})
	t.Run("rule without md is other", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("global/rules/git.txt"))
	})
	t.Run("rules dir itself is other", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("global/rules"))
	})
	t.Run("skill", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindSkill, Name: "x", File: "SKILL.md"}, Classify("global/skills/x/SKILL.md"))
	})
	t.Run("skill file", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindSkillFile, Name: "x", File: "ref.md"}, Classify("global/skills/x/ref.md"))
	})
	t.Run("skill file nested", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindSkillFile, Name: "x", File: "bin/run"}, Classify("global/skills/x/bin/run"))
	})
	t.Run("nested SKILL.md is skill file", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindSkillFile, Name: "x", File: "sub/SKILL.md"}, Classify("global/skills/x/sub/SKILL.md"))
	})
	t.Run("file directly under skills is other", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("global/skills/readme.md"))
	})
	t.Run("agent", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindAgent, Name: "a", File: "a.md"}, Classify("global/agents/a.md"))
	})
	t.Run("agent nested is other", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("global/agents/sub/a.md"))
	})
	t.Run("agent without md is other", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("global/agents/a.txt"))
	})
	t.Run("other global", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("global/settings.json"))
	})
	t.Run("notes index", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindNotesIndex, Project: "k", File: "MEMORY.md"}, Classify("projects/k/memory/MEMORY.md"))
	})
	t.Run("note", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindNote, Project: "k", Name: "n", File: "n.md"}, Classify("projects/k/memory/n.md"))
	})
	t.Run("note nested is other with project", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther, Project: "k"}, Classify("projects/k/memory/sub/n.md"))
	})
	t.Run("note without md is other with project", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther, Project: "k"}, Classify("projects/k/memory/n.txt"))
	})
	t.Run("project other dir", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther, Project: "k"}, Classify("projects/k/other/n.md"))
	})
	t.Run("project dir only", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther, Project: "k"}, Classify("projects/k"))
	})
	t.Run("projects dir only", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("projects"))
	})
	t.Run("topics index", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindTopicsIndex, File: "INDEX.md"}, Classify("topics/INDEX.md"))
	})
	t.Run("topic", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindTopic, Name: "s", File: "s.md"}, Classify("topics/s.md"))
	})
	t.Run("topic nested is other", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("topics/a/s.md"))
	})
	t.Run("topic without md is other", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("topics/s.txt"))
	})
	t.Run("archived note", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindArchivedNote, Project: "k", Name: "n", File: "n.md"}, Classify("archive/projects/k/memory/n.md"))
	})
	t.Run("archived non markdown keeps name", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindArchivedNote, Project: "k", Name: "n.bin", File: "n.bin"}, Classify("archive/projects/k/memory/n.bin"))
	})
	t.Run("archive nested is other", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("archive/projects/k/memory/sub/n.md"))
	})
	t.Run("archive elsewhere is other", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("archive/misc/n.md"))
	})
	t.Run("plain", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindPlain, Name: "tool", File: "a/b"}, Classify("roots/tool/a/b"))
	})
	t.Run("plain single file", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindPlain, Name: "tool", File: "a"}, Classify("roots/tool/a"))
	})
	t.Run("plain without rel is other", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("roots/tool"))
	})
	t.Run("roots dir only is other", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("roots"))
	})
	t.Run("root file", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("sync.yaml"))
	})
	t.Run("unknown dir", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("misc/a.md"))
	})
	t.Run("empty path", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify(""))
	})
	t.Run("leading slash", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("/global/CLAUDE.md"))
	})
	t.Run("trailing slash", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("global/rules/git.md/"))
	})
	t.Run("empty segment", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("global//rules/git.md"))
	})
	t.Run("dot segment", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("global/./CLAUDE.md"))
	})
	t.Run("parent segment", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("projects/k/../memory/n.md"))
	})
}

func TestWithin(t *testing.T) {
	t.Run("file below the directory", func(t *testing.T) {
		require.True(t, Within(Rule("git.md"), RulesDir()))
	})

	t.Run("the directory itself is not within", func(t *testing.T) {
		require.False(t, Within(RulesDir(), RulesDir()))
	})

	t.Run("sibling with the same prefix is not within", func(t *testing.T) {
		require.False(t, Within(RulesDir()+"-old/git.md", RulesDir()))
	})
}

func TestConfigArea(t *testing.T) {
	t.Run("shared file", func(t *testing.T) {
		area, ok := ConfigArea(Rule("git.md"))
		require.True(t, ok)
		require.Equal(t, SharedDir(), area)
	})

	t.Run("plain root file", func(t *testing.T) {
		area, ok := ConfigArea(PlainFile("tool", "a.md"))
		require.True(t, ok)
		require.Equal(t, PlainDir(), area)
	})

	t.Run("note is not in a config area", func(t *testing.T) {
		_, ok := ConfigArea(Note("k", "n.md"))
		require.False(t, ok)
	})
}

func TestSkillName(t *testing.T) {
	t.Run("skill file", func(t *testing.T) {
		name, ok := SkillName(Skill("x"))
		require.True(t, ok)
		require.Equal(t, "x", name)
	})

	t.Run("nested file of the skill", func(t *testing.T) {
		name, ok := SkillName(SkillFile("x", "bin/deep/run"))
		require.True(t, ok)
		require.Equal(t, "x", name)
	})

	t.Run("skills directory itself", func(t *testing.T) {
		_, ok := SkillName(SkillsDir())
		require.False(t, ok)
	})

	t.Run("skill directory itself", func(t *testing.T) {
		_, ok := SkillName(SkillDir("x"))
		require.False(t, ok)
	})

	t.Run("file directly in the skills directory", func(t *testing.T) {
		_, ok := SkillName(SkillsDir() + "/README.md")
		require.False(t, ok)
	})

	t.Run("malformed path", func(t *testing.T) {
		_, ok := SkillName(SkillsDir() + "/x/../y/SKILL.md")
		require.False(t, ok)
	})

	t.Run("rule is not a skill", func(t *testing.T) {
		_, ok := SkillName(Rule("git.md"))
		require.False(t, ok)
	})
}

func TestProject(t *testing.T) {
	t.Run("note", func(t *testing.T) {
		key, ok := Project(Note("k", "n.md"))
		require.True(t, ok)
		require.Equal(t, "k", key)
	})

	t.Run("notes index", func(t *testing.T) {
		key, ok := Project(NotesIndex("k"))
		require.True(t, ok)
		require.Equal(t, "k", key)
	})

	t.Run("deeper path", func(t *testing.T) {
		key, ok := Project(Note("k", "sub/n.md"))
		require.True(t, ok)
		require.Equal(t, "k", key)
	})

	t.Run("project directory", func(t *testing.T) {
		key, ok := Project(ProjectDir("k"))
		require.True(t, ok)
		require.Equal(t, "k", key)
	})

	t.Run("projects directory itself", func(t *testing.T) {
		_, ok := Project(ProjectsDir())
		require.False(t, ok)
	})

	t.Run("malformed path", func(t *testing.T) {
		_, ok := Project(ProjectsDir() + "/../k/x.md")
		require.False(t, ok)
	})

	t.Run("archived note is not inside a project", func(t *testing.T) {
		_, ok := Project(ArchivedNote("k", "n.md"))
		require.False(t, ok)
	})

	t.Run("shared file", func(t *testing.T) {
		_, ok := Project(Rule("git.md"))
		require.False(t, ok)
	})
}
