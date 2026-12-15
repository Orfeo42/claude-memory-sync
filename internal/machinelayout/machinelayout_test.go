package machinelayout

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDirectories(t *testing.T) {
	t.Run("shared", func(t *testing.T) {
		require.Equal(t, "global", SharedDir())
	})
	t.Run("plain", func(t *testing.T) {
		require.Equal(t, "roots", PlainDir())
	})
	t.Run("projects", func(t *testing.T) {
		require.Equal(t, "projects", ProjectsDir())
	})
	t.Run("topics", func(t *testing.T) {
		require.Equal(t, "topics", TopicsDir())
	})
	t.Run("rules", func(t *testing.T) {
		require.Equal(t, "global/rules", RulesDir())
	})
	t.Run("skills", func(t *testing.T) {
		require.Equal(t, "global/skills", SkillsDir())
	})
	t.Run("agents", func(t *testing.T) {
		require.Equal(t, "global/agents", AgentsDir())
	})
}

func TestFileNames(t *testing.T) {
	t.Run("instructions", func(t *testing.T) {
		require.Equal(t, "global/CLAUDE.md", Instructions())
	})
	t.Run("skill file name", func(t *testing.T) {
		require.Equal(t, "SKILL.md", SkillFileName())
	})
	t.Run("notes index name", func(t *testing.T) {
		require.Equal(t, "MEMORY.md", NotesIndexName())
	})
	t.Run("topics index", func(t *testing.T) {
		require.Equal(t, "topics/INDEX.md", TopicsIndex())
	})
}

func TestConfigAreas(t *testing.T) {
	t.Run("lists shared and plain", func(t *testing.T) {
		require.Equal(t, []string{"global", "roots"}, ConfigAreas())
	})
	t.Run("returns a fresh slice", func(t *testing.T) {
		areas := ConfigAreas()
		areas[0] = "changed"
		require.Equal(t, []string{"global", "roots"}, ConfigAreas())
	})
}

func TestNote(t *testing.T) {
	t.Run("builds the note path", func(t *testing.T) {
		require.Equal(t, "projects/alpha-project/memory/a.md", Note("alpha-project", "a.md"))
	})
}

func TestNotesIndex(t *testing.T) {
	t.Run("builds the index path", func(t *testing.T) {
		require.Equal(t, "projects/alpha-project/memory/MEMORY.md", NotesIndex("alpha-project"))
	})
}

func TestWithin(t *testing.T) {
	t.Run("inside", func(t *testing.T) {
		require.True(t, Within("topics/a.md", "topics"))
	})
	t.Run("the directory itself", func(t *testing.T) {
		require.False(t, Within("topics", "topics"))
	})
	t.Run("sibling with same prefix", func(t *testing.T) {
		require.False(t, Within("topics-x/a.md", "topics"))
	})
}

func TestIsTopicsIndex(t *testing.T) {
	t.Run("the index", func(t *testing.T) {
		require.True(t, IsTopicsIndex("topics/INDEX.md"))
	})
	t.Run("a page", func(t *testing.T) {
		require.False(t, IsTopicsIndex("topics/a.md"))
	})
	t.Run("nested index", func(t *testing.T) {
		require.False(t, IsTopicsIndex("topics/x/INDEX.md"))
	})
	t.Run("leading slash", func(t *testing.T) {
		require.False(t, IsTopicsIndex("/topics/INDEX.md"))
	})
}

func TestIsTopicPage(t *testing.T) {
	t.Run("a page", func(t *testing.T) {
		require.True(t, IsTopicPage("topics/a.md"))
	})
	t.Run("the index", func(t *testing.T) {
		require.False(t, IsTopicPage("topics/INDEX.md"))
	})
	t.Run("nested page", func(t *testing.T) {
		require.False(t, IsTopicPage("topics/x/a.md"))
	})
	t.Run("not markdown", func(t *testing.T) {
		require.False(t, IsTopicPage("topics/a.txt"))
	})
	t.Run("leading slash", func(t *testing.T) {
		require.False(t, IsTopicPage("/topics/a.md"))
	})
	t.Run("empty segment", func(t *testing.T) {
		require.False(t, IsTopicPage("topics//a.md"))
	})
	t.Run("dot segment", func(t *testing.T) {
		require.False(t, IsTopicPage("topics/./a.md"))
	})
	t.Run("parent segment", func(t *testing.T) {
		require.False(t, IsTopicPage("topics/../a.md"))
	})
	t.Run("other directory", func(t *testing.T) {
		require.False(t, IsTopicPage("global/a.md"))
	})
}

func TestNoteFile(t *testing.T) {
	t.Run("a note", func(t *testing.T) {
		got, ok := NoteFile("projects/alpha-project/memory/a.md")
		require.True(t, ok)
		require.Equal(t, NotePath{Project: "alpha-project", File: "a.md"}, got)
	})
	t.Run("the notes index", func(t *testing.T) {
		_, ok := NoteFile("projects/alpha-project/memory/MEMORY.md")
		require.False(t, ok)
	})
	t.Run("not markdown", func(t *testing.T) {
		_, ok := NoteFile("projects/alpha-project/memory/a.txt")
		require.False(t, ok)
	})
	t.Run("wrong middle directory", func(t *testing.T) {
		_, ok := NoteFile("projects/alpha-project/other/a.md")
		require.False(t, ok)
	})
	t.Run("nested file", func(t *testing.T) {
		_, ok := NoteFile("projects/alpha-project/memory/x/a.md")
		require.False(t, ok)
	})
	t.Run("too short", func(t *testing.T) {
		_, ok := NoteFile("projects/alpha-project/memory")
		require.False(t, ok)
	})
	t.Run("leading slash", func(t *testing.T) {
		_, ok := NoteFile("/projects/alpha-project/memory/a.md")
		require.False(t, ok)
	})
	t.Run("empty project", func(t *testing.T) {
		_, ok := NoteFile("projects//memory/a.md")
		require.False(t, ok)
	})
	t.Run("dot project", func(t *testing.T) {
		_, ok := NoteFile("projects/./memory/a.md")
		require.False(t, ok)
	})
	t.Run("parent project", func(t *testing.T) {
		_, ok := NoteFile("projects/../memory/a.md")
		require.False(t, ok)
	})
	t.Run("other top directory", func(t *testing.T) {
		_, ok := NoteFile("archive/alpha-project/memory/a.md")
		require.False(t, ok)
	})
}

func TestWellFormed(t *testing.T) {
	t.Run("plain path", func(t *testing.T) {
		require.True(t, WellFormed("global/rules/a.md"))
	})
	t.Run("empty", func(t *testing.T) {
		require.False(t, WellFormed(""))
	})
	t.Run("leading slash", func(t *testing.T) {
		require.False(t, WellFormed("/global/a.md"))
	})
	t.Run("empty segment", func(t *testing.T) {
		require.False(t, WellFormed("global//a.md"))
	})
	t.Run("dot segment", func(t *testing.T) {
		require.False(t, WellFormed("global/./a.md"))
	})
	t.Run("parent segment", func(t *testing.T) {
		require.False(t, WellFormed("global/../a.md"))
	})
	t.Run("trailing slash", func(t *testing.T) {
		require.False(t, WellFormed("global/a.md/"))
	})
}
