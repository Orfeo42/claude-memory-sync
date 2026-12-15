package corpus

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/gitutil/gittest"
	"claude-memory-sync/internal/intake"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/machinelayout"
	"claude-memory-sync/internal/machinestore"
	"claude-memory-sync/internal/synclist"
	"claude-memory-sync/internal/tooladapter/supported"
)

func TestWriteContext(t *testing.T) {
	t.Run("renders entries, and candidates from contributing clients", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		workDir := t.TempDir()

		memoryDir := filepath.Join(workDir, filepath.FromSlash(layout.NotesDir("proj1")))
		require.NoError(t, os.MkdirAll(memoryDir, 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(memoryDir, "existing.md"), []byte(validEntry), 0o600))

		clientRepo := filepath.Join(reposDir, "clients", "client-a.git")
		gittest.InitBareRepo(t, clientRepo)
		head := gittest.CommitFiles(t, clientRepo, map[string]string{
			machinelayout.Note("proj1", "candidate.md"): "candidate content",
		}, "seed", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))

		scan := intake.ScanResult{Clients: []intake.ClientScan{
			{
				ID:     "client-a",
				Head:   head,
				Client: synclist.DefaultClient(),
				Memory: []intake.MemoryCandidate{
					{Project: "proj1", Path: machinelayout.Note("proj1", "candidate.md"), StorePath: layout.Note("proj1", "candidate.md")},
				},
			},
		}}

		var buf bytes.Buffer
		err := WriteContext(context.Background(), &buf, intake.CandidateReader{ReposDir: reposDir, Converter: machinestore.New(supported.Registry())}, workDir, "proj1", scan)
		require.NoError(t, err)

		output := buf.String()
		assert.True(t, strings.HasPrefix(output, "ENTRIES:\n"))
		assert.NotContains(t, output, "INDEX:")
		assert.NotContains(t, output, "# Memory index")
		assert.Contains(t, output, "--- existing.md ---")
		assert.Contains(t, output, "CANDIDATES (from machine client-a):")
		assert.Contains(t, output, "--- candidate.md ---")
		assert.Contains(t, output, "candidate content")
	})
}
