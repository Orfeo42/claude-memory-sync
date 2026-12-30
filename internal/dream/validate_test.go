package dream

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/archive"
	"claude-memory-sync/internal/frontmatter"
	"claude-memory-sync/internal/layout"
)

func writeFile(t *testing.T, workDir, rel, content string) {
	t.Helper()
	full := filepath.Join(workDir, filepath.FromSlash(rel))
	require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o750))
	require.NoError(t, os.WriteFile(full, []byte(content), 0o600))
}

func entryContent(name, kind, body string) string {
	return "---\nname: " + name + "\ndescription: about " + name + "\ntype: " + kind + "\n---\n" + body + "\n"
}

func testFacts(t *testing.T) Facts {
	t.Helper()
	workDir := t.TempDir()
	writeFile(t, workDir, layout.Rule("some-rule.md"), "rule\n")
	writeFile(t, workDir, layout.Note("HOME-dev-lib", "taken.md"), entryContent("taken", "project", "x"))
	return Facts{
		WorkDir: workDir,
		Project: "HOME-dev-app",
		Entries: map[string]Entry{
			"a.md": {Type: "project"}, "b.md": {Type: "project"}, "c.md": {Type: "project"}, "keep.md": {Type: "project"}, "fb.md": {Type: "feedback"}, "taken.md": {Type: "project"},
		},
		Projects: []string{"HOME-dev-app", "HOME-dev-lib"},

		ReservesNoteFile: func(file string) bool { return file == "reserved-file.md" },
	}
}

func validMergeContent() []byte {
	return []byte(entryContent("keep", "project", "merged"))
}

func TestReadEntries(t *testing.T) {
	t.Run("reads types and skips non-markdown files", func(t *testing.T) {
		workDir := t.TempDir()
		writeFile(t, workDir, layout.Note("HOME-dev-app", "a.md"), entryContent("a", "feedback", "x"))
		writeFile(t, workDir, layout.Note("HOME-dev-app", "b.md"), "no frontmatter\n")
		writeFile(t, workDir, layout.Note("HOME-dev-app", "notes.txt"), "x")

		entries, err := ReadEntries(workDir, "HOME-dev-app")
		require.NoError(t, err)
		assert.Equal(t, map[string]Entry{"a.md": {Type: "feedback"}, "b.md": {}}, entries)
	})

	t.Run("reads the updated date", func(t *testing.T) {
		workDir := t.TempDir()
		writeFile(t, workDir, layout.Note("HOME-dev-app", "a.md"), string(datedContent(olderLine)))

		entries, err := ReadEntries(workDir, "HOME-dev-app")
		require.NoError(t, err)
		assert.Equal(t, map[string]Entry{"a.md": datedEntry(olderDate)}, entries)
	})

	t.Run("an unreadable date is zero", func(t *testing.T) {
		workDir := t.TempDir()
		writeFile(t, workDir, layout.Note("HOME-dev-app", "a.md"), string(datedContent("updated: yesterday\n")))

		entries, err := ReadEntries(workDir, "HOME-dev-app")
		require.NoError(t, err)
		assert.Equal(t, map[string]Entry{"a.md": {Type: "project"}}, entries)
	})

	t.Run("missing dir", func(t *testing.T) {
		entries, err := ReadEntries(t.TempDir(), "HOME-dev-app")
		require.NoError(t, err)
		assert.Empty(t, entries)
	})
}

func TestValidate(t *testing.T) {
	t.Run("file names must be normalised", func(t *testing.T) {
		facts := testFacts(t)
		facts.Entries["Bad_Name.md"] = Entry{Type: "project"}
		accepted, rejected := Validate([]Change{
			{Kind: KindMove, File: "Bad_Name.md", Target: "HOME-dev-lib"},
			{Kind: KindArchive, File: "reserved-file.md", Reason: archive.ReasonExpired},
			{Kind: KindArchive, File: "a.md", Reason: archive.ReasonSuperseded, Ref: "Bad_Name.md"},
			{Kind: KindMove, File: "a.md", Target: "HOME-dev-lib"},
		}, facts)

		assert.Equal(t, []Rejected{
			{File: "Bad_Name.md", Reason: "invalid file name"},
			{File: "reserved-file.md", Reason: "invalid file name"},
			{File: "a.md", Reason: "invalid file name"},
		}, rejected)
		assert.Len(t, accepted, 1)
	})

	t.Run("entries must exist", func(t *testing.T) {
		facts := testFacts(t)
		accepted, rejected := Validate([]Change{
			{Kind: KindArchive, File: "ghost.md", Reason: archive.ReasonExpired},
			{Kind: KindMerge, File: "keep.md", From: []string{"ghost.md"}, Content: validMergeContent()},
			{Kind: KindArchive, File: "a.md", Reason: archive.ReasonExpired},
		}, facts)

		assert.Equal(t, []Rejected{{File: "ghost.md", Reason: "no such entry"}, {File: "keep.md", Reason: "no such entry"}}, rejected)
		assert.Len(t, accepted, 1)
	})

	t.Run("a file takes part in one change only", func(t *testing.T) {
		facts := testFacts(t)
		accepted, rejected := Validate([]Change{
			{Kind: KindMerge, File: "keep.md", From: []string{"a.md", "b.md"}, Content: validMergeContent()},
			{Kind: KindArchive, File: "a.md", Reason: archive.ReasonExpired},
			{Kind: KindMove, File: "keep.md", Target: "HOME-dev-lib"},
			{Kind: KindMerge, File: "c.md", From: []string{"b.md"}, Content: validMergeContent()},
		}, facts)

		assert.Len(t, accepted, 1)
		assert.Equal(t, []Rejected{
			{File: "a.md", Reason: "file already used by another change"},
			{File: "keep.md", Reason: "file already used by another change"},
			{File: "c.md", Reason: "file already used by another change"},
		}, rejected)
	})

	t.Run("a superseded ref consumed earlier is rejected", func(t *testing.T) {
		facts := testFacts(t)
		accepted, rejected := Validate([]Change{
			{Kind: KindArchive, File: "b.md", Reason: archive.ReasonExpired},
			{Kind: KindArchive, File: "a.md", Reason: archive.ReasonSuperseded, Ref: "b.md"},
		}, facts)

		assert.Len(t, accepted, 1)
		assert.Equal(t, []Rejected{{File: "a.md", Reason: "file already used by another change"}}, rejected)
	})

	t.Run("a used ref may be the file of a merge but not moved archived or absorbed", func(t *testing.T) {
		facts := testFacts(t)
		facts.Entries["a.md"] = datedEntry(olderDate)
		facts.Entries["keep.md"] = datedEntry(newerDate)
		accepted, rejected := Validate([]Change{
			{Kind: KindArchive, File: "a.md", Reason: archive.ReasonSuperseded, Ref: "keep.md"},
			{Kind: KindArchive, File: "keep.md", Reason: archive.ReasonExpired},
			{Kind: KindMove, File: "keep.md", Target: "HOME-dev-lib"},
			{Kind: KindMerge, File: "c.md", From: []string{"keep.md"}, Content: validMergeContent()},
			{Kind: KindMerge, File: "keep.md", From: []string{"b.md"}, Content: validMergeContent()},
		}, facts)

		assert.Len(t, accepted, 2)
		assert.Equal(t, []Rejected{
			{File: "keep.md", Reason: "file already used by another change"},
			{File: "keep.md", Reason: "file already used by another change"},
			{File: "c.md", Reason: "file already used by another change"},
		}, rejected)
	})

	t.Run("merge needs sources not containing the target", func(t *testing.T) {
		facts := testFacts(t)
		_, rejected := Validate([]Change{
			{Kind: KindMerge, File: "keep.md", Content: validMergeContent()},
			{Kind: KindMerge, File: "keep.md", From: []string{"keep.md"}, Content: validMergeContent()},
		}, facts)

		assert.Equal(t, []Rejected{{File: "keep.md", Reason: "invalid merge"}, {File: "keep.md", Reason: "invalid merge"}}, rejected)
	})

	t.Run("merge content is checked", func(t *testing.T) {
		facts := testFacts(t)
		accepted, rejected := Validate([]Change{
			{Kind: KindMerge, File: "keep.md", From: []string{"a.md"}, Content: []byte("no frontmatter\n")},
			{Kind: KindMerge, File: "b.md", From: []string{"c.md"}, Content: []byte(entryContent("b", "project", "key AKIAABCDEFGHIJKLMNOP"))},
			{Kind: KindMerge, File: "taken.md", From: []string{"fb.md"}, Content: []byte(entryContent("taken", "project", "zero"+string(rune(0x200b))+"width"))},
			{Kind: KindMerge, File: "keep.md", From: []string{"a.md"}, Content: validMergeContent()},
		}, facts)

		require.Len(t, rejected, 3)
		assert.Equal(t, "entry is missing YAML frontmatter", rejected[0].Reason)
		assert.Equal(t, "secret pattern detected in content", rejected[1].Reason)
		assert.Contains(t, rejected[2].Reason, "hidden character")
		assert.Len(t, accepted, 1)
	})

	t.Run("move target must be a known other project", func(t *testing.T) {
		facts := testFacts(t)
		accepted, rejected := Validate([]Change{
			{Kind: KindMove, File: "a.md", Target: "HOME-dev-unknown"},
			{Kind: KindMove, File: "b.md", Target: "HOME-dev-app"},
			{Kind: KindMove, File: "c.md", Target: "HOME-dev-lib"},
		}, facts)

		assert.Equal(t, []Rejected{{File: "a.md", Reason: "unknown target project"}, {File: "b.md", Reason: "unknown target project"}}, rejected)
		assert.Len(t, accepted, 1)
	})

	t.Run("merge into accepted", func(t *testing.T) {
		facts := testFacts(t)
		accepted, rejected := Validate([]Change{
			{Kind: KindMergeInto, File: "taken.md", Target: "HOME-dev-lib", Content: validMergeContent()},
		}, facts)

		assert.Empty(t, rejected)
		assert.Len(t, accepted, 1)
	})

	t.Run("merge into target must be a known other project", func(t *testing.T) {
		facts := testFacts(t)
		_, rejected := Validate([]Change{
			{Kind: KindMergeInto, File: "taken.md", Target: "HOME-dev-unknown", Content: validMergeContent()},
			{Kind: KindMergeInto, File: "a.md", Target: "HOME-dev-app", Content: validMergeContent()},
		}, facts)

		assert.Equal(t, []Rejected{
			{File: "taken.md", Reason: "unknown target project"},
			{File: "a.md", Reason: "unknown target project"},
		}, rejected)
	})

	t.Run("merge into target entry must exist", func(t *testing.T) {
		facts := testFacts(t)
		_, rejected := Validate([]Change{
			{Kind: KindMergeInto, File: "a.md", Target: "HOME-dev-lib", Content: validMergeContent()},
		}, facts)

		assert.Equal(t, []Rejected{{File: "a.md", Reason: "target entry missing"}}, rejected)
	})

	t.Run("merge into content must pass the guardrails", func(t *testing.T) {
		facts := testFacts(t)
		accepted, rejected := Validate([]Change{
			{Kind: KindMergeInto, File: "taken.md", Target: "HOME-dev-lib", Content: []byte("no frontmatter\n")},
		}, facts)

		assert.Empty(t, accepted)
		require.Len(t, rejected, 1)
		assert.Equal(t, "taken.md", rejected[0].File)
	})

	t.Run("merge into takes no sources reason or ref", func(t *testing.T) {
		facts := testFacts(t)
		_, rejected := Validate([]Change{
			{Kind: KindMergeInto, File: "taken.md", Target: "HOME-dev-lib", Content: validMergeContent(), From: []string{"a.md"}},
		}, facts)

		assert.Equal(t, []Rejected{{File: "taken.md", Reason: "invalid merge"}}, rejected)
	})

	t.Run("file consumed by a merge into cannot be reused", func(t *testing.T) {
		facts := testFacts(t)
		accepted, rejected := Validate([]Change{
			{Kind: KindMergeInto, File: "taken.md", Target: "HOME-dev-lib", Content: validMergeContent()},
			{Kind: KindArchive, File: "taken.md", Reason: archive.ReasonExpired},
		}, facts)

		assert.Len(t, accepted, 1)
		assert.Equal(t, []Rejected{{File: "taken.md", Reason: "file already used by another change"}}, rejected)
	})

	t.Run("move to an existing destination is still rejected", func(t *testing.T) {
		facts := testFacts(t)
		_, rejected := Validate([]Change{
			{Kind: KindMove, File: "taken.md", Target: "HOME-dev-lib"},
		}, facts)

		assert.Equal(t, []Rejected{{File: "taken.md", Reason: "target entry exists"}}, rejected)
	})

	t.Run("move destination must not exist", func(t *testing.T) {
		facts := testFacts(t)
		accepted, rejected := Validate([]Change{
			{Kind: KindMove, File: "taken.md", Target: "HOME-dev-lib"},
		}, facts)

		assert.Empty(t, accepted)
		assert.Equal(t, []Rejected{{File: "taken.md", Reason: "target entry exists"}}, rejected)
	})

	t.Run("feedback entry does not expire", func(t *testing.T) {
		facts := testFacts(t)
		accepted, rejected := Validate([]Change{{Kind: KindArchive, File: "fb.md", Reason: archive.ReasonExpired}}, facts)

		assert.Empty(t, accepted)
		assert.Equal(t, []Rejected{{File: "fb.md", Reason: "feedback and unknown-type entries are exempt"}}, rejected)
	})

	t.Run("feedback entry is not archived as unused", func(t *testing.T) {
		facts := testFacts(t)
		accepted, rejected := Validate([]Change{{Kind: KindArchive, File: "fb.md", Reason: archive.ReasonUnused}}, facts)

		assert.Empty(t, accepted)
		assert.Equal(t, []Rejected{{File: "fb.md", Reason: "feedback and unknown-type entries are exempt"}}, rejected)
	})

	t.Run("feedback entry can be lifted", func(t *testing.T) {
		facts := testFacts(t)
		change := Change{Kind: KindArchive, File: "fb.md", Reason: archive.ReasonLifted, Ref: layout.Rule("some-rule.md")}
		accepted, rejected := Validate([]Change{change}, facts)

		assert.Equal(t, []Change{change}, accepted)
		assert.Empty(t, rejected)
	})

	t.Run("unknown-type entry does not expire", func(t *testing.T) {
		facts := testFacts(t)
		facts.Entries["unk.md"] = Entry{Type: frontmatter.TypeUnknown}
		accepted, rejected := Validate([]Change{{Kind: KindArchive, File: "unk.md", Reason: archive.ReasonExpired}}, facts)

		assert.Empty(t, accepted)
		assert.Equal(t, []Rejected{{File: "unk.md", Reason: "feedback and unknown-type entries are exempt"}}, rejected)
	})

	t.Run("unknown-type entry is not archived as unused", func(t *testing.T) {
		facts := testFacts(t)
		facts.Entries["unk.md"] = Entry{Type: frontmatter.TypeUnknown}
		accepted, rejected := Validate([]Change{{Kind: KindArchive, File: "unk.md", Reason: archive.ReasonUnused}}, facts)

		assert.Empty(t, accepted)
		assert.Equal(t, []Rejected{{File: "unk.md", Reason: "feedback and unknown-type entries are exempt"}}, rejected)
	})

	t.Run("unknown-type entry can be lifted", func(t *testing.T) {
		facts := testFacts(t)
		facts.Entries["unk.md"] = Entry{Type: frontmatter.TypeUnknown}
		change := Change{Kind: KindArchive, File: "unk.md", Reason: archive.ReasonLifted, Ref: layout.Rule("some-rule.md")}
		accepted, rejected := Validate([]Change{change}, facts)

		assert.Equal(t, []Change{change}, accepted)
		assert.Empty(t, rejected)
	})

	t.Run("feedback entry is superseded by a strictly later note", func(t *testing.T) {
		facts := testFacts(t)
		facts.Entries["fb.md"] = Entry{Type: "feedback", Updated: olderDate}
		facts.Entries["keep.md"] = Entry{Type: "feedback", Updated: newerDate}
		change := Change{Kind: KindArchive, File: "fb.md", Reason: archive.ReasonSuperseded, Ref: "keep.md"}
		accepted, rejected := Validate([]Change{change}, facts)

		assert.Empty(t, rejected)
		assert.Equal(t, []Change{change}, accepted)
	})

	t.Run("feedback entry stays when both dates are equal", func(t *testing.T) {
		facts := testFacts(t)
		facts.Entries["fb.md"] = Entry{Type: "feedback", Updated: olderDate}
		facts.Entries["keep.md"] = Entry{Type: "feedback", Updated: olderDate}
		accepted, rejected := Validate([]Change{{Kind: KindArchive, File: "fb.md", Reason: archive.ReasonSuperseded, Ref: "keep.md"}}, facts)

		assert.Empty(t, accepted)
		assert.Equal(t, []Rejected{{File: "fb.md", Reason: "replacement is not newer"}}, rejected)
	})

	t.Run("feedback entry stays when it has no date", func(t *testing.T) {
		facts := testFacts(t)
		facts.Entries["keep.md"] = Entry{Type: "feedback", Updated: newerDate}
		accepted, rejected := Validate([]Change{{Kind: KindArchive, File: "fb.md", Reason: archive.ReasonSuperseded, Ref: "keep.md"}}, facts)

		assert.Empty(t, accepted)
		assert.Equal(t, []Rejected{{File: "fb.md", Reason: "replacement is not newer"}}, rejected)
	})

	t.Run("feedback entry stays when the replacement has no date", func(t *testing.T) {
		facts := testFacts(t)
		facts.Entries["fb.md"] = Entry{Type: "feedback", Updated: olderDate}
		facts.Entries["keep.md"] = Entry{Type: "feedback"}
		accepted, rejected := Validate([]Change{{Kind: KindArchive, File: "fb.md", Reason: archive.ReasonSuperseded, Ref: "keep.md"}}, facts)

		assert.Empty(t, accepted)
		assert.Equal(t, []Rejected{{File: "fb.md", Reason: "replacement is not newer"}}, rejected)
	})

	t.Run("feedback entry stays when the replacement is earlier", func(t *testing.T) {
		facts := testFacts(t)
		facts.Entries["fb.md"] = Entry{Type: "feedback", Updated: newerDate}
		facts.Entries["keep.md"] = Entry{Type: "feedback", Updated: olderDate}
		accepted, rejected := Validate([]Change{{Kind: KindArchive, File: "fb.md", Reason: archive.ReasonSuperseded, Ref: "keep.md"}}, facts)

		assert.Empty(t, accepted)
		assert.Equal(t, []Rejected{{File: "fb.md", Reason: "replacement is not newer"}}, rejected)
	})

	t.Run("feedback entry is not superseded by a later note of another type", func(t *testing.T) {
		facts := testFacts(t)
		facts.Entries["fb.md"] = Entry{Type: "feedback", Updated: olderDate}
		facts.Entries["keep.md"] = datedEntry(newerDate)
		accepted, rejected := Validate([]Change{{Kind: KindArchive, File: "fb.md", Reason: archive.ReasonSuperseded, Ref: "keep.md"}}, facts)

		assert.Empty(t, accepted)
		assert.Equal(t, []Rejected{{File: "fb.md", Reason: "only a newer preference replaces a feedback entry"}}, rejected)
	})

	t.Run("feedback entry with a missing replacement", func(t *testing.T) {
		facts := testFacts(t)
		accepted, rejected := Validate([]Change{{Kind: KindArchive, File: "fb.md", Reason: archive.ReasonSuperseded, Ref: "ghost.md"}}, facts)

		assert.Empty(t, accepted)
		assert.Equal(t, []Rejected{{File: "fb.md", Reason: "superseded reference missing"}}, rejected)
	})

	t.Run("unknown-type entry is not superseded", func(t *testing.T) {
		facts := testFacts(t)
		facts.Entries["unk.md"] = Entry{Type: frontmatter.TypeUnknown, Updated: olderDate}
		facts.Entries["keep.md"] = Entry{Type: "feedback", Updated: newerDate}
		accepted, rejected := Validate([]Change{{Kind: KindArchive, File: "unk.md", Reason: archive.ReasonSuperseded, Ref: "keep.md"}}, facts)

		assert.Empty(t, accepted)
		assert.Equal(t, []Rejected{{File: "unk.md", Reason: "feedback and unknown-type entries are exempt"}}, rejected)
	})

	t.Run("superseded ref must be another entry", func(t *testing.T) {
		facts := testFacts(t)
		facts.Entries["c.md"] = datedEntry(olderDate)
		facts.Entries["keep.md"] = datedEntry(newerDate)
		accepted, rejected := Validate([]Change{
			{Kind: KindArchive, File: "a.md", Reason: archive.ReasonSuperseded, Ref: "ghost.md"},
			{Kind: KindArchive, File: "b.md", Reason: archive.ReasonSuperseded, Ref: "b.md"},
			{Kind: KindArchive, File: "c.md", Reason: archive.ReasonSuperseded, Ref: "keep.md"},
		}, facts)

		assert.Equal(t, []Rejected{{File: "a.md", Reason: "superseded reference missing"}, {File: "b.md", Reason: "superseded reference missing"}}, rejected)
		assert.Len(t, accepted, 1)
	})

	t.Run("lifted ref must be an existing rule or skill file", func(t *testing.T) {
		facts := testFacts(t)
		writeFile(t, facts.WorkDir, layout.Skill("tool"), "skill\n")
		accepted, rejected := Validate([]Change{
			{Kind: KindArchive, File: "a.md", Reason: archive.ReasonLifted, Ref: layout.Rule("missing.md")},
			{Kind: KindArchive, File: "b.md", Reason: archive.ReasonLifted, Ref: layout.RulesDir() + "/../rules/some-rule.md"},
			{Kind: KindArchive, File: "c.md", Reason: archive.ReasonLifted, Ref: layout.Note("HOME-dev-lib", "taken.md")},
			{Kind: KindArchive, File: "keep.md", Reason: archive.ReasonLifted, Ref: layout.Rule("some-rule.md")},
			{Kind: KindArchive, File: "taken.md", Reason: archive.ReasonLifted, Ref: layout.Skill("tool")},
		}, facts)

		assert.Len(t, rejected, 3)
		for _, r := range rejected {
			assert.Equal(t, "lifted reference missing", r.Reason)
		}
		assert.Len(t, accepted, 2)
	})

	t.Run("expired and unused take no ref", func(t *testing.T) {
		facts := testFacts(t)
		accepted, rejected := Validate([]Change{
			{Kind: KindArchive, File: "a.md", Reason: archive.ReasonExpired, Ref: "b.md"},
			{Kind: KindArchive, File: "b.md", Reason: archive.ReasonUnused, Ref: "a.md"},
			{Kind: KindArchive, File: "c.md", Reason: archive.ReasonUnused},
		}, facts)

		assert.Equal(t, []Rejected{{File: "a.md", Reason: "invalid archive reason"}, {File: "b.md", Reason: "invalid archive reason"}}, rejected)
		assert.Len(t, accepted, 1)
	})

	t.Run("other archive reasons are invalid", func(t *testing.T) {
		facts := testFacts(t)
		_, rejected := Validate([]Change{
			{Kind: KindArchive, File: "a.md", Reason: archive.ReasonDuplicate},
			{Kind: KindArchive, File: "b.md", Reason: "whatever"},
		}, facts)

		assert.Equal(t, []Rejected{{File: "a.md", Reason: "invalid archive reason"}, {File: "b.md", Reason: "invalid archive reason"}}, rejected)
	})

	t.Run("unknown kind", func(t *testing.T) {
		facts := testFacts(t)
		_, rejected := Validate([]Change{{Kind: "explode", File: "a.md"}}, facts)

		assert.Equal(t, []Rejected{{File: "a.md", Reason: "unknown change kind"}}, rejected)
	})

	t.Run("empty input yields empty non-nil slices", func(t *testing.T) {
		accepted, rejected := Validate(nil, testFacts(t))

		assert.NotNil(t, accepted)
		assert.NotNil(t, rejected)
		assert.Empty(t, accepted)
		assert.Empty(t, rejected)
	})

	t.Run("a newer replacement is accepted", func(t *testing.T) {
		facts := testFacts(t)
		facts.Entries["a.md"] = datedEntry(olderDate)
		facts.Entries["b.md"] = datedEntry(newerDate)

		accepted, rejected := Validate([]Change{{Kind: KindArchive, File: "a.md", Reason: archive.ReasonSuperseded, Ref: "b.md"}}, facts)

		assert.Len(t, accepted, 1)
		assert.Empty(t, rejected)
	})

	t.Run("an older replacement is rejected", func(t *testing.T) {
		facts := testFacts(t)
		facts.Entries["a.md"] = datedEntry(newerDate)
		facts.Entries["b.md"] = datedEntry(olderDate)

		accepted, rejected := Validate([]Change{{Kind: KindArchive, File: "a.md", Reason: archive.ReasonSuperseded, Ref: "b.md"}}, facts)

		assert.Empty(t, accepted)
		assert.Equal(t, []Rejected{{File: "a.md", Reason: "replacement is not newer"}}, rejected)
	})

	t.Run("a replacement of the same date is rejected", func(t *testing.T) {
		facts := testFacts(t)
		facts.Entries["a.md"] = datedEntry(olderDate)
		facts.Entries["b.md"] = datedEntry(olderDate)

		accepted, rejected := Validate([]Change{{Kind: KindArchive, File: "a.md", Reason: archive.ReasonSuperseded, Ref: "b.md"}}, facts)

		assert.Empty(t, accepted)
		assert.Equal(t, []Rejected{{File: "a.md", Reason: "replacement is not newer"}}, rejected)
	})

	t.Run("an undated replacement is rejected", func(t *testing.T) {
		facts := testFacts(t)
		facts.Entries["a.md"] = datedEntry(olderDate)
		facts.Entries["b.md"] = datedEntry(time.Time{})

		accepted, rejected := Validate([]Change{{Kind: KindArchive, File: "a.md", Reason: archive.ReasonSuperseded, Ref: "b.md"}}, facts)

		assert.Empty(t, accepted)
		assert.Equal(t, []Rejected{{File: "a.md", Reason: "replacement is not newer"}}, rejected)
	})

	t.Run("an undated archived note is rejected", func(t *testing.T) {
		facts := testFacts(t)
		facts.Entries["a.md"] = datedEntry(time.Time{})
		facts.Entries["b.md"] = datedEntry(newerDate)

		accepted, rejected := Validate([]Change{{Kind: KindArchive, File: "a.md", Reason: archive.ReasonSuperseded, Ref: "b.md"}}, facts)

		assert.Empty(t, accepted)
		assert.Equal(t, []Rejected{{File: "a.md", Reason: "replacement is not newer"}}, rejected)
	})

	t.Run("two undated notes are rejected", func(t *testing.T) {
		facts := testFacts(t)
		facts.Entries["a.md"] = datedEntry(time.Time{})
		facts.Entries["b.md"] = datedEntry(time.Time{})

		accepted, rejected := Validate([]Change{{Kind: KindArchive, File: "a.md", Reason: archive.ReasonSuperseded, Ref: "b.md"}}, facts)

		assert.Empty(t, accepted)
		assert.Equal(t, []Rejected{{File: "a.md", Reason: "replacement is not newer"}}, rejected)
	})
}

func rewriteContent(name, kind string) []byte {
	return []byte(entryContent(name, kind, "rewritten"))
}

func TestValidateRewrite(t *testing.T) {
	t.Run("accepted", func(t *testing.T) {
		accepted, rejected := Validate([]Change{{Kind: KindRewrite, File: "a.md", Content: rewriteContent("a", "project")}}, testFacts(t))

		assert.Len(t, accepted, 1)
		assert.Empty(t, rejected)
	})

	t.Run("unknown entry", func(t *testing.T) {
		_, rejected := Validate([]Change{{Kind: KindRewrite, File: "ghost.md", Content: rewriteContent("ghost", "project")}}, testFacts(t))

		assert.Equal(t, []Rejected{{File: "ghost.md", Reason: "no such entry"}}, rejected)
	})

	t.Run("content is checked", func(t *testing.T) {
		accepted, rejected := Validate([]Change{{Kind: KindRewrite, File: "a.md", Content: []byte("no frontmatter\n")}}, testFacts(t))

		assert.Empty(t, accepted)
		require.Len(t, rejected, 1)
		assert.Equal(t, "a.md", rejected[0].File)
		assert.NotEmpty(t, rejected[0].Reason)
	})

	t.Run("type change rejected", func(t *testing.T) {
		_, rejected := Validate([]Change{{Kind: KindRewrite, File: "a.md", Content: rewriteContent("a", "feedback")}}, testFacts(t))

		assert.Equal(t, []Rejected{{File: "a.md", Reason: "rewrite changes the entry type"}}, rejected)
	})

	t.Run("extra fields rejected", func(t *testing.T) {
		_, rejected := Validate([]Change{
			{Kind: KindRewrite, File: "a.md", From: []string{"b.md"}, Content: rewriteContent("a", "project")},
			{Kind: KindRewrite, File: "b.md", Target: "HOME-dev-lib", Content: rewriteContent("b", "project")},
			{Kind: KindRewrite, File: "c.md", Reason: archive.ReasonExpired, Content: rewriteContent("c", "project")},
			{Kind: KindRewrite, File: "keep.md", Ref: "a.md", Content: rewriteContent("keep", "project")},
		}, testFacts(t))

		assert.Len(t, rejected, 4)
		for _, r := range rejected {
			assert.Equal(t, "invalid rewrite", r.Reason)
		}
	})

	t.Run("file already used by an earlier change", func(t *testing.T) {
		accepted, rejected := Validate([]Change{
			{Kind: KindArchive, File: "a.md", Reason: archive.ReasonExpired},
			{Kind: KindRewrite, File: "a.md", Content: rewriteContent("a", "project")},
		}, testFacts(t))

		assert.Len(t, accepted, 1)
		assert.Equal(t, []Rejected{{File: "a.md", Reason: "file already used by another change"}}, rejected)
	})

	t.Run("rewritten file is not changed again", func(t *testing.T) {
		accepted, rejected := Validate([]Change{
			{Kind: KindRewrite, File: "a.md", Content: rewriteContent("a", "project")},
			{Kind: KindArchive, File: "a.md", Reason: archive.ReasonExpired},
			{Kind: KindRewrite, File: "a.md", Content: rewriteContent("a", "project")},
			{Kind: KindMove, File: "a.md", Target: "HOME-dev-lib"},
			{Kind: KindMerge, File: "keep.md", From: []string{"a.md"}, Content: validMergeContent()},
		}, testFacts(t))

		assert.Len(t, accepted, 1)
		assert.Len(t, rejected, 4)
		for _, r := range rejected {
			assert.Equal(t, "file already used by another change", r.Reason)
		}
	})

	t.Run("rewritten file may be the ref of a later superseded archive", func(t *testing.T) {
		facts := testFacts(t)
		facts.Entries["b.md"] = datedEntry(olderDate)
		facts.Entries["a.md"] = datedEntry(newerDate)
		accepted, rejected := Validate([]Change{
			{Kind: KindRewrite, File: "a.md", Content: rewriteContent("a", "project")},
			{Kind: KindArchive, File: "b.md", Reason: archive.ReasonSuperseded, Ref: "a.md"},
		}, facts)

		assert.Len(t, accepted, 2)
		assert.Empty(t, rejected)
	})

	t.Run("a superseded ref may be rewritten later", func(t *testing.T) {
		facts := testFacts(t)
		facts.Entries["b.md"] = datedEntry(olderDate)
		facts.Entries["a.md"] = datedEntry(newerDate)
		accepted, rejected := Validate([]Change{
			{Kind: KindArchive, File: "b.md", Reason: archive.ReasonSuperseded, Ref: "a.md"},
			{Kind: KindRewrite, File: "a.md", Content: rewriteContent("a", "project")},
		}, facts)

		assert.Len(t, accepted, 2)
		assert.Empty(t, rejected)
	})
}
