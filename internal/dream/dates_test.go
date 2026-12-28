package dream

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/archive"
	"claude-memory-sync/internal/layout"
)

var (
	olderDate = time.Date(2026, 3, 1, 8, 0, 0, 0, time.UTC)
	newerDate = time.Date(2026, 9, 1, 8, 0, 0, 0, time.UTC)
)

const (
	olderLine    = "updated: 2026-03-01T08:00:00.000Z\n"
	newerLine    = "updated: 2026-09-01T08:00:00.000Z\n"
	inventedLine = "updated: 2030-01-01T00:00:00.000Z\n"
)

func datedContent(line string) []byte {
	return []byte("---\nname: keep\ndescription: about keep\ntype: project\n" + line + "---\nmerged\n")
}

func datedEntry(at time.Time) Entry {
	return Entry{Type: "project", Updated: at}
}

func TestSetDates(t *testing.T) {
	t.Run("merge takes the newest date when every part is dated", func(t *testing.T) {
		facts := testFacts(t)
		facts.Entries["keep.md"] = datedEntry(olderDate)
		facts.Entries["a.md"] = datedEntry(newerDate)
		facts.Entries["b.md"] = datedEntry(olderDate)

		got, err := SetDates([]Change{{Kind: KindMerge, File: "keep.md", From: []string{"a.md", "b.md"}, Content: datedContent("")}}, facts)

		require.NoError(t, err)
		assert.Equal(t, string(datedContent(newerLine)), string(got[0].Content))
	})

	t.Run("merge with one undated part removes the date", func(t *testing.T) {
		facts := testFacts(t)
		facts.Entries["keep.md"] = datedEntry(olderDate)
		facts.Entries["a.md"] = datedEntry(newerDate)

		got, err := SetDates([]Change{{Kind: KindMerge, File: "keep.md", From: []string{"a.md", "b.md"}, Content: datedContent(inventedLine)}}, facts)

		require.NoError(t, err)
		assert.Equal(t, string(datedContent("")), string(got[0].Content))
	})

	t.Run("an undated note merged with an older one is not superseded by a newer one", func(t *testing.T) {
		facts := testFacts(t)
		facts.Entries["a.md"] = datedEntry(olderDate)
		merged, err := SetDates([]Change{{Kind: KindMerge, File: "keep.md", From: []string{"a.md"}, Content: datedContent("")}}, facts)
		require.NoError(t, err)
		writeFile(t, facts.WorkDir, layout.Note(facts.Project, "keep.md"), string(merged[0].Content))
		writeFile(t, facts.WorkDir, layout.Note(facts.Project, "b.md"), string(datedContent(newerLine)))
		facts.Entries, err = ReadEntries(facts.WorkDir, facts.Project)
		require.NoError(t, err)

		valid, rejected := Validate([]Change{{Kind: KindArchive, File: "keep.md", Reason: archive.ReasonSuperseded, Ref: "b.md"}}, facts)

		assert.Empty(t, valid)
		assert.Equal(t, []Rejected{{File: "keep.md", Reason: reasonNotNewer}}, rejected)
	})

	t.Run("merge without any date removes an invented one", func(t *testing.T) {
		got, err := SetDates([]Change{{Kind: KindMerge, File: "keep.md", From: []string{"a.md"}, Content: datedContent(inventedLine)}}, testFacts(t))

		require.NoError(t, err)
		assert.Equal(t, string(datedContent("")), string(got[0].Content))
	})

	t.Run("rewrite takes the date of the note over an invented one", func(t *testing.T) {
		facts := testFacts(t)
		facts.Entries["a.md"] = datedEntry(olderDate)

		got, err := SetDates([]Change{{Kind: KindRewrite, File: "a.md", Content: datedContent(inventedLine)}}, facts)

		require.NoError(t, err)
		assert.Equal(t, string(datedContent(olderLine)), string(got[0].Content))
	})

	t.Run("rewrite of an undated note removes an invented date", func(t *testing.T) {
		got, err := SetDates([]Change{{Kind: KindRewrite, File: "a.md", Content: datedContent(inventedLine)}}, testFacts(t))

		require.NoError(t, err)
		assert.Equal(t, string(datedContent("")), string(got[0].Content))
	})

	t.Run("merge into takes the date of the replaced note when it is newer", func(t *testing.T) {
		facts := testFacts(t)
		writeFile(t, facts.WorkDir, layout.Note("HOME-dev-lib", "taken.md"), string(datedContent(newerLine)))
		facts.Entries["taken.md"] = datedEntry(olderDate)

		got, err := SetDates([]Change{{Kind: KindMergeInto, File: "taken.md", Target: "HOME-dev-lib", Content: datedContent("")}}, facts)

		require.NoError(t, err)
		assert.Equal(t, string(datedContent(newerLine)), string(got[0].Content))
	})

	t.Run("merge into takes the date of this project note when it is newer", func(t *testing.T) {
		facts := testFacts(t)
		writeFile(t, facts.WorkDir, layout.Note("HOME-dev-lib", "taken.md"), string(datedContent(olderLine)))
		facts.Entries["taken.md"] = datedEntry(newerDate)

		got, err := SetDates([]Change{{Kind: KindMergeInto, File: "taken.md", Target: "HOME-dev-lib", Content: datedContent(inventedLine)}}, facts)

		require.NoError(t, err)
		assert.Equal(t, string(datedContent(newerLine)), string(got[0].Content))
	})

	t.Run("merge into with an undated namesake removes the date", func(t *testing.T) {
		facts := testFacts(t)
		facts.Entries["taken.md"] = datedEntry(newerDate)

		got, err := SetDates([]Change{{Kind: KindMergeInto, File: "taken.md", Target: "HOME-dev-lib", Content: datedContent(inventedLine)}}, facts)

		require.NoError(t, err)
		assert.Equal(t, string(datedContent("")), string(got[0].Content))
	})

	t.Run("merge into without any date removes an invented one", func(t *testing.T) {
		got, err := SetDates([]Change{{Kind: KindMergeInto, File: "taken.md", Target: "HOME-dev-lib", Content: datedContent(inventedLine)}}, testFacts(t))

		require.NoError(t, err)
		assert.Equal(t, string(datedContent("")), string(got[0].Content))
	})

	t.Run("unreadable target project is an error", func(t *testing.T) {
		facts := testFacts(t)
		writeFile(t, facts.WorkDir, layout.NotesDir("HOME-dev-broken"), "not a directory")

		_, err := SetDates([]Change{{Kind: KindMergeInto, File: "taken.md", Target: "HOME-dev-broken", Content: datedContent("")}}, facts)

		require.Error(t, err)
	})

	t.Run("move and archive stay unchanged", func(t *testing.T) {
		changes := []Change{
			{Kind: KindMove, File: "a.md", Target: "HOME-dev-lib"},
			{Kind: KindArchive, File: "b.md", Reason: archive.ReasonExpired},
		}

		got, err := SetDates(changes, testFacts(t))

		require.NoError(t, err)
		assert.Equal(t, changes, got)
	})

	t.Run("input is not modified", func(t *testing.T) {
		changes := []Change{{Kind: KindRewrite, File: "a.md", Content: datedContent(inventedLine)}}

		_, err := SetDates(changes, testFacts(t))

		require.NoError(t, err)
		assert.Equal(t, string(datedContent(inventedLine)), string(changes[0].Content))
	})
}
