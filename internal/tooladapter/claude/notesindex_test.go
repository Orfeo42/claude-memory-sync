package claude_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/machinelayout"
	"claude-memory-sync/internal/tooladapter"
	"claude-memory-sync/internal/tooladapter/claude"
)

const indexHead = "# Memory index\n\nNotes of this project by topic. Read a file in this folder when its subject comes up. This list is generated from the note files and overwritten, so keep knowledge in its own file, not only in a line here.\n\n"

const (
	byteLimit = 16000
	lineLimit = 150
)

func noteEntry(file, content string) tooladapter.Entry {
	return tooladapter.Entry{Path: layout.Note("alpha-project", file), Content: []byte(content)}
}

func topicEntry(slug, parent string, files ...string) tooladapter.Entry {
	content := "---\nname: " + slug + "\ndescription: d\ntype: topic\n---\n"
	if parent != "" {
		content += "\nParent: [[" + parent + "]]\n"
	}
	var notes strings.Builder
	for _, file := range files {
		notes.WriteString("- [[" + layout.Note("alpha-project", file) + "]]\n")
	}
	return tooladapter.Entry{Path: layout.Topic(slug), Content: []byte(content + "\n## Notes\n\n" + notes.String())}
}

func singleIndex(t *testing.T, entries []tooladapter.Entry) string {
	t.Helper()
	files := claude.New().DerivedFiles(entries)
	require.Len(t, files, 1)
	require.Equal(t, machinelayout.NotesIndex("alpha-project"), files[0].Path)
	return string(files[0].Content)
}

func TestDerivedFiles(t *testing.T) {
	t.Run("full content with two topics and one note without a topic", func(t *testing.T) {
		content := singleIndex(t, []tooladapter.Entry{
			noteEntry("zulu.md", "---\ndescription: Zulu fact\n---\nbody\n"),
			noteEntry("bravo.md", "# Bravo heading\n"),
			noteEntry("charlie.md", "---\ndescription: Charlie fact\n---\n"),
			noteEntry("delta.md", "---\ndescription: Delta fact\n---\n"),
			topicEntry("tools", "", "zulu.md", "bravo.md"),
			topicEntry("build", "", "charlie.md"),
		})
		require.Equal(t, indexHead+
			"## build\n- charlie.md\n"+
			"## tools\n- bravo.md, zulu.md\n"+
			"## other\n- delta.md\n", content)
	})
	t.Run("note in parent and child is listed under the child", func(t *testing.T) {
		content := singleIndex(t, []tooladapter.Entry{
			noteEntry("fact.md", "text\n"),
			topicEntry("aaa", "", "fact.md"),
			topicEntry("zzz", "aaa", "fact.md"),
		})
		require.Equal(t, indexHead+"## zzz\n- fact.md\n", content)
	})
	t.Run("same depth takes the alphabetically first slug", func(t *testing.T) {
		content := singleIndex(t, []tooladapter.Entry{
			noteEntry("fact.md", "text\n"),
			topicEntry("zzz", "", "fact.md"),
			topicEntry("aaa", "", "fact.md"),
		})
		require.Equal(t, indexHead+"## aaa\n- fact.md\n", content)
	})
	t.Run("parent cycle ends", func(t *testing.T) {
		content := singleIndex(t, []tooladapter.Entry{
			noteEntry("fact.md", "text\n"),
			topicEntry("aaa", "bbb", "fact.md"),
			topicEntry("bbb", "aaa", "fact.md"),
		})
		require.Equal(t, indexHead+"## aaa\n- fact.md\n", content)
	})
	t.Run("notes of a topic that does not parse are under other", func(t *testing.T) {
		broken := topicEntry("tools", "", "fact.md")
		broken.Content = []byte(strings.Replace(string(broken.Content), "type: topic", "type: other", 1))
		content := singleIndex(t, []tooladapter.Entry{noteEntry("fact.md", "text\n"), broken})
		require.Equal(t, indexHead+"## other\n- fact.md\n", content)
	})
	t.Run("note with malformed frontmatter is listed", func(t *testing.T) {
		content := singleIndex(t, []tooladapter.Entry{noteEntry("name.md", "---\ntype: [\n---\n# Heading\n")})
		require.Equal(t, indexHead+"## other\n- name.md\n", content)
	})
	t.Run("many notes stay within the limits and are all named once", func(t *testing.T) {
		entries := make([]tooladapter.Entry, 0, 200)
		for i := range 200 {
			entries = append(entries, noteEntry(fmt.Sprintf("note-%03d.md", i), "text\n"))
		}
		content := singleIndex(t, entries)
		require.LessOrEqual(t, len(content), byteLimit)
		require.LessOrEqual(t, strings.Count(content, "\n"), lineLimit)
		require.NotContains(t, content, "not listed")
		for i := range 200 {
			require.Equal(t, 1, strings.Count(content, fmt.Sprintf("note-%03d.md", i)))
		}
	})
	t.Run("all notes are listed when they fit only without the last line", func(t *testing.T) {
		const shortName = "note-%010d.md"
		remaining := byteLimit - len(indexHead+"## other\n- \n")
		var entries []tooladapter.Entry
		for remaining >= 2*len(fmt.Sprintf(shortName, 0)+", ") {
			name := fmt.Sprintf(shortName, len(entries))
			entries = append(entries, noteEntry(name, "text\n"))
			remaining -= len(name + ", ")
		}
		last := strings.Repeat("z", remaining-len(".md")) + ".md"
		entries = append(entries, noteEntry(last, "text\n"))
		content := singleIndex(t, entries)
		require.Len(t, content, byteLimit)
		require.True(t, strings.HasSuffix(content, ", "+last+"\n"))
	})
	t.Run("line limit applies to many topics", func(t *testing.T) {
		const topicCount, linesPerTopic, lastLines = 100, 2, 1
		listed := (lineLimit - strings.Count(indexHead, "\n") - lastLines) / linesPerTopic
		entries := make([]tooladapter.Entry, 0, 2*topicCount)
		for i := range topicCount {
			file := fmt.Sprintf("n%03d.md", i)
			entries = append(entries, noteEntry(file, "text\n"), topicEntry(fmt.Sprintf("t%03d", i), "", file))
		}
		content := singleIndex(t, entries)
		require.Equal(t, strings.Count(indexHead, "\n")+listed*linesPerTopic+lastLines, strings.Count(content, "\n"))
		require.Less(t, len(content), byteLimit)
		require.True(t, strings.HasSuffix(content, fmt.Sprintf("## t%03d\n- n%03d.md\n%d older notes are not listed. List this folder to see them.\n",
			listed-1, listed-1, topicCount-listed)))
	})
	t.Run("too many names give the number of older notes", func(t *testing.T) {
		entries := make([]tooladapter.Entry, 0, 2000)
		for i := range 2000 {
			entries = append(entries, noteEntry(fmt.Sprintf("note-%04d.md", i),
				fmt.Sprintf("---\nupdated: 2026-01-%02dT%02d:%02d:00Z\n---\n", 1+i/1440, (i/60)%24, i%60)))
		}
		content := singleIndex(t, entries)
		require.LessOrEqual(t, len(content), byteLimit)
		require.LessOrEqual(t, strings.Count(content, "\n"), lineLimit)
		require.Contains(t, content, "note-1999.md")
		require.NotContains(t, content, "note-0000.md")
		require.True(t, strings.HasSuffix(content, fmt.Sprintf("\n%d older notes are not listed. List this folder to see them.\n", 2000-strings.Count(content, "note-"))))
	})
	t.Run("undated notes are dropped before dated ones", func(t *testing.T) {
		entries := make([]tooladapter.Entry, 0, 2000)
		for i := range 2000 {
			entries = append(entries, noteEntry(fmt.Sprintf("a-%04d.md", i), "text\n"))
		}
		entries = append(entries, noteEntry("zz-dated.md", "---\nupdated: 2026-01-01T00:00:00Z\n---\n"))
		content := singleIndex(t, entries)
		require.Contains(t, content, "zz-dated.md")
		require.Contains(t, content, "older notes are not listed.")
	})
	t.Run("date of a note whose frontmatter does not parse is not used", func(t *testing.T) {
		entries := make([]tooladapter.Entry, 0, 2000)
		for i := range 2000 {
			entries = append(entries, noteEntry(fmt.Sprintf("a-%04d.md", i), "text\n"))
		}
		entries = append(entries, noteEntry("zz-shaped.md", "---\nupdated: 2026-01-01T00:00:00Z\nmetadata:\n  type: user\n---\n"))
		content := singleIndex(t, entries)
		require.NotContains(t, content, "zz-shaped.md")
		require.Contains(t, content, "older notes are not listed.")
	})
	t.Run("order of entries does not matter", func(t *testing.T) {
		entries := []tooladapter.Entry{
			noteEntry("a.md", "a\n"),
			noteEntry("b.md", "# b\n"),
			topicEntry("tools", "", "a.md"),
			topicEntry("build", "tools", "a.md", "b.md"),
		}
		want := singleIndex(t, entries)
		slices.Reverse(entries)
		require.Equal(t, want, singleIndex(t, entries))
	})
	t.Run("two projects give two sorted files", func(t *testing.T) {
		files := claude.New().DerivedFiles([]tooladapter.Entry{
			{Path: layout.Note("beta-project", "two.md"), Content: []byte("x\n")},
			{Path: layout.Note("alpha-project", "one.md"), Content: []byte("x\n")},
		})
		require.Equal(t, []tooladapter.File{
			{Path: machinelayout.NotesIndex("alpha-project"), Content: []byte(indexHead + "## other\n- one.md\n")},
			{Path: machinelayout.NotesIndex("beta-project"), Content: []byte(indexHead + "## other\n- two.md\n")},
		}, files)
	})
	t.Run("no notes gives no file", func(t *testing.T) {
		require.Empty(t, claude.New().DerivedFiles([]tooladapter.Entry{
			{Path: layout.Rule("go.md"), Content: []byte("r\n")},
			topicEntry("tools", ""),
		}))
	})
}
