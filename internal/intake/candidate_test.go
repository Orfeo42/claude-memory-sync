package intake

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/archive"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitutil/gittest"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/synclist"
)

const archiveProject = "p"

func archiveEntry(t *testing.T, workDir, file, content string) {
	t.Helper()
	dir := filepath.Join(workDir, filepath.FromSlash(layout.NotesDir(archiveProject)))
	require.NoError(t, os.MkdirAll(dir, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(dir, file), []byte(content), 0o600))
	moved, err := archive.Move(workDir, archive.Record{
		Project: archiveProject, File: file, Reason: archive.ReasonUnused, RunID: "r", At: time.Now(),
	})
	require.NoError(t, err)
	require.Empty(t, moved.Changed)
}

func TestCandidateReaderStoreContent(t *testing.T) {
	newReader := func(reposDir string) CandidateReader {
		return CandidateReader{ReposDir: reposDir, Converter: newConverter()}
	}
	noteCandidate := MemoryCandidate{Project: "p", Path: "projects/p/memory/a.md", StorePath: layout.Note("p", "a.md")}

	t.Run("returns exact bytes of a note without frontmatter", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		clientRepo := filepath.Join(reposDir, "clients", "c1.git")
		gittest.InitBareRepo(t, clientRepo)
		head := gittest.CommitFiles(t, clientRepo, map[string]string{
			"projects/p/memory/a.md": "body\n\n",
		}, "seed", time.Now())

		got, err := newReader(reposDir).StoreContent(context.Background(),
			ClientScan{ID: "c1", Head: head, Client: synclist.DefaultClient()}, noteCandidate)

		require.NoError(t, err)
		assert.Equal(t, "body\n\n", string(got))
	})

	t.Run("returns the converted neutral content", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		clientRepo := filepath.Join(reposDir, "clients", "c1.git")
		gittest.InitBareRepo(t, clientRepo)
		head := gittest.CommitFiles(t, clientRepo, map[string]string{
			"projects/p/memory/a.md": "---\nname: a\nmetadata:\n  type: fact\n---\nbody\n",
		}, "seed", time.Now())

		got, err := newReader(reposDir).StoreContent(context.Background(),
			ClientScan{ID: "c1", Head: head, Client: synclist.DefaultClient()}, noteCandidate)

		require.NoError(t, err)
		assert.Equal(t, "---\nname: a\ntype: fact\n---\nbody\n", string(got))
	})

	t.Run("missing path errors", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		clientRepo := filepath.Join(reposDir, "clients", "c1.git")
		gittest.InitBareRepo(t, clientRepo)
		head := gittest.CommitFiles(t, clientRepo, map[string]string{"global/CLAUDE.md": "x"}, "seed", time.Now())

		_, err := newReader(reposDir).StoreContent(context.Background(),
			ClientScan{ID: "c1", Head: head, Client: synclist.DefaultClient()}, noteCandidate)

		require.Error(t, err)
	})

	t.Run("a candidate whose store path is not produced errors as internal", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		clientRepo := filepath.Join(reposDir, "clients", "c1.git")
		gittest.InitBareRepo(t, clientRepo)
		head := gittest.CommitFiles(t, clientRepo, map[string]string{"projects/p/memory/a.md": "x"}, "seed", time.Now())
		stray := MemoryCandidate{Project: "p", Path: "projects/p/memory/a.md", StorePath: layout.Note("p", "other.md")}

		_, err := newReader(reposDir).StoreContent(context.Background(),
			ClientScan{ID: "c1", Head: head, Client: synclist.DefaultClient()}, stray)

		require.ErrorIs(t, err, domain.ErrInternal)
	})
}

func TestDropKnown(t *testing.T) {
	setup := func(t *testing.T) (string, string, ScanResult) {
		t.Helper()
		base := t.TempDir()
		reposDir := filepath.Join(base, "repos")
		clientRepo := filepath.Join(reposDir, "clients", "c1.git")
		gittest.InitBareRepo(t, clientRepo)
		gittest.CommitFiles(t, clientRepo, map[string]string{
			"global/CLAUDE.md":              "cfg",
			"projects/p/memory/archived.md": "same\n",
			"projects/p/memory/changed.md":  "new content\n",
			"projects/p/memory/fresh.md":    "fresh\n",
		}, "seed", time.Now())
		scan, err := Scan(context.Background(), reposDir, synclist.DefaultServer(), newConverter())
		require.NoError(t, err)
		return reposDir, filepath.Join(base, "work"), scan
	}

	t.Run("drops archived identical candidate only", func(t *testing.T) {
		reposDir, workDir, scan := setup(t)
		archiveEntry(t, workDir, "archived.md", "same\n")
		archiveEntry(t, workDir, "changed.md", "old content\n")

		known, err := DropKnown(context.Background(), CandidateReader{ReposDir: reposDir, Converter: newConverter()}, workDir, scan)

		require.NoError(t, err)
		require.Len(t, known.Scan.Clients, 1)
		paths := make([]string, 0, len(known.Scan.Clients[0].Memory))
		for _, cand := range known.Scan.Clients[0].Memory {
			paths = append(paths, cand.Path)
		}
		assert.ElementsMatch(t, []string{"projects/p/memory/changed.md", "projects/p/memory/fresh.md"}, paths)
	})

	t.Run("keeps config head and marker and does not mutate input", func(t *testing.T) {
		reposDir, workDir, scan := setup(t)
		archiveEntry(t, workDir, "archived.md", "same\n")

		known, err := DropKnown(context.Background(), CandidateReader{ReposDir: reposDir, Converter: newConverter()}, workDir, scan)

		require.NoError(t, err)
		assert.Equal(t, scan.Clients[0].Config, known.Scan.Clients[0].Config)
		assert.Equal(t, scan.Clients[0].Head, known.Scan.Clients[0].Head)
		assert.Equal(t, scan.Clients[0].Marker, known.Scan.Clients[0].Marker)
		assert.Equal(t, 3, scan.MemoryCount())
		assert.Equal(t, 2, known.Scan.MemoryCount())
	})

	t.Run("nothing archived keeps all candidates", func(t *testing.T) {
		reposDir, workDir, scan := setup(t)

		known, err := DropKnown(context.Background(), CandidateReader{ReposDir: reposDir, Converter: newConverter()}, workDir, scan)

		require.NoError(t, err)
		assert.Equal(t, 3, known.Scan.MemoryCount())
	})

	archivedRemaining := func(t *testing.T, machine, archived string) int {
		t.Helper()
		reader, scan := scanClients(t, map[string]string{"c1": machine})
		workDir := t.TempDir()
		archiveEntry(t, workDir, "a.md", archived)
		known, err := DropKnown(context.Background(), reader, workDir, scan)
		require.NoError(t, err)
		return known.Scan.MemoryCount()
	}

	t.Run("a later date than the archived note comes back", func(t *testing.T) {
		assert.Equal(t, 1, archivedRemaining(t, claudeNote("2026-12-02T00:00:00Z", "body"), storeNote("2026-12-01T00:00:00Z")))
	})

	t.Run("an equal date stays archived", func(t *testing.T) {
		assert.Zero(t, archivedRemaining(t, claudeNote("2026-12-01T00:00:00Z", "body"), storeNote("2026-12-01T00:00:00Z")))
	})

	t.Run("an earlier date stays archived", func(t *testing.T) {
		assert.Zero(t, archivedRemaining(t, claudeNote("2026-11-30T00:00:00Z", "body"), storeNote("2026-12-01T00:00:00Z")))
	})

	t.Run("no date stays archived", func(t *testing.T) {
		assert.Zero(t, archivedRemaining(t, claudeNote("", "body"), storeNote("2026-12-01T00:00:00Z")))
	})

	t.Run("a date before the archive time of an undated note stays archived", func(t *testing.T) {
		assert.Zero(t, archivedRemaining(t, claudeNote("2026-12-02T00:00:00Z", "body"), storeNote("")))
	})

	t.Run("a date after the archive time of an undated note comes back", func(t *testing.T) {
		reader, scan := scanClients(t, map[string]string{"c1": claudeNote("2026-12-02T00:00:00Z", "body")})
		workDir := t.TempDir()
		writeStoreNote(t, workDir, storeNote(""))
		_, err := archive.Move(workDir, archive.Record{
			Project: archiveProject, File: "a.md", Reason: archive.ReasonUnused, RunID: "r",
			At: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
		})
		require.NoError(t, err)

		known, err := DropKnown(context.Background(), reader, workDir, scan)

		require.NoError(t, err)
		assert.Equal(t, 1, known.Scan.MemoryCount())
	})

	t.Run("a future date is capped at the commit time before comparing", func(t *testing.T) {
		assert.Zero(t, archivedRemaining(t, claudeNote("2027-01-01T00:00:00Z", "body"), storeNote(datedCommit)))
	})

	t.Run("an archived note in the old shape is the same note", func(t *testing.T) {
		assert.Zero(t, archivedRemaining(t, claudeNote("2026-12-01T00:00:00Z", "body"), oldShapeNote("2026-12-01T00:00:00Z")))
	})

	t.Run("a different body comes back", func(t *testing.T) {
		assert.Equal(t, 1, archivedRemaining(t, claudeNote("2026-12-02T00:00:00Z", "new"), storeNote("2026-12-02T00:00:00Z")))
	})

	t.Run("archive dedupe compares the converted content", func(t *testing.T) {
		base := t.TempDir()
		reposDir := filepath.Join(base, "repos")
		workDir := filepath.Join(base, "work")
		clientRepo := filepath.Join(reposDir, "clients", "c1.git")
		gittest.InitBareRepo(t, clientRepo)
		gittest.CommitFiles(t, clientRepo, map[string]string{
			"projects/p/memory/a.md": "---\nname: a\nmetadata:\n  type: fact\n---\nbody\n",
		}, "seed", time.Now())
		scan, err := Scan(context.Background(), reposDir, synclist.DefaultServer(), newConverter())
		require.NoError(t, err)
		archiveEntry(t, workDir, "a.md", "---\nname: a\ntype: fact\n---\nbody\n")

		known, err := DropKnown(context.Background(), CandidateReader{ReposDir: reposDir, Converter: newConverter()}, workDir, scan)

		require.NoError(t, err)
		assert.Zero(t, known.Scan.MemoryCount())
	})

	unchangedKept := func(t *testing.T, stored string, notes map[string]string) []string {
		t.Helper()
		reader, scan := scanClients(t, notes)
		workDir := t.TempDir()
		if stored != "" {
			writeStoreNote(t, workDir, stored)
		}
		known, err := DropKnown(context.Background(), reader, workDir, scan)
		require.NoError(t, err)
		kept := []string{}
		for _, client := range known.Scan.Clients {
			if len(client.Memory) > 0 {
				kept = append(kept, client.ID)
			}
		}
		return kept
	}

	t.Run("an unchanged note is dropped", func(t *testing.T) {
		assert.Empty(t, unchangedKept(t, storeNote("2026-12-01T00:00:00Z"), map[string]string{"c1": claudeNote("2026-12-02T00:00:00Z", "body")}))
	})

	t.Run("a changed note is kept", func(t *testing.T) {
		assert.Equal(t, []string{"c1"}, unchangedKept(t, storeNote(""), map[string]string{"c1": claudeNote("", "new")}))
	})

	t.Run("a new note is kept", func(t *testing.T) {
		assert.Equal(t, []string{"c1"}, unchangedKept(t, "", map[string]string{"c1": claudeNote("", "body")}))
	})

	t.Run("only the client with a change is kept", func(t *testing.T) {
		got := unchangedKept(t, storeNote(""), map[string]string{"c1": claudeNote("", "body"), "c2": claudeNote("", "new")})

		assert.Equal(t, []string{"c2"}, got)
	})

	dates := func(t *testing.T, stored string, notes map[string]string) map[string]string {
		t.Helper()
		reader, scan := scanClients(t, notes)
		workDir := t.TempDir()
		writeStoreNote(t, workDir, stored)
		known, err := DropKnown(context.Background(), reader, workDir, scan)
		require.NoError(t, err)
		formatted := map[string]string{}
		for storePath, at := range known.Dates {
			formatted[storePath] = at.Format(time.RFC3339)
		}
		return formatted
	}
	storePath := layout.Note(archiveProject, "a.md")

	t.Run("a later date is reported", func(t *testing.T) {
		got := dates(t, storeNote("2026-12-01T00:00:00Z"), map[string]string{"c1": claudeNote("2026-12-02T00:00:00Z", "body")})

		assert.Equal(t, map[string]string{storePath: "2026-12-02T00:00:00Z"}, got)
	})

	t.Run("a date for an undated stored note is reported", func(t *testing.T) {
		got := dates(t, storeNote(""), map[string]string{"c1": claudeNote("2026-12-02T00:00:00Z", "body")})

		assert.Equal(t, map[string]string{storePath: "2026-12-02T00:00:00Z"}, got)
	})

	t.Run("a future date is reported as the commit time", func(t *testing.T) {
		got := dates(t, storeNote(""), map[string]string{"c1": claudeNote("2027-01-01T00:00:00Z", "body")})

		assert.Equal(t, map[string]string{storePath: datedCommit}, got)
	})

	t.Run("an equal date is not reported", func(t *testing.T) {
		assert.Empty(t, dates(t, storeNote("2026-12-02T00:00:00Z"), map[string]string{"c1": claudeNote("2026-12-02T00:00:00Z", "body")}))
	})

	t.Run("an earlier date is not reported", func(t *testing.T) {
		assert.Empty(t, dates(t, storeNote("2026-12-03T00:00:00Z"), map[string]string{"c1": claudeNote("2026-12-02T00:00:00Z", "body")}))
	})

	t.Run("a candidate without a date reports nothing", func(t *testing.T) {
		assert.Empty(t, dates(t, storeNote(""), map[string]string{"c1": claudeNote("", "body")}))
	})

	t.Run("the newest date of two machines wins", func(t *testing.T) {
		got := dates(t, storeNote(""), map[string]string{
			"c1": claudeNote("2026-12-03T00:00:00Z", "body"),
			"c2": claudeNote("2026-12-02T00:00:00Z", "body"),
		})

		assert.Equal(t, map[string]string{storePath: "2026-12-03T00:00:00Z"}, got)
	})

	t.Run("counts archived and unchanged candidates apart", func(t *testing.T) {
		reposDir, workDir, scan := setup(t)
		archiveEntry(t, workDir, "archived.md", "same\n")
		require.NoError(t, os.WriteFile(filepath.Join(workDir, filepath.FromSlash(layout.Note(archiveProject, "fresh.md"))), []byte("fresh\n"), 0o600))

		known, err := DropKnown(context.Background(), CandidateReader{ReposDir: reposDir, Converter: newConverter()}, workDir, scan)

		require.NoError(t, err)
		assert.Equal(t, 1, known.Archived)
		assert.Equal(t, 1, known.Unchanged)
		assert.Equal(t, 1, known.Scan.MemoryCount())
	})

	t.Run("a stored note in the old shape counts as dated", func(t *testing.T) {
		assert.Empty(t, dates(t, oldShapeNote("2026-12-03T00:00:00Z"), map[string]string{"c1": claudeNote("2026-12-02T00:00:00Z", "body")}))
	})
}

func TestScanResultMemoryCount(t *testing.T) {
	t.Run("sums memory candidates across clients", func(t *testing.T) {
		scan := ScanResult{Clients: []ClientScan{
			{Memory: []MemoryCandidate{{}, {}}},
			{Memory: []MemoryCandidate{{}}},
		}}
		assert.Equal(t, 3, scan.MemoryCount())
	})
}

const datedCommit = "2026-12-20T10:00:00Z"

func claudeNote(modified, body string) string {
	lines := "---\nname: a\nmetadata:\n  type: fact\n"
	if modified != "" {
		lines += "  modified: " + modified + "\n"
	}
	return lines + "---\n" + body + "\n"
}

func storeNote(updated string) string {
	lines := "---\nname: a\ntype: fact\n"
	if updated != "" {
		lines += "updated: " + updated + "\n"
	}
	return lines + "---\nbody\n"
}

func oldShapeNote(modified string) string {
	return "---\nname: a\ntype: fact\nextra:\n  claude:\n    metadata:\n      type: fact\n      modified: " + modified + "\n---\nbody\n"
}

func writeStoreNote(t *testing.T, workDir, content string) {
	t.Helper()
	target := filepath.Join(workDir, filepath.FromSlash(layout.Note(archiveProject, "a.md")))
	require.NoError(t, os.MkdirAll(filepath.Dir(target), 0o750))
	require.NoError(t, os.WriteFile(target, []byte(content), 0o600))
}

func scanClients(t *testing.T, notes map[string]string) (CandidateReader, ScanResult) {
	t.Helper()
	when, err := time.Parse(time.RFC3339, datedCommit)
	require.NoError(t, err)
	reposDir := filepath.Join(t.TempDir(), "repos")
	for client, content := range notes {
		clientRepo := filepath.Join(reposDir, "clients", client+".git")
		gittest.InitBareRepo(t, clientRepo)
		gittest.CommitFiles(t, clientRepo, map[string]string{"projects/p/memory/a.md": content}, "seed", when)
	}
	scan, err := Scan(context.Background(), reposDir, synclist.DefaultServer(), newConverter())
	require.NoError(t, err)
	return CandidateReader{ReposDir: reposDir, Converter: newConverter()}, scan
}

func TestCandidateReaderCandidateDate(t *testing.T) {
	date := func(t *testing.T, own, stored string) string {
		t.Helper()
		reader, scan := scanClients(t, map[string]string{"c1": claudeNote(own, "new")})
		workDir := t.TempDir()
		if stored != "" {
			writeStoreNote(t, workDir, storeNote(stored))
		}
		got, err := reader.CandidateDate(context.Background(), scan.Clients[0], scan.Clients[0].Memory[0], workDir)
		require.NoError(t, err)
		return got.Format(time.RFC3339)
	}

	const unknown = "0001-01-01T00:00:00Z"

	t.Run("without a date the date is unknown", func(t *testing.T) {
		assert.Equal(t, unknown, date(t, "", ""))
	})

	t.Run("a date equal to the stored one did not move", func(t *testing.T) {
		assert.Equal(t, unknown, date(t, "2026-12-01T00:00:00Z", "2026-12-01T00:00:00Z"))
	})

	t.Run("an older truthful date is kept", func(t *testing.T) {
		assert.Equal(t, "2026-12-01T00:00:00Z", date(t, "2026-12-01T00:00:00Z", ""))
	})

	t.Run("a date newer than the stored one is kept", func(t *testing.T) {
		assert.Equal(t, "2026-12-10T00:00:00Z", date(t, "2026-12-10T00:00:00Z", "2026-12-01T00:00:00Z"))
	})

	t.Run("a date equal to the one of a stored note in the old shape did not move", func(t *testing.T) {
		reader, scan := scanClients(t, map[string]string{"c1": claudeNote("2026-12-01T00:00:00Z", "new")})
		workDir := t.TempDir()
		writeStoreNote(t, workDir, oldShapeNote("2026-12-01T00:00:00Z"))

		got, err := reader.CandidateDate(context.Background(), scan.Clients[0], scan.Clients[0].Memory[0], workDir)

		require.NoError(t, err)
		assert.True(t, got.IsZero())
	})

	t.Run("a date in the future gives the commit time", func(t *testing.T) {
		assert.Equal(t, datedCommit, date(t, "2027-01-01T00:00:00Z", ""))
	})
}

func TestWriteDates(t *testing.T) {
	at := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)

	t.Run("sets the date of each named note", func(t *testing.T) {
		workDir := t.TempDir()
		writeStoreNote(t, workDir, storeNote("2026-12-01T00:00:00Z"))

		require.NoError(t, WriteDates(CandidateReader{Converter: newConverter()}, workDir, map[string]time.Time{layout.Note(archiveProject, "a.md"): at}))

		content, err := os.ReadFile(filepath.Join(workDir, filepath.FromSlash(layout.Note(archiveProject, "a.md"))))
		require.NoError(t, err)
		assert.Equal(t, storeNote("2026-12-02T00:00:00.000Z"), string(content))
	})

	t.Run("leaves the date of a note in the old shape in one place only", func(t *testing.T) {
		workDir := t.TempDir()
		writeStoreNote(t, workDir, oldShapeNote("2026-12-01T00:00:00Z"))

		require.NoError(t, WriteDates(CandidateReader{Converter: newConverter()}, workDir, map[string]time.Time{layout.Note(archiveProject, "a.md"): at}))

		content, err := os.ReadFile(filepath.Join(workDir, filepath.FromSlash(layout.Note(archiveProject, "a.md"))))
		require.NoError(t, err)
		assert.Contains(t, string(content), "updated: 2026-12-02T00:00:00.000Z\n")
		assert.NotContains(t, string(content), "modified")
	})

	t.Run("a missing note errors", func(t *testing.T) {
		err := WriteDates(CandidateReader{Converter: newConverter()}, t.TempDir(), map[string]time.Time{layout.Note(archiveProject, "a.md"): at})

		require.ErrorIs(t, err, fs.ErrNotExist)
	})
}
