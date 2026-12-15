package intake

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/gitutil/gittest"
	"claude-memory-sync/internal/synclist"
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

		result, err := Scan(context.Background(), reposDir, synclist.DefaultServer())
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

		result, err := Scan(context.Background(), reposDir, synclist.DefaultServer())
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

		result, err := Scan(context.Background(), reposDir, synclist.DefaultServer())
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

		result, err := Scan(context.Background(), reposDir, synclist.DefaultServer())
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

		result, err := Scan(context.Background(), reposDir, synclist.DefaultServer())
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

		result, err := Scan(context.Background(), reposDir, synclist.DefaultServer())
		require.NoError(t, err)
		require.Len(t, result.Clients, 1)

		memory := result.Clients[0].Memory
		require.Len(t, memory, 1)
		assert.Equal(t, "projects/proj1/memory/b.md", memory[0].Path)
	})

	t.Run("unmanaged paths are dropped and counted", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		clientRepo := filepath.Join(reposDir, "clients", "alpha-pc.git")
		gittest.InitBareRepo(t, clientRepo)
		gittest.CommitFiles(t, clientRepo, map[string]string{
			"global/CLAUDE.md":             "keep",
			"global/hooks/run.sh":          "drop",
			"global/skills/.trash/x.md":    "drop",
			"projects/proj1/memory/foo.md": "keep",
			"sync.yaml":                    "conflict: local\n",
			"usage.json":                   "{}",
		}, "seed", time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC))

		result, err := Scan(context.Background(), reposDir, synclist.DefaultServer())
		require.NoError(t, err)
		require.Len(t, result.Clients, 1)

		client := result.Clients[0]
		require.Len(t, client.Config, 1)
		assert.Equal(t, "global/CLAUDE.md", client.Config[0].Path)
		require.Len(t, client.Memory, 1)
		assert.Equal(t, 2, client.Unmanaged)
		assert.True(t, client.Lists)
	})

	t.Run("memory path outside the server lists is dropped", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		clientRepo := filepath.Join(reposDir, "clients", "alpha-pc.git")
		gittest.InitBareRepo(t, clientRepo)
		gittest.CommitFiles(t, clientRepo, map[string]string{
			"projects/proj1/memory/foo.md": "foo",
		}, "seed", time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC))

		rules := synclist.Rules{Include: []string{"global"}}
		result, err := Scan(context.Background(), reposDir, rules)
		require.NoError(t, err)
		require.Len(t, result.Clients, 1)
		assert.Empty(t, result.Clients[0].Memory)
		assert.Equal(t, 1, result.Clients[0].Unmanaged)
		assert.False(t, result.Clients[0].Lists)
	})

	t.Run("stopped sending is not a deletion", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		withLists := filepath.Join(reposDir, "clients", "alpha-pc.git")
		stillSends := filepath.Join(reposDir, "clients", "beta-laptop.git")
		noLists := filepath.Join(reposDir, "clients", "gamma-box.git")
		sendsRules := "send:\n  include: [rules]\n  exclude: []\n"
		stopsRules := "send:\n  include: [CLAUDE.md]\n  exclude: []\n"
		for _, repo := range []string{withLists, stillSends, noLists} {
			gittest.InitBareRepo(t, repo)
		}
		seed := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
		gone := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
		for repo, lists := range map[string]string{withLists: stopsRules, stillSends: sendsRules, noLists: ""} {
			files := map[string]string{"global/rules/x.md": "x"}
			head := gittest.CommitFiles(t, repo, files, "seed", seed)
			gittest.RunGit(t, "", nil, "-C", repo, "update-ref", "refs/intake/last-processed", head)
			if lists != "" {
				gittest.CommitFiles(t, repo, map[string]string{"sync.yaml": lists}, "lists", seed)
			}
			gittest.RemoveFiles(t, repo, []string{"global/rules/x.md"}, "remove", gone)
		}

		result, err := Scan(context.Background(), reposDir, synclist.DefaultServer())
		require.NoError(t, err)
		require.Len(t, result.Clients, 3)

		byID := map[string]ClientScan{}
		for _, client := range result.Clients {
			byID[client.ID] = client
		}
		assert.Empty(t, byID["alpha-pc"].Config)
		require.Len(t, byID["beta-laptop"].Config, 1)
		assert.True(t, byID["beta-laptop"].Config[0].Deleted)
		require.Len(t, byID["gamma-box"].Config, 1)
		assert.True(t, byID["gamma-box"].Config[0].Deleted)
	})

	t.Run("lists and head time are filled when marker equals head", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		clientRepo := filepath.Join(reposDir, "clients", "alpha-pc.git")
		gittest.InitBareRepo(t, clientRepo)
		when := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
		head := gittest.CommitFiles(t, clientRepo, map[string]string{
			"sync.yaml":        "conflict: remote\n",
			"global/CLAUDE.md": "v1",
		}, "seed", when)
		gittest.RunGit(t, "", nil, "-C", clientRepo, "update-ref", "refs/intake/last-processed", head)

		result, err := Scan(context.Background(), reposDir, synclist.DefaultServer())
		require.NoError(t, err)
		require.Len(t, result.Clients, 1)
		assert.True(t, result.Clients[0].Lists)
		assert.Equal(t, when.Unix(), result.Clients[0].HeadTime)
	})

	t.Run("unparseable client lists count as no lists", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		clientRepo := filepath.Join(reposDir, "clients", "alpha-pc.git")
		gittest.InitBareRepo(t, clientRepo)
		gittest.CommitFiles(t, clientRepo, map[string]string{"sync.yaml": "conflict: sideways\n"}, "seed", time.Now())

		result, err := Scan(context.Background(), reposDir, synclist.DefaultServer())
		require.NoError(t, err)
		require.Len(t, result.Clients, 1)
		assert.False(t, result.Clients[0].Lists)
	})
}
