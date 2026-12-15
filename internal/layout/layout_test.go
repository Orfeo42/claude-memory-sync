package layout

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBuilders(t *testing.T) {
	t.Run("Instructions", func(t *testing.T) {
		require.Equal(t, "knowledge/instructions/main.md", Instructions())
	})
	t.Run("KnowledgeDir", func(t *testing.T) {
		require.Equal(t, "knowledge", KnowledgeDir())
	})
	t.Run("InstructionsDir", func(t *testing.T) {
		require.Equal(t, "knowledge/instructions", InstructionsDir())
	})
	t.Run("RulesDir", func(t *testing.T) {
		require.Equal(t, "knowledge/rules", RulesDir())
	})
	t.Run("Rule", func(t *testing.T) {
		require.Equal(t, "knowledge/rules/git.md", Rule("git.md"))
		require.Equal(t, Place{Kind: KindRule, Name: "git", File: "git.md"}, Classify(Rule("git.md")))
	})
	t.Run("SkillsDir", func(t *testing.T) {
		require.Equal(t, "knowledge/skills", SkillsDir())
	})
	t.Run("SkillDir", func(t *testing.T) {
		require.Equal(t, "knowledge/skills/x", SkillDir("x"))
	})
	t.Run("Skill", func(t *testing.T) {
		require.Equal(t, "knowledge/skills/x/skill.md", Skill("x"))
		require.Equal(t, Place{Kind: KindSkill, Name: "x", File: "skill.md"}, Classify(Skill("x")))
	})
	t.Run("SkillFile", func(t *testing.T) {
		require.Equal(t, "knowledge/skills/x/bin/run", SkillFile("x", "bin/run"))
		require.Equal(t, Place{Kind: KindSkillFile, Name: "x", File: "bin/run"}, Classify(SkillFile("x", "bin/run")))
	})
	t.Run("AgentsDir", func(t *testing.T) {
		require.Equal(t, "knowledge/agents", AgentsDir())
	})
	t.Run("Agent", func(t *testing.T) {
		require.Equal(t, "knowledge/agents/a.md", Agent("a.md"))
		require.Equal(t, Place{Kind: KindAgent, Name: "a", File: "a.md"}, Classify(Agent("a.md")))
	})
	t.Run("ProjectsDir", func(t *testing.T) {
		require.Equal(t, "knowledge/projects", ProjectsDir())
	})
	t.Run("ProjectDir", func(t *testing.T) {
		require.Equal(t, "knowledge/projects/k", ProjectDir("k"))
	})
	t.Run("NotesDir", func(t *testing.T) {
		require.Equal(t, "knowledge/projects/k/notes", NotesDir("k"))
	})
	t.Run("Note", func(t *testing.T) {
		require.Equal(t, "knowledge/projects/k/notes/n.md", Note("k", "n.md"))
		require.Equal(t, Place{Kind: KindNote, Project: "k", Name: "n", File: "n.md"}, Classify(Note("k", "n.md")))
	})
	t.Run("SkillFileName", func(t *testing.T) {
		require.Equal(t, "skill.md", SkillFileName())
	})
	t.Run("TopicsDir", func(t *testing.T) {
		require.Equal(t, "knowledge/topics", TopicsDir())
	})
	t.Run("Topic", func(t *testing.T) {
		require.Equal(t, "knowledge/topics/s.md", Topic("s"))
		require.Equal(t, Place{Kind: KindTopic, Name: "s", File: "s.md"}, Classify(Topic("s")))
	})
	t.Run("TopicsIndex", func(t *testing.T) {
		require.Equal(t, "knowledge/topics/INDEX.md", TopicsIndex())
		require.Equal(t, Place{Kind: KindTopicsIndex, File: "INDEX.md"}, Classify(TopicsIndex()))
	})
	t.Run("ArchiveDir", func(t *testing.T) {
		require.Equal(t, "knowledge/archive", ArchiveDir())
	})
	t.Run("ArchivedNote", func(t *testing.T) {
		require.Equal(t, "knowledge/archive/projects/k/notes/n.md", ArchivedNote("k", "n.md"))
		require.Equal(t, Place{Kind: KindArchivedNote, Project: "k", Name: "n", File: "n.md"}, Classify(ArchivedNote("k", "n.md")))
	})
	t.Run("PlainDir", func(t *testing.T) {
		require.Equal(t, "plain", PlainDir())
	})
	t.Run("PlainFile", func(t *testing.T) {
		require.Equal(t, "plain/tool/a/b", PlainFile("tool", "a/b"))
		require.Equal(t, Place{Kind: KindPlain, Name: "tool", File: "a/b"}, Classify(PlainFile("tool", "a/b")))
	})
	t.Run("ListsFile", func(t *testing.T) {
		require.Equal(t, "sync.yaml", ListsFile())
	})
	t.Run("NotesGlob", func(t *testing.T) {
		require.Equal(t, "knowledge/projects/*/notes", NotesGlob())
	})
	t.Run("Instructions round trip", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindInstructions, File: "main.md"}, Classify(Instructions()))
	})
}

func TestConfigAreas(t *testing.T) {
	t.Run("values", func(t *testing.T) {
		require.Equal(t, []string{"knowledge/instructions", "knowledge/rules", "knowledge/skills", "knowledge/agents", "plain"}, ConfigAreas())
	})
	t.Run("independent slices", func(t *testing.T) {
		first := ConfigAreas()
		first[0] = "changed"
		require.Equal(t, "knowledge/instructions", ConfigAreas()[0])
	})
}

func TestSharedAreas(t *testing.T) {
	t.Run("values", func(t *testing.T) {
		require.Equal(t, []string{"knowledge/instructions", "knowledge/rules", "knowledge/skills", "knowledge/agents"}, SharedAreas())
	})
	t.Run("independent slices", func(t *testing.T) {
		first := SharedAreas()
		first[0] = "changed"
		require.Equal(t, "knowledge/instructions", SharedAreas()[0])
	})
}

func TestClassify(t *testing.T) {
	t.Run("instructions", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindInstructions, File: "main.md"}, Classify("knowledge/instructions/main.md"))
	})
	t.Run("rule", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindRule, Name: "git", File: "git.md"}, Classify("knowledge/rules/git.md"))
	})
	t.Run("rule nested is other", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("knowledge/rules/sub/git.md"))
	})
	t.Run("rule without md is other", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("knowledge/rules/git.txt"))
	})
	t.Run("rules dir itself is other", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("knowledge/rules"))
	})
	t.Run("skill", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindSkill, Name: "x", File: "skill.md"}, Classify("knowledge/skills/x/skill.md"))
	})
	t.Run("skill file", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindSkillFile, Name: "x", File: "ref.md"}, Classify("knowledge/skills/x/ref.md"))
	})
	t.Run("skill file nested", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindSkillFile, Name: "x", File: "bin/run"}, Classify("knowledge/skills/x/bin/run"))
	})
	t.Run("nested skill.md is skill file", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindSkillFile, Name: "x", File: "sub/skill.md"}, Classify("knowledge/skills/x/sub/skill.md"))
	})
	t.Run("file directly under skills is other", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("knowledge/skills/readme.md"))
	})
	t.Run("agent", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindAgent, Name: "a", File: "a.md"}, Classify("knowledge/agents/a.md"))
	})
	t.Run("agent nested is other", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("knowledge/agents/sub/a.md"))
	})
	t.Run("agent without md is other", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("knowledge/agents/a.txt"))
	})
	t.Run("other file in the instructions dir", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("knowledge/instructions/other.md"))
	})
	t.Run("instructions nested is other", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("knowledge/instructions/sub/main.md"))
	})
	t.Run("old shape instructions", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("global/CLAUDE.md"))
	})
	t.Run("old shape rule", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("global/rules/go.md"))
	})
	t.Run("old shape skill", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("global/skills/x/SKILL.md"))
	})
	t.Run("old shape note", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("projects/k/memory/n.md"))
	})
	t.Run("old shape topic", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("topics/s.md"))
	})
	t.Run("old shape plain", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("roots/tool/a"))
	})
	t.Run("unknown knowledge area", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("knowledge/misc/a.md"))
	})
	t.Run("knowledge dir only", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("knowledge"))
	})
	t.Run("note named like a tool index is a plain note", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindNote, Project: "k", Name: "MEMORY", File: "MEMORY.md"}, Classify("knowledge/projects/k/notes/MEMORY.md"))
	})
	t.Run("note", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindNote, Project: "k", Name: "n", File: "n.md"}, Classify("knowledge/projects/k/notes/n.md"))
	})
	t.Run("note nested is other with project", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther, Project: "k"}, Classify("knowledge/projects/k/notes/sub/n.md"))
	})
	t.Run("note without md is other with project", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther, Project: "k"}, Classify("knowledge/projects/k/notes/n.txt"))
	})
	t.Run("project other dir", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther, Project: "k"}, Classify("knowledge/projects/k/other/n.md"))
	})
	t.Run("project dir only", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther, Project: "k"}, Classify("knowledge/projects/k"))
	})
	t.Run("projects dir only", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("knowledge/projects"))
	})
	t.Run("topics index", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindTopicsIndex, File: "INDEX.md"}, Classify("knowledge/topics/INDEX.md"))
	})
	t.Run("topic", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindTopic, Name: "s", File: "s.md"}, Classify("knowledge/topics/s.md"))
	})
	t.Run("topic nested is other", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("knowledge/topics/a/s.md"))
	})
	t.Run("topic without md is other", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("knowledge/topics/s.txt"))
	})
	t.Run("archived note", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindArchivedNote, Project: "k", Name: "n", File: "n.md"}, Classify("knowledge/archive/projects/k/notes/n.md"))
	})
	t.Run("archived non markdown keeps name", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindArchivedNote, Project: "k", Name: "n.bin", File: "n.bin"}, Classify("knowledge/archive/projects/k/notes/n.bin"))
	})
	t.Run("archive nested is other", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("knowledge/archive/projects/k/notes/sub/n.md"))
	})
	t.Run("archive elsewhere is other", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("knowledge/archive/misc/n.md"))
	})
	t.Run("plain", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindPlain, Name: "tool", File: "a/b"}, Classify("plain/tool/a/b"))
	})
	t.Run("plain single file", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindPlain, Name: "tool", File: "a"}, Classify("plain/tool/a"))
	})
	t.Run("plain without rel is other", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("plain/tool"))
	})
	t.Run("roots dir only is other", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("plain"))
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
		require.Equal(t, Place{Kind: KindOther}, Classify("/knowledge/instructions/main.md"))
	})
	t.Run("trailing slash", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("knowledge/rules/git.md/"))
	})
	t.Run("empty segment", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("knowledge//rules/git.md"))
	})
	t.Run("dot segment", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("knowledge/./instructions/main.md"))
	})
	t.Run("parent segment", func(t *testing.T) {
		require.Equal(t, Place{Kind: KindOther}, Classify("knowledge/projects/k/../notes/n.md"))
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
		require.Equal(t, RulesDir(), area)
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
		_, ok := SkillName(SkillsDir() + "/x/../y/skill.md")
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

	t.Run("note named MEMORY", func(t *testing.T) {
		key, ok := Project(Note("k", "MEMORY.md"))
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
