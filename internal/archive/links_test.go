package archive

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/layout"
)

func writeNote(t *testing.T, workDir, project, file, content string) {
	t.Helper()
	full := filepath.Join(workDir, filepath.FromSlash(layout.Note(project, file)))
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
	changed, err := Move(workDir, rec)
	require.NoError(t, err)
	return changed
}

func linkRecord(reason Reason, detail string) Record {
	return Record{Project: "alpha-project", File: "old.md", Reason: reason, Detail: detail, RunID: "run-1", At: time.Date(2026, 12, 6, 3, 0, 0, 0, time.UTC)}
}

func TestMoveRewritesLinks(t *testing.T) {
	t.Run("lifted note becomes plain text", func(t *testing.T) {
		workDir := t.TempDir()
		writeNote(t, workDir, "alpha-project", "old.md", "old\n")
		writeNote(t, workDir, "alpha-project", "other.md", "---\nname: other\n---\nsee [[old]] here\n")
		rec := linkRecord(ReasonLifted, "knowledge/rules/x.md")
		changed := archiveNote(t, workDir, rec)

		require.Equal(t, []string{layout.Note("alpha-project", "other.md")}, changed)
		require.Equal(t, "---\nname: other\n---\nsee old here\n", readNote(t, workDir, "alpha-project", "other.md"))
	})

	t.Run("superseded note retargets to the replacement", func(t *testing.T) {
		workDir := t.TempDir()
		writeNote(t, workDir, "alpha-project", "old.md", "old\n")
		writeNote(t, workDir, "alpha-project", "new.md", "---\nname: fresh\n---\nnew\n")
		writeNote(t, workDir, "alpha-project", "other.md", "see [[old]]\n")
		rec := linkRecord(ReasonSuperseded, "new.md")
		archiveNote(t, workDir, rec)

		require.Equal(t, "see [[fresh]]\n", readNote(t, workDir, "alpha-project", "other.md"))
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

	t.Run("missing replacement becomes plain text", func(t *testing.T) {
		workDir := t.TempDir()
		writeNote(t, workDir, "alpha-project", "old.md", "old\n")
		writeNote(t, workDir, "alpha-project", "other.md", "see [[old]]\n")
		rec := linkRecord(ReasonSuperseded, "gone.md")
		archiveNote(t, workDir, rec)

		require.Equal(t, "see old\n", readNote(t, workDir, "alpha-project", "other.md"))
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

	t.Run("notes of another project stay", func(t *testing.T) {
		workDir := t.TempDir()
		writeNote(t, workDir, "alpha-project", "old.md", "old\n")
		writeNote(t, workDir, "beta-project", "other.md", "[[old]]\n")
		rec := linkRecord(ReasonExpired, "")
		changed := archiveNote(t, workDir, rec)

		require.Empty(t, changed)
		require.Equal(t, "[[old]]\n", readNote(t, workDir, "beta-project", "other.md"))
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
}

func TestRewriteAllLinks(t *testing.T) {
	t.Run("rewrites links left behind and a second run changes nothing", func(t *testing.T) {
		workDir := t.TempDir()
		writeNote(t, workDir, "alpha-project", "lifted.md", "x\n")
		writeNote(t, workDir, "alpha-project", "old.md", "x\n")
		writeNote(t, workDir, "alpha-project", "new.md", "x\n")
		archiveNote(t, workDir, Record{Project: "alpha-project", File: "lifted.md", Reason: ReasonLifted, Detail: "knowledge/rules/x.md", RunID: "r", At: time.Date(2026, 12, 6, 3, 0, 0, 0, time.UTC)})
		archiveNote(t, workDir, Record{Project: "alpha-project", File: "old.md", Reason: ReasonSuperseded, Detail: "new.md", RunID: "r", At: time.Date(2026, 12, 6, 3, 0, 0, 0, time.UTC)})
		writeNote(t, workDir, "alpha-project", "other.md", "[[lifted]] [[old]]\n")

		changed, err := RewriteAllLinks(workDir)

		require.NoError(t, err)
		require.Equal(t, []string{layout.Note("alpha-project", "other.md")}, changed)
		require.Equal(t, "lifted [[new]]\n", readNote(t, workDir, "alpha-project", "other.md"))
		again, err := RewriteAllLinks(workDir)
		require.NoError(t, err)
		require.Empty(t, again)
	})

	t.Run("store without an archive changes nothing", func(t *testing.T) {
		workDir := t.TempDir()
		writeNote(t, workDir, "alpha-project", "a.md", "[[b]]\n")

		changed, err := RewriteAllLinks(workDir)

		require.NoError(t, err)
		require.Empty(t, changed)
	})

	t.Run("archive entry without header is skipped", func(t *testing.T) {
		workDir := t.TempDir()
		full := filepath.Join(workDir, filepath.FromSlash(layout.ArchivedNote("alpha-project", "old.md")))
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o750))
		require.NoError(t, os.WriteFile(full, []byte("no header\n"), 0o600))

		changed, err := RewriteAllLinks(workDir)

		require.NoError(t, err)
		require.Empty(t, changed)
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
