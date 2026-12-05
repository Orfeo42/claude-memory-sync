package intake

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/gitutil/gittest"
)

func TestScan(t *testing.T) {
	t.Run("marker unset classifies config and memory candidates", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		clientRepo := filepath.Join(reposDir, "clients", "client-a.git")
		gittest.InitBareRepo(t, clientRepo)

		when := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
		head := gittest.CommitFiles(t, clientRepo, map[string]string{
			"global/CLAUDE.md":                "hello",
			"projects/proj1/memory/foo.md":    "foo content",
			"projects/proj1/memory/MEMORY.md": "index",
		}, "seed", when)

		result, err := Scan(context.Background(), reposDir)
		require.NoError(t, err)
		require.Len(t, result.Clients, 1)

		client := result.Clients[0]
		assert.Equal(t, "client-a", client.ID)
		assert.Equal(t, head, client.Head)
		assert.Empty(t, client.Marker)
		require.Len(t, client.Config, 1)
		assert.Equal(t, "global/CLAUDE.md", client.Config[0].Path)
		assert.False(t, client.Config[0].Deleted)
		assert.Positive(t, client.Config[0].Timestamp)
		require.Len(t, client.Memory, 1)
		assert.Equal(t, "proj1", client.Memory[0].Project)
		assert.Equal(t, "projects/proj1/memory/foo.md", client.Memory[0].Path)
	})

	t.Run("marker set filters diff to changes after marker", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		clientRepo := filepath.Join(reposDir, "clients", "client-b.git")
		gittest.InitBareRepo(t, clientRepo)

		firstHead := gittest.CommitFiles(t, clientRepo, map[string]string{
			"global/CLAUDE.md": "v1",
		}, "seed", time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC))
		gittest.RunGit(t, "", nil, "-C", clientRepo, "update-ref", "refs/intake/last-processed", firstHead)

		secondHead := gittest.CommitFiles(t, clientRepo, map[string]string{
			"projects/proj1/memory/bar.md": "bar content",
		}, "second", time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC))

		result, err := Scan(context.Background(), reposDir)
		require.NoError(t, err)
		require.Len(t, result.Clients, 1)

		client := result.Clients[0]
		assert.Equal(t, secondHead, client.Head)
		assert.Equal(t, firstHead, client.Marker)
		assert.Empty(t, client.Config)
		require.Len(t, client.Memory, 1)
		assert.Equal(t, "projects/proj1/memory/bar.md", client.Memory[0].Path)
	})

	t.Run("marker equals head returns empty candidates", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		clientRepo := filepath.Join(reposDir, "clients", "client-c.git")
		gittest.InitBareRepo(t, clientRepo)

		head := gittest.CommitFiles(t, clientRepo, map[string]string{
			"global/CLAUDE.md": "v1",
		}, "seed", time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC))
		gittest.RunGit(t, "", nil, "-C", clientRepo, "update-ref", "refs/intake/last-processed", head)

		result, err := Scan(context.Background(), reposDir)
		require.NoError(t, err)
		require.Len(t, result.Clients, 1)

		client := result.Clients[0]
		assert.Equal(t, head, client.Marker)
		assert.Empty(t, client.Config)
		assert.Empty(t, client.Memory)
	})

	t.Run("delete status marks deleted config candidate", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		clientRepo := filepath.Join(reposDir, "clients", "client-d.git")
		gittest.InitBareRepo(t, clientRepo)

		firstHead := gittest.CommitFiles(t, clientRepo, map[string]string{
			"global/CLAUDE.md": "v1",
		}, "seed", time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC))
		gittest.RunGit(t, "", nil, "-C", clientRepo, "update-ref", "refs/intake/last-processed", firstHead)

		gittest.RemoveFiles(t, clientRepo, []string{"global/CLAUDE.md"}, "remove", time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC))

		result, err := Scan(context.Background(), reposDir)
		require.NoError(t, err)
		require.Len(t, result.Clients, 1)

		client := result.Clients[0]
		require.Len(t, client.Config, 1)
		assert.True(t, client.Config[0].Deleted)
	})

	t.Run("renamed config file yields delete of old path and add of new path", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		clientRepo := filepath.Join(reposDir, "clients", "client-e.git")
		gittest.InitBareRepo(t, clientRepo)

		body := "line one\nline two\nline three\nline four\nline five\nline six\n"
		firstHead := gittest.CommitFiles(t, clientRepo, map[string]string{
			"global/rules/x.md": body,
		}, "seed", time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC))
		gittest.RunGit(t, "", nil, "-C", clientRepo, "update-ref", "refs/intake/last-processed", firstHead)

		gittest.RemoveFiles(t, clientRepo, []string{"global/rules/x.md"}, "remove", time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC))
		gittest.CommitFiles(t, clientRepo, map[string]string{
			"global/skills/x/SKILL.md": body + "line seven\n",
		}, "add", time.Date(2026, 1, 3, 12, 0, 0, 0, time.UTC))

		result, err := Scan(context.Background(), reposDir)
		require.NoError(t, err)
		require.Len(t, result.Clients, 1)

		deleted := map[string]bool{}
		for _, candidate := range result.Clients[0].Config {
			deleted[candidate.Path] = candidate.Deleted
		}
		assert.Equal(t, map[string]bool{
			"global/rules/x.md":        true,
			"global/skills/x/SKILL.md": false,
		}, deleted)
	})

	t.Run("renamed memory file yields only the new path", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		clientRepo := filepath.Join(reposDir, "clients", "client-f.git")
		gittest.InitBareRepo(t, clientRepo)

		body := "line one\nline two\nline three\nline four\nline five\nline six\n"
		firstHead := gittest.CommitFiles(t, clientRepo, map[string]string{
			"projects/proj1/memory/a.md": body,
		}, "seed", time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC))
		gittest.RunGit(t, "", nil, "-C", clientRepo, "update-ref", "refs/intake/last-processed", firstHead)

		gittest.RemoveFiles(t, clientRepo, []string{"projects/proj1/memory/a.md"}, "remove", time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC))
		gittest.CommitFiles(t, clientRepo, map[string]string{
			"projects/proj1/memory/b.md": body + "line seven\n",
		}, "add", time.Date(2026, 1, 3, 12, 0, 0, 0, time.UTC))

		result, err := Scan(context.Background(), reposDir)
		require.NoError(t, err)
		require.Len(t, result.Clients, 1)

		memory := result.Clients[0].Memory
		require.Len(t, memory, 1)
		assert.Equal(t, "projects/proj1/memory/b.md", memory[0].Path)
	})
}
