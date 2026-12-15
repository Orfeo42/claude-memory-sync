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
	"claude-memory-sync/internal/gitutil/gittest"
	"claude-memory-sync/internal/synclist"
)

func archiveEntry(t *testing.T, workDir, project, file, content string) {
	t.Helper()
	dir := filepath.Join(workDir, "projects", project, "memory")
	require.NoError(t, os.MkdirAll(dir, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(dir, file), []byte(content), 0o600))
	require.NoError(t, archive.Move(workDir, archive.Record{
		Project: project, File: file, Reason: archive.ReasonUnused, RunID: "r", At: time.Now(),
	}))
}

func TestReadCandidate(t *testing.T) {
	t.Run("returns exact bytes including trailing newline", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		clientRepo := filepath.Join(reposDir, "clients", "c1.git")
		gittest.InitBareRepo(t, clientRepo)
		head := gittest.CommitFiles(t, clientRepo, map[string]string{
			"projects/p/memory/a.md": "body\n\n",
		}, "seed", time.Now())

		got, err := ReadCandidate(context.Background(), reposDir,
			ClientScan{ID: "c1", Head: head}, MemoryCandidate{Project: "p", Path: "projects/p/memory/a.md"})

		require.NoError(t, err)
		assert.Equal(t, "body\n\n", string(got))
	})

	t.Run("missing path errors", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		clientRepo := filepath.Join(reposDir, "clients", "c1.git")
		gittest.InitBareRepo(t, clientRepo)
		head := gittest.CommitFiles(t, clientRepo, map[string]string{"global/CLAUDE.md": "x"}, "seed", time.Now())

		_, err := ReadCandidate(context.Background(), reposDir,
			ClientScan{ID: "c1", Head: head}, MemoryCandidate{Project: "p", Path: "projects/p/memory/a.md"})

		require.Error(t, err)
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
		scan, err := Scan(context.Background(), reposDir, synclist.DefaultServer())
		require.NoError(t, err)
		return reposDir, filepath.Join(base, "work"), scan
	}

	t.Run("drops archived identical candidate only", func(t *testing.T) {
		reposDir, workDir, scan := setup(t)
		archiveEntry(t, workDir, "p", "archived.md", "same\n")
		archiveEntry(t, workDir, "p", "changed.md", "old content\n")

		got, err := DropArchived(context.Background(), reposDir, workDir, scan)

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
		archiveEntry(t, workDir, "p", "archived.md", "same\n")

		got, err := DropArchived(context.Background(), reposDir, workDir, scan)

		require.NoError(t, err)
		assert.Equal(t, scan.Clients[0].Config, got.Clients[0].Config)
		assert.Equal(t, scan.Clients[0].Head, got.Clients[0].Head)
		assert.Equal(t, scan.Clients[0].Marker, got.Clients[0].Marker)
		assert.Equal(t, 3, scan.MemoryCount())
		assert.Equal(t, 2, got.MemoryCount())
	})

	t.Run("nothing archived keeps all candidates", func(t *testing.T) {
		reposDir, workDir, scan := setup(t)

		got, err := DropArchived(context.Background(), reposDir, workDir, scan)

		require.NoError(t, err)
		assert.Equal(t, 3, got.MemoryCount())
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
