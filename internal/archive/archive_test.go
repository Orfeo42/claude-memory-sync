package archive

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/layout"
)

var testTime = time.Date(2026, 12, 6, 3, 0, 0, 0, time.UTC)

func seed(t *testing.T, content string) string {
	t.Helper()
	workDir := t.TempDir()
	dir := filepath.Join(workDir, filepath.FromSlash(layout.NotesDir("p")))
	require.NoError(t, os.MkdirAll(dir, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.md"), []byte(content), 0o600))
	return workDir
}

func record(project, file string) Record {
	return Record{Project: project, File: file, Reason: ReasonSuperseded, Detail: "by other.md", RunID: "run-1", At: testTime}
}

func TestPath(t *testing.T) {
	t.Run("builds archive path", func(t *testing.T) {
		assert.Equal(t, layout.ArchivedNote("p", "a.md"), Path("p", "a.md"))
	})
}

func moveError(workDir string, rec Record) error {
	_, err := Move(workDir, rec)
	return err
}

func TestMove(t *testing.T) {
	t.Run("archives with header and original bytes", func(t *testing.T) {
		original := "---\nname: a\n---\nbody\n"
		workDir := seed(t, original)

		archiveNote(t, workDir, record("p", "a.md"))

		_, err := os.Stat(filepath.Join(workDir, filepath.FromSlash(layout.Note("p", "a.md"))))
		assert.True(t, os.IsNotExist(err))
		data, err := os.ReadFile(filepath.Join(workDir, filepath.FromSlash(layout.ArchivedNote("p", "a.md"))))
		require.NoError(t, err)
		sum := sha256.Sum256([]byte(original))
		want := "<!-- archived\nreason: superseded\ndetail: by other.md\nrun: run-1\nat: 2026-12-06T03:00:00Z\nsha256: " +
			hex.EncodeToString(sum[:]) + "\n-->\n" + original
		assert.Equal(t, want, string(data))
	})

	t.Run("missing source is not found", func(t *testing.T) {
		_, err := Move(t.TempDir(), record("p", "a.md"))
		require.ErrorIs(t, err, domain.ErrNotFound)
	})

	t.Run("directory source is not found", func(t *testing.T) {
		workDir := t.TempDir()
		require.NoError(t, os.MkdirAll(filepath.Join(workDir, filepath.FromSlash(layout.Note("p", "a.md"))), 0o750))
		_, err := Move(workDir, record("p", "a.md"))
		require.ErrorIs(t, err, domain.ErrNotFound)
	})

	t.Run("invalid project", func(t *testing.T) {
		workDir := seed(t, "x")
		require.ErrorIs(t, moveError(workDir, record("", "a.md")), domain.ErrValidation)
		require.ErrorIs(t, moveError(workDir, record("..", "a.md")), domain.ErrValidation)
		require.ErrorIs(t, moveError(workDir, record("a/b", "a.md")), domain.ErrValidation)
	})

	t.Run("invalid file", func(t *testing.T) {
		workDir := seed(t, "x")
		require.ErrorIs(t, moveError(workDir, record("p", "")), domain.ErrValidation)
		require.ErrorIs(t, moveError(workDir, record("p", "../a.md")), domain.ErrValidation)
		require.ErrorIs(t, moveError(workDir, record("p", "a.txt")), domain.ErrValidation)
	})

	t.Run("invalid reason", func(t *testing.T) {
		workDir := seed(t, "x")
		rec := record("p", "a.md")
		rec.Reason = "bogus"
		require.ErrorIs(t, moveError(workDir, rec), domain.ErrValidation)
	})

	t.Run("detail is sanitised to one line without comment end", func(t *testing.T) {
		workDir := seed(t, "x")
		rec := record("p", "a.md")
		rec.Detail = "line one\nline two --> evil"

		archiveNote(t, workDir, rec)

		data, err := os.ReadFile(filepath.Join(workDir, filepath.FromSlash(layout.ArchivedNote("p", "a.md"))))
		require.NoError(t, err)
		assert.Contains(t, string(data), "detail: line one line two - > evil\n")
		assert.Equal(t, 1, strings.Count(string(data), "-->"))
	})

	t.Run("overwrites existing archive file", func(t *testing.T) {
		workDir := seed(t, "first")
		archiveNote(t, workDir, record("p", "a.md"))
		require.NoError(t, os.WriteFile(filepath.Join(workDir, filepath.FromSlash(layout.Note("p", "a.md"))), []byte("second"), 0o600))

		archiveNote(t, workDir, record("p", "a.md"))

		known, err := Known(workDir, "p", "a.md", func(_ Record, archived []byte) bool { return string(archived) == "second" })
		require.NoError(t, err)
		assert.True(t, known)
	})
}

func TestKnown(t *testing.T) {
	t.Run("identical bytes are known", func(t *testing.T) {
		workDir := seed(t, "content")
		archiveNote(t, workDir, record("p", "a.md"))

		known, err := Known(workDir, "p", "a.md", func(_ Record, archived []byte) bool { return string(archived) == "content" })
		require.NoError(t, err)
		assert.True(t, known)
	})

	t.Run("changed bytes are not known", func(t *testing.T) {
		workDir := seed(t, "content")
		archiveNote(t, workDir, record("p", "a.md"))

		known, err := Known(workDir, "p", "a.md", func(_ Record, archived []byte) bool { return string(archived) == "content changed" })
		require.NoError(t, err)
		assert.False(t, known)
	})

	t.Run("not archived is not known", func(t *testing.T) {
		known, err := Known(t.TempDir(), "p", "a.md", func(_ Record, archived []byte) bool { return string(archived) == "content" })
		require.NoError(t, err)
		assert.False(t, known)
	})

	t.Run("malformed header errors", func(t *testing.T) {
		workDir := t.TempDir()
		dir := filepath.Join(workDir, filepath.Dir(filepath.FromSlash(layout.ArchivedNote("p", "a.md"))))
		require.NoError(t, os.MkdirAll(dir, 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "a.md"), []byte("no header"), 0o600))

		_, err := Known(workDir, "p", "a.md", func(_ Record, archived []byte) bool { return string(archived) == "content" })
		require.ErrorIs(t, err, ErrMalformedHeader)
	})
}

func archivedFile(t *testing.T, content string) []byte {
	t.Helper()
	workDir := seed(t, content)
	archiveNote(t, workDir, record("p", "a.md"))
	data, err := os.ReadFile(filepath.Join(workDir, filepath.FromSlash(Path("p", "a.md"))))
	require.NoError(t, err)
	return data
}

func TestBody(t *testing.T) {
	t.Run("returns the note after the header", func(t *testing.T) {
		body, err := Body(archivedFile(t, "note body\n"))
		require.NoError(t, err)
		assert.Equal(t, "note body\n", string(body))
	})

	t.Run("data without header is malformed", func(t *testing.T) {
		_, err := Body([]byte("note body\n"))
		require.ErrorIs(t, err, ErrMalformedHeader)
	})

	t.Run("header without hash is malformed", func(t *testing.T) {
		_, err := Body([]byte(headerStart + "reason: expired\n" + headerEnd + "x"))
		require.ErrorIs(t, err, ErrMalformedHeader)
	})
}

func TestWithBody(t *testing.T) {
	t.Run("keeps the header and hashes the new body", func(t *testing.T) {
		data := archivedFile(t, "note body\n")
		replaced, err := WithBody(data, []byte("other body\n"))
		require.NoError(t, err)
		sum := sha256.Sum256([]byte("other body\n"))
		assert.Contains(t, string(replaced), "reason: superseded\n")
		assert.Contains(t, string(replaced), shaPrefix+hex.EncodeToString(sum[:])+"\n")
		assert.True(t, strings.HasSuffix(string(replaced), headerEnd+"other body\n"))
	})

	t.Run("data without header is malformed", func(t *testing.T) {
		_, err := WithBody([]byte("note body\n"), []byte("x"))
		require.ErrorIs(t, err, ErrMalformedHeader)
	})
}
