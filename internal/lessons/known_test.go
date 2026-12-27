package lessons

import (
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/layout"
)

const (
	knownProject = "HOME-alpha-project"
	otherProject = "HOME-beta-project"
)

func writeKnownFile(t *testing.T, workDir, file, content string) {
	t.Helper()
	full := filepath.Join(workDir, filepath.FromSlash(file))
	require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o750))
	require.NoError(t, os.WriteFile(full, []byte(content), 0o600))
}

func readKnownStore(t *testing.T, workDir string) Known {
	t.Helper()
	got, err := ReadKnown(workDir, knownProject)
	require.NoError(t, err)
	return got
}

func TestReadKnown(t *testing.T) {
	t.Run("empty store", func(t *testing.T) {
		assert.Equal(t, Known{}, readKnownStore(t, t.TempDir()))
	})

	t.Run("symlinked note is not read", func(t *testing.T) {
		workDir := t.TempDir()
		outside := filepath.Join(t.TempDir(), "outside.md")
		require.NoError(t, os.WriteFile(outside, []byte(strings.Repeat("outside words ", 5)), 0o600))
		link := filepath.Join(workDir, filepath.FromSlash(layout.Note(knownProject, "a.md")))
		require.NoError(t, os.MkdirAll(filepath.Dir(link), 0o750))
		require.NoError(t, os.Symlink(outside, link))

		assert.Equal(t, Known{}, readKnownStore(t, workDir))
	})

	t.Run("notes of other projects are not read", func(t *testing.T) {
		workDir := t.TempDir()
		writeKnownFile(t, workDir, layout.Note(otherProject, "far.md"), "The deploy queue must be drained before a restart.\n")

		assert.Equal(t, Known{}, readKnownStore(t, workDir))
	})

	t.Run("symlinked project directory is not read", func(t *testing.T) {
		workDir := t.TempDir()
		writeKnownFile(t, workDir, layout.Note(otherProject, "far.md"), "The deploy queue must be drained before a restart.\n")
		require.NoError(t, os.Symlink(
			filepath.Join(workDir, filepath.FromSlash(path.Dir(layout.NotesDir(otherProject)))),
			filepath.Join(workDir, filepath.FromSlash(path.Dir(layout.NotesDir(knownProject)))),
		))

		assert.Equal(t, Known{}, readKnownStore(t, workDir))
	})

	t.Run("splits at headings, list items and blank lines", func(t *testing.T) {
		workDir := t.TempDir()
		body := "## A heading long enough to be counted as one passage\n" +
			"- first list item that is long enough to be kept here\n" +
			"- second list item that is long enough to be kept here\n\n" +
			"short\n\nA closing paragraph that is long enough to be kept.\n"
		writeKnownFile(t, workDir, layout.Rule("go.md"), body)

		assert.Len(t, readKnownStore(t, workDir).passages, 4)
	})

	t.Run("unreadable file", func(t *testing.T) {
		workDir := t.TempDir()
		writeKnownFile(t, workDir, layout.Instructions(), "x")
		full := filepath.Join(workDir, filepath.FromSlash(layout.Instructions()))
		require.NoError(t, os.Chmod(full, 0))
		if os.Geteuid() == 0 {
			t.Skip("root reads every file")
		}

		_, err := ReadKnown(workDir, knownProject)

		require.ErrorIs(t, err, os.ErrPermission)
	})
}

func TestKnownTitles(t *testing.T) {
	t.Run("one line per item sorted by kind and name", func(t *testing.T) {
		workDir := t.TempDir()
		writeKnownFile(t, workDir, layout.Note(knownProject, "b.md"), "---\ndescription: second note\n---\nx\n")
		writeKnownFile(t, workDir, layout.Note(knownProject, "a.md"), "# First heading\n")
		writeKnownFile(t, workDir, layout.Rule("go.md"), "# Go\n```sh\n# not a heading\n```\n- **No any.** text\n**Errors** text\n")
		writeKnownFile(t, workDir, layout.Skill("deploy"), "---\ndescription: ship it\n---\nx\n")
		writeKnownFile(t, workDir, layout.Instructions(), "# Title\n\n- **Ask first.** always\n**No sudo.**\n")

		got := readKnownStore(t, workDir).Titles()

		assert.Equal(t, "- instructions: Ask first.; No sudo.\n"+
			"- note a: First heading\n"+
			"- note b: second note\n"+
			"- rule go: Go; No any.; Errors\n"+
			"- skill deploy: ship it\n", got)
	})

	t.Run("cuts at rune boundaries", func(t *testing.T) {
		workDir := t.TempDir()
		writeKnownFile(t, workDir, layout.Rule("go.md"), "# "+strings.Repeat("è", ruleTitleRunes+1)+"\n")

		got := readKnownStore(t, workDir).Titles()

		assert.Equal(t, "- rule go: "+strings.Repeat("è", ruleTitleRunes)+"\n", got)
	})
}

func TestKnownRelated(t *testing.T) {
	lesson := Lesson{Description: "queue restart", Text: "drain the queue."}

	t.Run("best passage first and unrelated left out", func(t *testing.T) {
		workDir := t.TempDir()
		writeKnownFile(t, workDir, layout.Rule("a.md"), "Our queue is listed on a status page, among many others.\n")
		writeKnownFile(t, workDir, layout.Rule("b.md"), "Drain the queue before a restart, or jobs are lost.\n")
		writeKnownFile(t, workDir, layout.Rule("c.md"), "Nothing here talks about a related subject at all, sorry.\n")

		got := readKnownStore(t, workDir).related(lesson, relatedPassages)

		require.Len(t, got, 2)
		assert.Equal(t, layout.Rule("b.md"), got[0].file)
		assert.Equal(t, layout.Rule("a.md"), got[1].file)
	})

	t.Run("ties keep file and position order and stop at n", func(t *testing.T) {
		workDir := t.TempDir()
		same := "- drain the queue number one of the service\n- drain the queue number two of the service\n"
		writeKnownFile(t, workDir, layout.Rule("b.md"), same)
		writeKnownFile(t, workDir, layout.Rule("a.md"), same)

		got := readKnownStore(t, workDir).related(lesson, 3)

		require.Len(t, got, 3)
		assert.Equal(t, layout.Rule("a.md"), got[0].file)
		assert.Contains(t, got[0].text, "number one")
		assert.Contains(t, got[1].text, "number two")
		assert.Equal(t, layout.Rule("b.md"), got[2].file)
	})

	t.Run("no passages", func(t *testing.T) {
		assert.Empty(t, Known{}.related(lesson, relatedPassages))
	})
}
