package intake

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/gitutil/gittest"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/synclist"
)

const (
	deletionsHeader = `{"version":1,"deleted":[`
	deletionsFooter = `]}`
)

func deletionRecord(path, at string) string {
	return `{"path":"` + path + `","at":"` + at + `"}`
}

func deletionsFile(records ...string) string {
	return deletionsHeader + strings.Join(records, ",") + deletionsFooter
}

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

		result, err := Scan(context.Background(), reposDir, synclist.DefaultServer(), newConverter())
		require.NoError(t, err)
		require.Len(t, result.Clients, 1)

		client := result.Clients[0]
		assert.Equal(t, "client-a", client.ID)
		assert.Equal(t, head, client.Head)
		assert.Empty(t, client.Marker)
		require.Len(t, client.Config, 1)
		assert.Equal(t, "global/CLAUDE.md", client.Config[0].Path)
		assert.Equal(t, layout.Instructions(), client.Config[0].StorePath)
		assert.False(t, client.Config[0].Deleted)
		assert.Positive(t, client.Config[0].Timestamp)
		require.Len(t, client.Memory, 1)
		assert.Equal(t, "proj1", client.Memory[0].Project)
		assert.Equal(t, "projects/proj1/memory/foo.md", client.Memory[0].Path)
		assert.Equal(t, layout.Note("proj1", "foo.md"), client.Memory[0].StorePath)
		assert.Equal(t, synclist.DefaultClient(), client.Client)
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

		result, err := Scan(context.Background(), reposDir, synclist.DefaultServer(), newConverter())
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

		result, err := Scan(context.Background(), reposDir, synclist.DefaultServer(), newConverter())
		require.NoError(t, err)
		require.Len(t, result.Clients, 1)

		client := result.Clients[0]
		assert.Equal(t, head, client.Marker)
		assert.Empty(t, client.Config)
		assert.Empty(t, client.Memory)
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

		result, err := Scan(context.Background(), reposDir, synclist.DefaultServer(), newConverter())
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

		result, err := Scan(context.Background(), reposDir, synclist.DefaultServer(), newConverter())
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
		result, err := Scan(context.Background(), reposDir, rules, newConverter())
		require.NoError(t, err)
		require.Len(t, result.Clients, 1)
		assert.Empty(t, result.Clients[0].Memory)
		assert.Equal(t, 1, result.Clients[0].Unmanaged)
		assert.False(t, result.Clients[0].Lists)
	})

	t.Run("roots path is a config candidate when the server rules match it", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		clientRepo := filepath.Join(reposDir, "clients", "alpha-pc.git")
		gittest.InitBareRepo(t, clientRepo)
		gittest.CommitFiles(t, clientRepo, map[string]string{"roots/tool/a.md": "a", "sync.yaml": claudeAndToolConfig}, "seed", time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC))
		rules := synclist.Rules{Include: []string{"roots/tool"}, Exclude: []string{}}

		result, err := Scan(context.Background(), reposDir, rules, newConverter())

		require.NoError(t, err)
		require.Len(t, result.Clients[0].Config, 1)
		assert.Equal(t, "roots/tool/a.md", result.Clients[0].Config[0].Path)
		assert.Equal(t, layout.PlainFile("tool", "a.md"), result.Clients[0].Config[0].StorePath)
		assert.Zero(t, result.Clients[0].Unmanaged)
	})

	t.Run("roots path without a matching server rule is unmanaged", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		clientRepo := filepath.Join(reposDir, "clients", "alpha-pc.git")
		gittest.InitBareRepo(t, clientRepo)
		gittest.CommitFiles(t, clientRepo, map[string]string{"roots/tool/a.md": "a", "sync.yaml": claudeAndToolConfig}, "seed", time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC))

		result, err := Scan(context.Background(), reposDir, synclist.DefaultServer(), newConverter())

		require.NoError(t, err)
		assert.Empty(t, result.Clients[0].Config)
		assert.Equal(t, 1, result.Clients[0].Unmanaged)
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

		result, err := Scan(context.Background(), reposDir, synclist.DefaultServer(), newConverter())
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

		result, err := Scan(context.Background(), reposDir, synclist.DefaultServer(), newConverter())
		require.NoError(t, err)
		require.Len(t, result.Clients, 1)
		assert.False(t, result.Clients[0].Lists)
		assert.Equal(t, synclist.DefaultClient(), result.Clients[0].Client)
	})

	t.Run("the client lists are carried on the client scan", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		clientRepo := filepath.Join(reposDir, "clients", "alpha-pc.git")
		gittest.InitBareRepo(t, clientRepo)
		gittest.CommitFiles(t, clientRepo, map[string]string{"sync.yaml": claudeAndToolConfig}, "seed", time.Now())

		result, err := Scan(context.Background(), reposDir, synclist.DefaultServer(), newConverter())

		require.NoError(t, err)
		require.Len(t, result.Clients, 1)
		assert.Contains(t, result.Clients[0].Client.Roots, "tool")
		assert.Contains(t, result.Clients[0].Client.Roots, "claude")
	})

	t.Run("plain root file gets a store path under the plain area", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		clientRepo := filepath.Join(reposDir, "clients", "alpha-pc.git")
		gittest.InitBareRepo(t, clientRepo)
		gittest.CommitFiles(t, clientRepo, map[string]string{"sync.yaml": claudeAndToolConfig, "roots/tool/sub/a.md": "a"}, "seed", time.Now())
		rules := synclist.Rules{Include: []string{"roots/tool"}, Exclude: []string{}}

		result, err := Scan(context.Background(), reposDir, rules, newConverter())

		require.NoError(t, err)
		require.Len(t, result.Clients[0].Config, 1)
		assert.Equal(t, layout.PlainFile("tool", "sub/a.md"), result.Clients[0].Config[0].StorePath)
	})

	t.Run("path matched by the rules but with no store place is unmanaged", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		clientRepo := filepath.Join(reposDir, "clients", "alpha-pc.git")
		gittest.InitBareRepo(t, clientRepo)
		gittest.CommitFiles(t, clientRepo, map[string]string{"sync.yaml": toolOnlyConfig, "global/CLAUDE.md": "x", "roots/tool/a.md": "a"}, "seed", time.Now())
		rules := synclist.Rules{Include: []string{"global", "roots"}, Exclude: []string{}}

		result, err := Scan(context.Background(), reposDir, rules, newConverter())

		require.NoError(t, err)
		require.Len(t, result.Clients[0].Config, 1)
		assert.Equal(t, "roots/tool/a.md", result.Clients[0].Config[0].Path)
		assert.Equal(t, 1, result.Clients[0].Unmanaged)
	})

	t.Run("recorded deletion with no store place is unmanaged", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		clientRepo := filepath.Join(reposDir, "clients", "alpha-pc.git")
		gittest.InitBareRepo(t, clientRepo)
		gittest.CommitFiles(t, clientRepo, map[string]string{
			"sync.yaml":      toolOnlyConfig,
			"deletions.json": deletionsFile(deletionRecord("global/rules/a.md", "2026-01-02T10:00:00Z")),
		}, "seed", time.Now())

		result, err := Scan(context.Background(), reposDir, synclist.DefaultServer(), newConverter())

		require.NoError(t, err)
		assert.Empty(t, result.Clients[0].Config)
		assert.Equal(t, 1, result.Clients[0].Unmanaged)
	})
}

func TestMachineConfigAreas(t *testing.T) {
	t.Run("lists the machine namespace areas", func(t *testing.T) {
		assert.Equal(t, []string{"global", "roots"}, MachineConfigAreas())
	})
}

func TestScanDeletions(t *testing.T) {
	seed := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	later := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	deletedAt := "2026-01-02T10:00:00Z"
	deletedUnix := time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC).Unix()
	toolRules := synclist.Rules{Include: []string{"global", "roots/tool"}, Exclude: []string{}}

	newClient := func(t *testing.T, files map[string]string) (string, string) {
		t.Helper()
		reposDir := filepath.Join(t.TempDir(), "repos")
		clientRepo := filepath.Join(reposDir, "clients", "alpha-pc.git")
		gittest.InitBareRepo(t, clientRepo)
		head := gittest.CommitFiles(t, clientRepo, files, "seed", seed)
		gittest.RunGit(t, "", nil, "-C", clientRepo, "update-ref", "refs/intake/last-processed", head)
		return reposDir, clientRepo
	}

	t.Run("config file removed without a record is not a candidate", func(t *testing.T) {
		reposDir, clientRepo := newClient(t, map[string]string{"global/CLAUDE.md": "v1"})
		gittest.RemoveFiles(t, clientRepo, []string{"global/CLAUDE.md"}, "remove", later)

		result, err := Scan(context.Background(), reposDir, synclist.DefaultServer(), newConverter())

		require.NoError(t, err)
		require.Len(t, result.Clients, 1)
		assert.Empty(t, result.Clients[0].Config)
		assert.Zero(t, result.Clients[0].Unmanaged)
	})

	t.Run("memory file removed without a record is not a candidate", func(t *testing.T) {
		reposDir, clientRepo := newClient(t, map[string]string{"projects/proj1/memory/a.md": "a"})
		gittest.RemoveFiles(t, clientRepo, []string{"projects/proj1/memory/a.md"}, "remove", later)

		result, err := Scan(context.Background(), reposDir, synclist.DefaultServer(), newConverter())

		require.NoError(t, err)
		assert.Empty(t, result.Clients[0].Memory)
		assert.Zero(t, result.Clients[0].Unmanaged)
	})

	t.Run("removed unmanaged config file is not counted", func(t *testing.T) {
		reposDir, clientRepo := newClient(t, map[string]string{"global/hooks/run.sh": "x"})
		gittest.RemoveFiles(t, clientRepo, []string{"global/hooks/run.sh"}, "remove", later)

		result, err := Scan(context.Background(), reposDir, synclist.DefaultServer(), newConverter())

		require.NoError(t, err)
		assert.Zero(t, result.Clients[0].Unmanaged)
	})

	t.Run("record for a managed global path is a deleted candidate with the record time", func(t *testing.T) {
		reposDir, clientRepo := newClient(t, map[string]string{"global/CLAUDE.md": "v1"})
		gittest.RemoveFiles(t, clientRepo, []string{"global/CLAUDE.md"}, "remove", later)
		gittest.CommitFiles(t, clientRepo, map[string]string{"deletions.json": deletionsFile(deletionRecord("global/CLAUDE.md", deletedAt))}, "record", later)

		result, err := Scan(context.Background(), reposDir, synclist.DefaultServer(), newConverter())

		require.NoError(t, err)
		assert.Equal(t, []ConfigCandidate{{Path: "global/CLAUDE.md", StorePath: layout.Instructions(), Timestamp: deletedUnix, Deleted: true}}, result.Clients[0].Config)
	})

	t.Run("record for a managed roots path is a deleted candidate", func(t *testing.T) {
		reposDir, clientRepo := newClient(t, map[string]string{"roots/tool/a.md": "a", "sync.yaml": claudeAndToolConfig})
		gittest.RemoveFiles(t, clientRepo, []string{"roots/tool/a.md"}, "remove", later)
		gittest.CommitFiles(t, clientRepo, map[string]string{"deletions.json": deletionsFile(deletionRecord("roots/tool/a.md", deletedAt))}, "record", later)

		result, err := Scan(context.Background(), reposDir, toolRules, newConverter())

		require.NoError(t, err)
		assert.Equal(t, []ConfigCandidate{{Path: "roots/tool/a.md", StorePath: layout.PlainFile("tool", "a.md"), Timestamp: deletedUnix, Deleted: true}}, result.Clients[0].Config)
	})

	t.Run("record for an unmanaged path is counted and ignored", func(t *testing.T) {
		reposDir, clientRepo := newClient(t, map[string]string{"global/CLAUDE.md": "v1"})
		gittest.CommitFiles(t, clientRepo, map[string]string{"deletions.json": deletionsFile(deletionRecord("roots/tool/a.md", deletedAt))}, "record", later)

		result, err := Scan(context.Background(), reposDir, synclist.DefaultServer(), newConverter())

		require.NoError(t, err)
		assert.Empty(t, result.Clients[0].Config)
		assert.Equal(t, 1, result.Clients[0].Unmanaged)
	})

	t.Run("record for a path outside the config areas is ignored", func(t *testing.T) {
		reposDir, clientRepo := newClient(t, map[string]string{"global/CLAUDE.md": "v1"})
		gittest.CommitFiles(t, clientRepo, map[string]string{"deletions.json": deletionsFile(deletionRecord("projects/proj1/memory/a.md", deletedAt))}, "record", later)

		result, err := Scan(context.Background(), reposDir, synclist.DefaultServer(), newConverter())

		require.NoError(t, err)
		assert.Empty(t, result.Clients[0].Config)
		assert.Empty(t, result.Clients[0].Memory)
		assert.Zero(t, result.Clients[0].Unmanaged)
	})

	t.Run("record for a path that still exists at head is ignored", func(t *testing.T) {
		reposDir, clientRepo := newClient(t, map[string]string{"global/CLAUDE.md": "v1"})
		gittest.CommitFiles(t, clientRepo, map[string]string{"deletions.json": deletionsFile(deletionRecord("global/CLAUDE.md", deletedAt))}, "record", later)

		result, err := Scan(context.Background(), reposDir, synclist.DefaultServer(), newConverter())

		require.NoError(t, err)
		assert.Empty(t, result.Clients[0].Config)
	})

	t.Run("record already present at the marker is not reported again", func(t *testing.T) {
		record := deletionRecord("global/CLAUDE.md", deletedAt)
		reposDir, clientRepo := newClient(t, map[string]string{"deletions.json": deletionsFile(record)})
		gittest.CommitFiles(t, clientRepo, map[string]string{"global/rules/x.md": "x"}, "other", later)

		result, err := Scan(context.Background(), reposDir, synclist.DefaultServer(), newConverter())

		require.NoError(t, err)
		require.Len(t, result.Clients[0].Config, 1)
		assert.Equal(t, "global/rules/x.md", result.Clients[0].Config[0].Path)
		assert.False(t, result.Clients[0].Config[0].Deleted)
	})

	t.Run("changed time on an existing record is reported", func(t *testing.T) {
		reposDir, clientRepo := newClient(t, map[string]string{"deletions.json": deletionsFile(deletionRecord("global/CLAUDE.md", "2026-01-01T09:00:00Z"))})
		gittest.CommitFiles(t, clientRepo, map[string]string{"deletions.json": deletionsFile(deletionRecord("global/CLAUDE.md", deletedAt))}, "again", later)

		result, err := Scan(context.Background(), reposDir, synclist.DefaultServer(), newConverter())

		require.NoError(t, err)
		assert.Equal(t, []ConfigCandidate{{Path: "global/CLAUDE.md", StorePath: layout.Instructions(), Timestamp: deletedUnix, Deleted: true}}, result.Clients[0].Config)
	})

	t.Run("first scan without marker reports all head records", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		clientRepo := filepath.Join(reposDir, "clients", "alpha-pc.git")
		gittest.InitBareRepo(t, clientRepo)
		gittest.CommitFiles(t, clientRepo, map[string]string{
			"deletions.json": deletionsFile(deletionRecord("global/rules/a.md", deletedAt), deletionRecord("global/rules/b.md", deletedAt)),
		}, "seed", seed)

		result, err := Scan(context.Background(), reposDir, synclist.DefaultServer(), newConverter())

		require.NoError(t, err)
		require.Len(t, result.Clients[0].Config, 2)
		assert.Equal(t, "global/rules/a.md", result.Clients[0].Config[0].Path)
		assert.Equal(t, "global/rules/b.md", result.Clients[0].Config[1].Path)
	})

	t.Run("marker equal to head reports no records", func(t *testing.T) {
		reposDir, _ := newClient(t, map[string]string{"deletions.json": deletionsFile(deletionRecord("global/rules/a.md", deletedAt))})

		result, err := Scan(context.Background(), reposDir, synclist.DefaultServer(), newConverter())

		require.NoError(t, err)
		assert.Empty(t, result.Clients[0].Config)
	})

	t.Run("unparseable head deletions file fails the scan", func(t *testing.T) {
		reposDir, clientRepo := newClient(t, map[string]string{"global/CLAUDE.md": "v1"})
		gittest.CommitFiles(t, clientRepo, map[string]string{"deletions.json": "not json"}, "broken", later)

		_, err := Scan(context.Background(), reposDir, synclist.DefaultServer(), newConverter())

		require.Error(t, err)
	})
}

func TestScanHeldAndTrailers(t *testing.T) {
	ctx := context.Background()

	t.Run("held path is scanned again when marker equals head", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		clientRepo := filepath.Join(reposDir, "clients", "client-a.git")
		gittest.InitBareRepo(t, clientRepo)
		head := gittest.CommitFiles(t, clientRepo, map[string]string{
			"projects/proj1/memory/foo.md": "foo",
			"projects/proj1/memory/bar.md": "bar",
		}, "seed", time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC))
		require.NoError(t, AdvanceMarker(ctx, reposDir, "client-a", head))
		require.NoError(t, WriteHeld(ctx, reposDir, "client-a", "", []HeldFile{{Path: "projects/proj1/memory/foo.md", Reason: "bad"}}))

		result, err := Scan(ctx, reposDir, synclist.DefaultServer(), newConverter())

		require.NoError(t, err)
		require.Len(t, result.Clients, 1)
		require.Len(t, result.Clients[0].Memory, 1)
		assert.Equal(t, "projects/proj1/memory/foo.md", result.Clients[0].Memory[0].Path)
		assert.Equal(t, layout.Note("proj1", "foo.md"), result.Clients[0].Memory[0].StorePath)
	})

	t.Run("held path already in the diff is not duplicated", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		clientRepo := filepath.Join(reposDir, "clients", "client-a.git")
		gittest.InitBareRepo(t, clientRepo)
		gittest.CommitFiles(t, clientRepo, map[string]string{
			"projects/proj1/memory/foo.md": "foo",
		}, "seed", time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC))
		require.NoError(t, WriteHeld(ctx, reposDir, "client-a", "", []HeldFile{{Path: "projects/proj1/memory/foo.md", Reason: "bad"}}))

		result, err := Scan(ctx, reposDir, synclist.DefaultServer(), newConverter())

		require.NoError(t, err)
		assert.Len(t, result.Clients[0].Memory, 1)
	})

	t.Run("held path missing at head is not a candidate", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		clientRepo := filepath.Join(reposDir, "clients", "client-a.git")
		gittest.InitBareRepo(t, clientRepo)
		head := gittest.CommitFiles(t, clientRepo, map[string]string{
			"global/CLAUDE.md": "v1",
		}, "seed", time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC))
		require.NoError(t, AdvanceMarker(ctx, reposDir, "client-a", head))
		require.NoError(t, WriteHeld(ctx, reposDir, "client-a", "", []HeldFile{{Path: "projects/proj1/memory/gone.md", Reason: "bad"}}))

		result, err := Scan(ctx, reposDir, synclist.DefaultServer(), newConverter())

		require.NoError(t, err)
		assert.Empty(t, result.Clients[0].Memory)
	})

	t.Run("trailers of the commits after the marker are collected sorted and unique", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		clientRepo := filepath.Join(reposDir, "clients", "client-a.git")
		gittest.InitBareRepo(t, clientRepo)
		first := gittest.CommitFiles(t, clientRepo, map[string]string{
			"global/CLAUDE.md": "v1",
		}, "seed\n\nRedacted: old.md", time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC))
		gittest.CommitFiles(t, clientRepo, map[string]string{
			"global/a.md": "a",
		}, "second\n\nRedacted: b.md\nRedacted: a.md\nCleaned: c.md", time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC))
		gittest.CommitFiles(t, clientRepo, map[string]string{
			"global/b.md": "b",
		}, "third\n\nRedacted: a.md", time.Date(2026, 1, 3, 12, 0, 0, 0, time.UTC))
		require.NoError(t, AdvanceMarker(ctx, reposDir, "client-a", first))

		result, err := Scan(ctx, reposDir, synclist.DefaultServer(), newConverter())

		require.NoError(t, err)
		assert.Equal(t, []string{"a.md", "b.md"}, result.Clients[0].Redacted)
		assert.Equal(t, []string{"c.md"}, result.Clients[0].Cleaned)
	})

	t.Run("no marker collects all history and marker at head collects none", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		clientRepo := filepath.Join(reposDir, "clients", "client-a.git")
		gittest.InitBareRepo(t, clientRepo)
		head := gittest.CommitFiles(t, clientRepo, map[string]string{
			"global/CLAUDE.md": "v1",
		}, "seed\n\nRedacted: old.md", time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC))

		result, err := Scan(ctx, reposDir, synclist.DefaultServer(), newConverter())
		require.NoError(t, err)
		assert.Equal(t, []string{"old.md"}, result.Clients[0].Redacted)
		assert.Equal(t, []string{}, result.Clients[0].Cleaned)

		require.NoError(t, AdvanceMarker(ctx, reposDir, "client-a", head))
		result, err = Scan(ctx, reposDir, synclist.DefaultServer(), newConverter())
		require.NoError(t, err)
		assert.Equal(t, []string{}, result.Clients[0].Redacted)
	})

	t.Run("held object is the held ref id and empty without a held list", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		clientRepo := filepath.Join(reposDir, "clients", "client-a.git")
		gittest.InitBareRepo(t, clientRepo)
		gittest.CommitFiles(t, clientRepo, map[string]string{
			"projects/proj1/memory/foo.md": "foo",
		}, "seed", time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC))

		result, err := Scan(ctx, reposDir, synclist.DefaultServer(), newConverter())
		require.NoError(t, err)
		assert.Empty(t, result.Clients[0].HeldObject)

		require.NoError(t, WriteHeld(ctx, reposDir, "client-a", "", []HeldFile{{Path: "projects/proj1/memory/foo.md", Reason: "bad"}}))
		result, err = Scan(ctx, reposDir, synclist.DefaultServer(), newConverter())
		require.NoError(t, err)
		object, err := gitRevParse(ctx, clientRepo, HeldRef)
		require.NoError(t, err)
		assert.Equal(t, object, result.Clients[0].HeldObject)
	})
}
