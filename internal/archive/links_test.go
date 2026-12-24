package archive

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/storelinks"
)

func writeNote(t *testing.T, workDir, project, file, content string) {
	t.Helper()
	writeStoreFile(t, workDir, layout.Note(project, file), content)
}

func writeStoreFile(t *testing.T, workDir, rel, content string) {
	t.Helper()
	full := filepath.Join(workDir, filepath.FromSlash(rel))
	require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o750))
	require.NoError(t, os.WriteFile(full, []byte(content), 0o600))
}

func readNote(t *testing.T, workDir, project, file string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(workDir, filepath.FromSlash(layout.Note(project, file))))
	require.NoError(t, err)
	return string(data)
}

func archiveNote(t *testing.T, workDir string, rec Record) []string {
	t.Helper()
	moved, err := Move(workDir, rec)
	require.NoError(t, err)
	return moved.Changed
}

func linkRecord(reason Reason, detail string) Record {
	return Record{Project: "alpha-project", File: "old.md", Reason: reason, Detail: detail, RunID: "run-1", At: time.Date(2026, 12, 6, 3, 0, 0, 0, time.UTC)}
}

func TestMoveRewritesLinks(t *testing.T) {
	t.Run("lifted note links to the rule", func(t *testing.T) {
		workDir := t.TempDir()
		writeStoreFile(t, workDir, layout.Rule("x.md"), "rule\n")
		writeNote(t, workDir, "alpha-project", "old.md", "old\n")
		writeNote(t, workDir, "alpha-project", "other.md", "---\nname: other\n---\nsee [[old]] here\n")
		rec := linkRecord(ReasonLifted, "knowledge/rules/x.md")
		changed := archiveNote(t, workDir, rec)

		require.Equal(t, []string{layout.Note("alpha-project", "other.md")}, changed)
		require.Equal(t, "---\nname: other\n---\nsee [[x]] here\n", readNote(t, workDir, "alpha-project", "other.md"))
	})

	t.Run("superseded note retargets to the replacement", func(t *testing.T) {
		workDir := t.TempDir()
		writeNote(t, workDir, "alpha-project", "old.md", "old\n")
		writeNote(t, workDir, "alpha-project", "new.md", "---\nname: fresh\n---\nnew\n")
		writeNote(t, workDir, "alpha-project", "other.md", "see [[old]]\n")
		rec := linkRecord(ReasonSuperseded, "new.md")
		archiveNote(t, workDir, rec)

		require.Equal(t, "see [[new]]\n", readNote(t, workDir, "alpha-project", "other.md"))
	})

	t.Run("duplicate note retargets to the replacement", func(t *testing.T) {
		workDir := t.TempDir()
		writeNote(t, workDir, "alpha-project", "old.md", "old\n")
		writeNote(t, workDir, "alpha-project", "new.md", "new\n")
		writeNote(t, workDir, "alpha-project", "other.md", "see [[old]]\n")
		rec := linkRecord(ReasonDuplicate, "new.md")
		archiveNote(t, workDir, rec)

		require.Equal(t, "see [[new]]\n", readNote(t, workDir, "alpha-project", "other.md"))
	})

	t.Run("unresolvable replacement leaves the link broken", func(t *testing.T) {
		workDir := t.TempDir()
		writeNote(t, workDir, "alpha-project", "old.md", "old\n")
		writeNote(t, workDir, "alpha-project", "other.md", "see [[old]]\n")
		rec := linkRecord(ReasonSuperseded, "gone.md")
		changed := archiveNote(t, workDir, rec)

		require.Empty(t, changed)
		require.Equal(t, "see [[old]]\n", readNote(t, workDir, "alpha-project", "other.md"))
	})

	t.Run("replacement linking to the archived note is unlinked", func(t *testing.T) {
		workDir := t.TempDir()
		writeNote(t, workDir, "alpha-project", "old.md", "old\n")
		writeNote(t, workDir, "alpha-project", "new.md", "back to [[old]]\n")
		rec := linkRecord(ReasonSuperseded, "new.md")
		archiveNote(t, workDir, rec)

		require.Equal(t, "back to old\n", readNote(t, workDir, "alpha-project", "new.md"))
	})

	t.Run("label survives a retarget and shows on unlink", func(t *testing.T) {
		workDir := t.TempDir()
		writeNote(t, workDir, "alpha-project", "old.md", "old\n")
		writeNote(t, workDir, "alpha-project", "new.md", "new\n")
		writeNote(t, workDir, "alpha-project", "other.md", "[[old|shown]]\n")
		retargeted := linkRecord(ReasonSuperseded, "new.md")
		archiveNote(t, workDir, retargeted)

		require.Equal(t, "[[new|shown]]\n", readNote(t, workDir, "alpha-project", "other.md"))
	})

	t.Run("label shows when unlinked", func(t *testing.T) {
		workDir := t.TempDir()
		writeNote(t, workDir, "alpha-project", "old.md", "old\n")
		writeNote(t, workDir, "alpha-project", "other.md", "[[old|shown]]\n")
		rec := linkRecord(ReasonExpired, "")
		archiveNote(t, workDir, rec)

		require.Equal(t, "shown\n", readNote(t, workDir, "alpha-project", "other.md"))
	})

	t.Run("link by frontmatter name is rewritten", func(t *testing.T) {
		workDir := t.TempDir()
		writeNote(t, workDir, "alpha-project", "old.md", "---\nname: old-name\n---\nold\n")
		writeNote(t, workDir, "alpha-project", "other.md", "[[old-name]]\n")
		rec := linkRecord(ReasonExpired, "")
		archiveNote(t, workDir, rec)

		require.Equal(t, "old-name\n", readNote(t, workDir, "alpha-project", "other.md"))
	})

	t.Run("code fence and inline code stay", func(t *testing.T) {
		workDir := t.TempDir()
		writeNote(t, workDir, "alpha-project", "old.md", "old\n")
		content := "```\n[[old]]\n```\n`[[old]]`\n"
		writeNote(t, workDir, "alpha-project", "other.md", content)
		rec := linkRecord(ReasonExpired, "")
		changed := archiveNote(t, workDir, rec)

		require.Empty(t, changed)
		require.Equal(t, content, readNote(t, workDir, "alpha-project", "other.md"))
	})

	t.Run("links to other notes stay and unchanged files are not rewritten", func(t *testing.T) {
		workDir := t.TempDir()
		writeNote(t, workDir, "alpha-project", "old.md", "old\n")
		writeNote(t, workDir, "alpha-project", "other.md", "[[elsewhere]] [[missing]]\n")
		stamp := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
		full := filepath.Join(workDir, filepath.FromSlash(layout.Note("alpha-project", "other.md")))
		require.NoError(t, os.Chtimes(full, stamp, stamp))

		changed := archiveNote(t, workDir, linkRecord(ReasonExpired, ""))

		require.Empty(t, changed)
		info, err := os.Stat(full)
		require.NoError(t, err)
		require.True(t, info.ModTime().Equal(stamp))
	})

	t.Run("expired note becomes plain text in another project", func(t *testing.T) {
		workDir := t.TempDir()
		writeNote(t, workDir, "alpha-project", "old.md", "old\n")
		writeNote(t, workDir, "beta-project", "other.md", "[[old]]\n")
		rec := linkRecord(ReasonExpired, "")
		changed := archiveNote(t, workDir, rec)

		require.Equal(t, []string{layout.Note("beta-project", "other.md")}, changed)
		require.Equal(t, "old\n", readNote(t, workDir, "beta-project", "other.md"))
	})

	t.Run("a live note with the same slug keeps its links", func(t *testing.T) {
		workDir := t.TempDir()
		writeNote(t, workDir, "alpha-project", "old.md", "old\n")
		writeNote(t, workDir, "alpha-project", "twin.md", "---\nname: old\n---\ntwin\n")
		writeNote(t, workDir, "alpha-project", "other.md", "[[old]]\n")
		rec := linkRecord(ReasonExpired, "")
		changed := archiveNote(t, workDir, rec)

		require.Empty(t, changed)
	})

	t.Run("returned paths are sorted", func(t *testing.T) {
		workDir := t.TempDir()
		writeNote(t, workDir, "alpha-project", "old.md", "old\n")
		writeNote(t, workDir, "alpha-project", "b.md", "[[old]]\n")
		writeNote(t, workDir, "alpha-project", "a.md", "[[old]]\n")
		rec := linkRecord(ReasonExpired, "")
		changed := archiveNote(t, workDir, rec)

		require.Equal(t, []string{layout.Note("alpha-project", "a.md"), layout.Note("alpha-project", "b.md")}, changed)
	})

	t.Run("lifted by a rule retargets in another project", func(t *testing.T) {
		workDir := t.TempDir()
		writeStoreFile(t, workDir, layout.Rule("x.md"), "rule\n")
		writeNote(t, workDir, "alpha-project", "old.md", "old\n")
		writeNote(t, workDir, "beta-project", "other.md", "see [[old]]\n")

		changed := archiveNote(t, workDir, linkRecord(ReasonLifted, layout.Rule("x.md")))

		require.Equal(t, []string{layout.Note("beta-project", "other.md")}, changed)
		require.Equal(t, "see [[x]]\n", readNote(t, workDir, "beta-project", "other.md"))
	})

	t.Run("lifted by a skill retargets in the same project", func(t *testing.T) {
		workDir := t.TempDir()
		writeStoreFile(t, workDir, layout.Skill("deploy-app"), "---\nname: deploy-app\ndescription: d\n---\nskill\n")
		writeNote(t, workDir, "alpha-project", "old.md", "old\n")
		writeNote(t, workDir, "alpha-project", "other.md", "see [[old]]\n")

		changed := archiveNote(t, workDir, linkRecord(ReasonLifted, layout.Skill("deploy-app")))

		require.Equal(t, []string{layout.Note("alpha-project", "other.md")}, changed)
		require.Equal(t, "see [[deploy-app]]\n", readNote(t, workDir, "alpha-project", "other.md"))
	})

	t.Run("lifted by a skill retargets in another project", func(t *testing.T) {
		workDir := t.TempDir()
		writeStoreFile(t, workDir, layout.Skill("deploy-app"), "---\nname: deploy-app\ndescription: d\n---\nskill\n")
		writeNote(t, workDir, "alpha-project", "old.md", "old\n")
		writeNote(t, workDir, "beta-project", "other.md", "see [[old]]\n")

		changed := archiveNote(t, workDir, linkRecord(ReasonLifted, layout.Skill("deploy-app")))

		require.Equal(t, []string{layout.Note("beta-project", "other.md")}, changed)
		require.Equal(t, "see [[deploy-app]]\n", readNote(t, workDir, "beta-project", "other.md"))
	})

	t.Run("superseded note retargets in another project", func(t *testing.T) {
		workDir := t.TempDir()
		writeNote(t, workDir, "alpha-project", "new.md", "new\n")
		writeNote(t, workDir, "alpha-project", "old.md", "old\n")
		writeNote(t, workDir, "beta-project", "other.md", "see [[old]]\n")

		changed := archiveNote(t, workDir, linkRecord(ReasonSuperseded, "new.md"))

		require.Equal(t, []string{layout.Note("beta-project", "other.md")}, changed)
		require.Equal(t, "see [[new]]\n", readNote(t, workDir, "beta-project", "other.md"))
	})

	t.Run("duplicate note retargets in another project", func(t *testing.T) {
		workDir := t.TempDir()
		writeNote(t, workDir, "alpha-project", "new.md", "new\n")
		writeNote(t, workDir, "alpha-project", "old.md", "old\n")
		writeNote(t, workDir, "beta-project", "other.md", "see [[old]]\n")

		changed := archiveNote(t, workDir, linkRecord(ReasonDuplicate, "new.md"))

		require.Equal(t, []string{layout.Note("beta-project", "other.md")}, changed)
		require.Equal(t, "see [[new]]\n", readNote(t, workDir, "beta-project", "other.md"))
	})

	t.Run("expired note becomes plain text", func(t *testing.T) {
		workDir := t.TempDir()
		writeNote(t, workDir, "alpha-project", "old.md", "old\n")
		writeNote(t, workDir, "alpha-project", "other.md", "see [[old]]\n")

		changed := archiveNote(t, workDir, linkRecord(ReasonExpired, ""))

		require.Equal(t, []string{layout.Note("alpha-project", "other.md")}, changed)
		require.Equal(t, "see old\n", readNote(t, workDir, "alpha-project", "other.md"))
	})

	t.Run("unused note becomes plain text", func(t *testing.T) {
		workDir := t.TempDir()
		writeNote(t, workDir, "alpha-project", "old.md", "old\n")
		writeNote(t, workDir, "alpha-project", "other.md", "see [[old]]\n")

		changed := archiveNote(t, workDir, linkRecord(ReasonUnused, ""))

		require.Equal(t, []string{layout.Note("alpha-project", "other.md")}, changed)
		require.Equal(t, "see old\n", readNote(t, workDir, "alpha-project", "other.md"))
	})

	t.Run("unused note becomes plain text in another project", func(t *testing.T) {
		workDir := t.TempDir()
		writeNote(t, workDir, "alpha-project", "old.md", "old\n")
		writeNote(t, workDir, "beta-project", "other.md", "see [[old]]\n")

		changed := archiveNote(t, workDir, linkRecord(ReasonUnused, ""))

		require.Equal(t, []string{layout.Note("beta-project", "other.md")}, changed)
		require.Equal(t, "see old\n", readNote(t, workDir, "beta-project", "other.md"))
	})
}

func TestReadAndWithDetail(t *testing.T) {
	data := []byte("<!-- archived\nreason: lifted\ndetail: global/rules/x.md\nrun: run-1\nat: 2026-12-06T03:00:00Z\nsha256: abc\n-->\nbody\n")

	t.Run("reads the record", func(t *testing.T) {
		rec, err := Read(data)

		require.NoError(t, err)
		require.Equal(t, ReasonLifted, rec.Reason)
		require.Equal(t, "global/rules/x.md", rec.Detail)
		require.Equal(t, "run-1", rec.RunID)
		require.True(t, rec.At.Equal(time.Date(2026, 12, 6, 3, 0, 0, 0, time.UTC)))
	})

	t.Run("headerless data is malformed", func(t *testing.T) {
		_, err := Read([]byte("body\n"))

		require.ErrorIs(t, err, ErrMalformedHeader)
	})

	t.Run("detail replaced and other lines identical", func(t *testing.T) {
		rewritten, err := WithDetail(data, "knowledge/rules/x.md")

		require.NoError(t, err)
		require.Equal(t, "<!-- archived\nreason: lifted\ndetail: knowledge/rules/x.md\nrun: run-1\nat: 2026-12-06T03:00:00Z\nsha256: abc\n-->\nbody\n", string(rewritten))
	})

	t.Run("headerless data is malformed for detail", func(t *testing.T) {
		_, err := WithDetail([]byte("body\n"), "x")

		require.ErrorIs(t, err, ErrMalformedHeader)
	})
}

func TestReplacementOf(t *testing.T) {
	content := []byte("---\nname: old-name\n---\nold\n")

	t.Run("lifted targets the file in the detail", func(t *testing.T) {
		got := ReplacementOf(linkRecord(ReasonLifted, layout.Rule("x.md")), content)

		require.Equal(t, storelinks.Replacement{Project: "alpha-project", Names: []string{"old", "old-name"}, Target: layout.Rule("x.md")}, got)
	})

	t.Run("superseded targets the note in the detail", func(t *testing.T) {
		got := ReplacementOf(linkRecord(ReasonSuperseded, "new.md"), content)

		require.Equal(t, layout.Note("alpha-project", "new.md"), got.Target)
	})

	t.Run("duplicate targets the note in the detail", func(t *testing.T) {
		got := ReplacementOf(linkRecord(ReasonDuplicate, "new.md"), content)

		require.Equal(t, layout.Note("alpha-project", "new.md"), got.Target)
	})

	t.Run("expired has no target", func(t *testing.T) {
		got := ReplacementOf(linkRecord(ReasonExpired, "no longer true"), content)

		require.Empty(t, got.Target)
	})

	t.Run("unused has no target", func(t *testing.T) {
		got := ReplacementOf(linkRecord(ReasonUnused, ""), content)

		require.Empty(t, got.Target)
	})
}

func TestReplacements(t *testing.T) {
	archived := func(t *testing.T, reason Reason, detail string) ([]storelinks.Replacement, error) {
		t.Helper()
		workDir := t.TempDir()
		writeNote(t, workDir, "alpha-project", "old.md", "---\nname: old-name\n---\nold\n")
		archiveNote(t, workDir, linkRecord(reason, detail))
		return Replacements(workDir)
	}
	want := func(target string) []storelinks.Replacement {
		return []storelinks.Replacement{{Project: "alpha-project", Names: []string{"old", "old-name"}, Target: target}}
	}

	t.Run("lifted", func(t *testing.T) {
		got, err := archived(t, ReasonLifted, layout.Skill("deploy-app"))

		require.NoError(t, err)
		require.Equal(t, want(layout.Skill("deploy-app")), got)
	})

	t.Run("superseded", func(t *testing.T) {
		got, err := archived(t, ReasonSuperseded, "new.md")

		require.NoError(t, err)
		require.Equal(t, want(layout.Note("alpha-project", "new.md")), got)
	})

	t.Run("duplicate", func(t *testing.T) {
		got, err := archived(t, ReasonDuplicate, "new.md")

		require.NoError(t, err)
		require.Equal(t, want(layout.Note("alpha-project", "new.md")), got)
	})

	t.Run("expired is left out", func(t *testing.T) {
		got, err := archived(t, ReasonExpired, "no longer true")

		require.NoError(t, err)
		require.Empty(t, got)
	})

	t.Run("unused is left out", func(t *testing.T) {
		got, err := archived(t, ReasonUnused, "")

		require.NoError(t, err)
		require.Empty(t, got)
	})

	t.Run("name archived in two projects is left out", func(t *testing.T) {
		workDir := t.TempDir()
		writeNote(t, workDir, "alpha-project", "old.md", "old\n")
		archiveNote(t, workDir, linkRecord(ReasonLifted, layout.Rule("x.md")))
		writeNote(t, workDir, "beta-project", "old.md", "old\n")
		expired := linkRecord(ReasonExpired, "")
		expired.Project = "beta-project"
		archiveNote(t, workDir, expired)

		got, err := Replacements(workDir)

		require.NoError(t, err)
		require.Empty(t, got)
	})

	t.Run("malformed header is skipped", func(t *testing.T) {
		workDir := t.TempDir()
		writeStoreFile(t, workDir, layout.ArchivedNote("alpha-project", "bad.md"), "no header\n")
		writeNote(t, workDir, "alpha-project", "old.md", "old\n")
		archiveNote(t, workDir, linkRecord(ReasonLifted, layout.Rule("x.md")))

		got, err := Replacements(workDir)

		require.NoError(t, err)
		require.Len(t, got, 1)
		require.Equal(t, layout.Rule("x.md"), got[0].Target)
	})

	t.Run("no archive", func(t *testing.T) {
		got, err := Replacements(t.TempDir())

		require.NoError(t, err)
		require.Empty(t, got)
	})

	t.Run("sorted by path", func(t *testing.T) {
		workDir := t.TempDir()
		for _, file := range []string{"b.md", "a.md"} {
			writeNote(t, workDir, "alpha-project", file, "body\n")
			rec := linkRecord(ReasonLifted, layout.Rule("x.md"))
			rec.File = file
			archiveNote(t, workDir, rec)
		}

		got, err := Replacements(workDir)

		require.NoError(t, err)
		require.Len(t, got, 2)
		require.Equal(t, []string{"a"}, got[0].Names)
		require.Equal(t, []string{"b"}, got[1].Names)
	})
}
