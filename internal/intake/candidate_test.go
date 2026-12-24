package intake

import (
	"context"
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

func TestDropArchived(t *testing.T) {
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

		got, err := DropArchived(context.Background(), CandidateReader{ReposDir: reposDir, Converter: newConverter()}, workDir, scan)

		require.NoError(t, err)
		require.Len(t, got.Clients, 1)
		paths := make([]string, 0, len(got.Clients[0].Memory))
		for _, cand := range got.Clients[0].Memory {
			paths = append(paths, cand.Path)
		}
		assert.ElementsMatch(t, []string{"projects/p/memory/changed.md", "projects/p/memory/fresh.md"}, paths)
	})

	t.Run("keeps config head and marker and does not mutate input", func(t *testing.T) {
		reposDir, workDir, scan := setup(t)
		archiveEntry(t, workDir, "archived.md", "same\n")

		got, err := DropArchived(context.Background(), CandidateReader{ReposDir: reposDir, Converter: newConverter()}, workDir, scan)

		require.NoError(t, err)
		assert.Equal(t, scan.Clients[0].Config, got.Clients[0].Config)
		assert.Equal(t, scan.Clients[0].Head, got.Clients[0].Head)
		assert.Equal(t, scan.Clients[0].Marker, got.Clients[0].Marker)
		assert.Equal(t, 3, scan.MemoryCount())
		assert.Equal(t, 2, got.MemoryCount())
	})

	t.Run("nothing archived keeps all candidates", func(t *testing.T) {
		reposDir, workDir, scan := setup(t)

		got, err := DropArchived(context.Background(), CandidateReader{ReposDir: reposDir, Converter: newConverter()}, workDir, scan)

		require.NoError(t, err)
		assert.Equal(t, 3, got.MemoryCount())
	})
}

func TestDropArchivedConverted(t *testing.T) {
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

		got, err := DropArchived(context.Background(), CandidateReader{ReposDir: reposDir, Converter: newConverter()}, workDir, scan)

		require.NoError(t, err)
		assert.Zero(t, got.MemoryCount())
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
