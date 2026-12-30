package intake

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/gitutil/gittest"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/synclist"
)

func TestMergeConfig(t *testing.T) {
	t.Run("newer candidate wins by timestamp", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		workDir := t.TempDir()

		repoA := filepath.Join(reposDir, "clients", "client-a.git")
		gittest.InitBareRepo(t, repoA)
		headA := gittest.CommitFiles(t, repoA, map[string]string{"global/rules/foo.md": "from a"}, "seed", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))

		repoB := filepath.Join(reposDir, "clients", "client-b.git")
		gittest.InitBareRepo(t, repoB)
		headB := gittest.CommitFiles(t, repoB, map[string]string{"global/rules/foo.md": "from b"}, "seed", time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC))

		scan := ScanResult{Clients: []ClientScan{
			{
				ID:     "client-a",
				Head:   headA,
				Client: synclist.DefaultClient(),
				Config: []ConfigCandidate{
					{Path: "global/rules/foo.md", StorePath: layout.Rule("foo.md"), Timestamp: 1000, Deleted: false},
				},
			},
			{
				ID:     "client-b",
				Head:   headB,
				Client: synclist.DefaultClient(),
				Config: []ConfigCandidate{
					{Path: "global/rules/foo.md", StorePath: layout.Rule("foo.md"), Timestamp: 2000, Deleted: false},
				},
			},
		}}

		result, err := MergeConfig(context.Background(), reposDir, workDir, scan, newConverter())
		require.NoError(t, err)
		assert.Equal(t, []string{layout.Rule("foo.md")}, result.Changed)
		assert.Empty(t, result.Skipped)

		content, err := os.ReadFile(filepath.Join(workDir, filepath.FromSlash(layout.Rule("foo.md"))))
		require.NoError(t, err)
		assert.Equal(t, "from b", string(content))
	})

	t.Run("plain root candidate lands under the plain store path", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		workDir := t.TempDir()
		repo := filepath.Join(reposDir, "clients", "alpha-pc.git")
		gittest.InitBareRepo(t, repo)
		head := gittest.CommitFiles(t, repo, map[string]string{"roots/tool/a.md": "tool note"}, "seed", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
		client, err := synclist.ParseClient([]byte(claudeAndToolConfig))
		require.NoError(t, err)
		scan := ScanResult{Clients: []ClientScan{{
			ID:     "alpha-pc",
			Head:   head,
			Client: client,
			Config: []ConfigCandidate{{Path: "roots/tool/a.md", StorePath: layout.PlainFile("tool", "a.md"), Timestamp: 1000}},
		}}}

		result, err := MergeConfig(context.Background(), reposDir, workDir, scan, newConverter())

		require.NoError(t, err)
		assert.Equal(t, []string{layout.PlainFile("tool", "a.md")}, result.Changed)
		content, err := os.ReadFile(filepath.Join(workDir, filepath.FromSlash(layout.PlainFile("tool", "a.md"))))
		require.NoError(t, err)
		assert.Equal(t, "tool note", string(content))
	})

	t.Run("a machine file is stored in neutral form", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		workDir := t.TempDir()
		repo := filepath.Join(reposDir, "clients", "alpha-pc.git")
		gittest.InitBareRepo(t, repo)
		head := gittest.CommitFiles(t, repo, map[string]string{
			"projects/alpha-project/memory/a.md": "---\nname: a\nmetadata:\n  type: fact\n---\nbody\n",
		}, "seed", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
		scan := ScanResult{Clients: []ClientScan{{
			ID:     "alpha-pc",
			Head:   head,
			Client: synclist.DefaultClient(),
			Config: []ConfigCandidate{{Path: "projects/alpha-project/memory/a.md", StorePath: layout.Note("alpha-project", "a.md"), Timestamp: 1000}},
		}}}

		_, err := MergeConfig(context.Background(), reposDir, workDir, scan, newConverter())

		require.NoError(t, err)
		content, err := os.ReadFile(filepath.Join(workDir, filepath.FromSlash(layout.Note("alpha-project", "a.md"))))
		require.NoError(t, err)
		assert.Equal(t, "---\nname: a\ntype: fact\n---\nbody\n", string(content))
	})

	t.Run("unconvertible content is skipped while other winners apply", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		workDir := t.TempDir()
		repoA := filepath.Join(reposDir, "clients", "alpha-pc.git")
		gittest.InitBareRepo(t, repoA)
		headA := gittest.CommitFiles(t, repoA, map[string]string{"global/rules/fine.md": "fine"}, "seed", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
		repoB := filepath.Join(reposDir, "clients", "beta-laptop.git")
		gittest.InitBareRepo(t, repoB)
		headB := gittest.CommitFiles(t, repoB, map[string]string{"global/rules/broken.md": "broken"}, "seed", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
		toolOnly, err := synclist.ParseClient([]byte(toolOnlyConfig))
		require.NoError(t, err)
		scan := ScanResult{Clients: []ClientScan{
			{
				ID:     "alpha-pc",
				Head:   headA,
				Client: synclist.DefaultClient(),
				Config: []ConfigCandidate{{Path: "global/rules/fine.md", StorePath: layout.Rule("fine.md"), Timestamp: 1000}},
			},
			{
				ID:     "beta-laptop",
				Head:   headB,
				Client: toolOnly,
				Config: []ConfigCandidate{{Path: "global/rules/broken.md", StorePath: layout.Rule("broken.md"), Timestamp: 1000}},
			},
		}}

		result, err := MergeConfig(context.Background(), reposDir, workDir, scan, newConverter())

		require.NoError(t, err)
		assert.Equal(t, []string{layout.Rule("fine.md")}, result.Changed)
		assert.Equal(t, []MergeSkip{{Path: "global/rules/broken.md", Reason: "unconvertible"}}, result.Skipped)
		assert.NoFileExists(t, filepath.Join(workDir, filepath.FromSlash(layout.Rule("broken.md"))))
	})

	t.Run("trailing newlines are preserved byte for byte", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		workDir := t.TempDir()

		repoA := filepath.Join(reposDir, "clients", "client-a.git")
		gittest.InitBareRepo(t, repoA)
		headA := gittest.CommitFiles(t, repoA, map[string]string{
			"global/rules/one.md": "line\n",
			"global/rules/two.md": "line\n\n",
		}, "seed", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))

		scan := ScanResult{Clients: []ClientScan{
			{
				ID:     "client-a",
				Head:   headA,
				Client: synclist.DefaultClient(),
				Config: []ConfigCandidate{
					{Path: "global/rules/one.md", StorePath: layout.Rule("one.md"), Timestamp: 1000},
					{Path: "global/rules/two.md", StorePath: layout.Rule("two.md"), Timestamp: 1000},
				},
			},
		}}

		result, err := MergeConfig(context.Background(), reposDir, workDir, scan, newConverter())
		require.NoError(t, err)
		assert.Equal(t, []string{layout.Rule("one.md"), layout.Rule("two.md")}, result.Changed)

		one, err := os.ReadFile(filepath.Join(workDir, filepath.FromSlash(layout.Rule("one.md"))))
		require.NoError(t, err)
		assert.Equal(t, "line\n", string(one))

		two, err := os.ReadFile(filepath.Join(workDir, filepath.FromSlash(layout.Rule("two.md"))))
		require.NoError(t, err)
		assert.Equal(t, "line\n\n", string(two))
	})

	t.Run("deleted winner removes existing file", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		workDir := t.TempDir()

		destPath := filepath.Join(workDir, filepath.FromSlash(layout.Rule("bar.md")))
		require.NoError(t, os.MkdirAll(filepath.Dir(destPath), 0o750))
		require.NoError(t, os.WriteFile(destPath, []byte("existing"), 0o600))

		scan := ScanResult{Clients: []ClientScan{
			{
				ID:     "client-a",
				Head:   "deadbeef",
				Client: synclist.DefaultClient(),
				Config: []ConfigCandidate{
					{Path: "global/rules/bar.md", StorePath: layout.Rule("bar.md"), Timestamp: 1000, Deleted: true},
				},
			},
		}}

		result, err := MergeConfig(context.Background(), reposDir, workDir, scan, newConverter())
		require.NoError(t, err)
		assert.Equal(t, []string{layout.Rule("bar.md")}, result.Changed)
		assert.Empty(t, result.Skipped)

		_, statErr := os.Stat(destPath)
		assert.True(t, os.IsNotExist(statErr))
	})

	t.Run("secret content is skipped", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		workDir := t.TempDir()

		repoA := filepath.Join(reposDir, "clients", "client-a.git")
		gittest.InitBareRepo(t, repoA)
		headA := gittest.CommitFiles(t, repoA, map[string]string{
			"global/rules/secret.md": "token: abcdefghijklmnop1234",
		}, "seed", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))

		scan := ScanResult{Clients: []ClientScan{
			{
				ID:     "client-a",
				Head:   headA,
				Client: synclist.DefaultClient(),
				Config: []ConfigCandidate{
					{Path: "global/rules/secret.md", StorePath: layout.Rule("secret.md"), Timestamp: 1000, Deleted: false},
				},
			},
		}}

		result, err := MergeConfig(context.Background(), reposDir, workDir, scan, newConverter())
		require.NoError(t, err)
		assert.Empty(t, result.Changed)
		require.Len(t, result.Skipped, 1)
		assert.Equal(t, "global/rules/secret.md", result.Skipped[0].Path)
		assert.Equal(t, "secret", result.Skipped[0].Reason)

		_, statErr := os.Stat(filepath.Join(workDir, filepath.FromSlash(layout.Rule("secret.md"))))
		assert.True(t, os.IsNotExist(statErr))
	})

	t.Run("recorded deletion from scan removes the file when it is the newest candidate", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		workDir := t.TempDir()

		clientRepo := filepath.Join(reposDir, "clients", "alpha-pc.git")
		gittest.InitBareRepo(t, clientRepo)
		gittest.CommitFiles(t, clientRepo, map[string]string{
			"deletions.json": `{"version":1,"deleted":[{"path":"global/rules/x.md","at":"2026-01-02T00:00:00Z"}]}`,
		}, "record", time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC))

		destPath := filepath.Join(workDir, filepath.FromSlash(layout.Rule("x.md")))
		require.NoError(t, os.MkdirAll(filepath.Dir(destPath), 0o750))
		require.NoError(t, os.WriteFile(destPath, []byte("existing"), 0o600))

		scan, err := Scan(context.Background(), reposDir, synclist.DefaultServer(), newConverter())
		require.NoError(t, err)

		result, err := MergeConfig(context.Background(), reposDir, workDir, scan, newConverter())
		require.NoError(t, err)
		assert.Equal(t, []string{layout.Rule("x.md")}, result.Changed)

		_, statErr := os.Stat(destPath)
		assert.True(t, os.IsNotExist(statErr))
	})

	t.Run("recorded deletion from scan loses to a newer change from another client", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		workDir := t.TempDir()

		deleter := filepath.Join(reposDir, "clients", "alpha-pc.git")
		gittest.InitBareRepo(t, deleter)
		gittest.CommitFiles(t, deleter, map[string]string{
			"deletions.json": `{"version":1,"deleted":[{"path":"global/rules/x.md","at":"2026-01-02T00:00:00Z"}]}`,
		}, "record", time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC))

		editor := filepath.Join(reposDir, "clients", "beta-laptop.git")
		gittest.InitBareRepo(t, editor)
		gittest.CommitFiles(t, editor, map[string]string{"global/rules/x.md": "newer"}, "edit", time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC))

		scan, err := Scan(context.Background(), reposDir, synclist.DefaultServer(), newConverter())
		require.NoError(t, err)

		_, err = MergeConfig(context.Background(), reposDir, workDir, scan, newConverter())
		require.NoError(t, err)

		content, err := os.ReadFile(filepath.Join(workDir, filepath.FromSlash(layout.Rule("x.md"))))
		require.NoError(t, err)
		assert.Equal(t, "newer", string(content))
	})

	t.Run("a hidden character is removed from a config file", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		workDir := t.TempDir()

		repoA := filepath.Join(reposDir, "clients", "client-a.git")
		gittest.InitBareRepo(t, repoA)
		headA := gittest.CommitFiles(t, repoA, map[string]string{
			"global/rules/foo.md": "a\uFE00b",
		}, "seed", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))

		scan := ScanResult{Clients: []ClientScan{
			{
				ID:     "client-a",
				Head:   headA,
				Client: synclist.DefaultClient(),
				Config: []ConfigCandidate{
					{Path: "global/rules/foo.md", StorePath: layout.Rule("foo.md"), Timestamp: 1000, Deleted: false},
				},
			},
		}}

		result, err := MergeConfig(context.Background(), reposDir, workDir, scan, newConverter())
		require.NoError(t, err)
		assert.Equal(t, []string{layout.Rule("foo.md")}, result.Changed)
		assert.Empty(t, result.Skipped)
		content, err := os.ReadFile(filepath.Join(workDir, filepath.FromSlash(layout.Rule("foo.md"))))
		require.NoError(t, err)
		assert.Equal(t, "ab", string(content))
	})

	t.Run("a secret split by a hidden character is skipped", func(t *testing.T) {
		reposDir := filepath.Join(t.TempDir(), "repos")
		workDir := t.TempDir()

		repoA := filepath.Join(reposDir, "clients", "client-a.git")
		gittest.InitBareRepo(t, repoA)
		headA := gittest.CommitFiles(t, repoA, map[string]string{
			"global/rules/foo.md": "tok\u200Ben: abcdefghijklmnop1234",
		}, "seed", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))

		scan := ScanResult{Clients: []ClientScan{
			{
				ID:     "client-a",
				Head:   headA,
				Client: synclist.DefaultClient(),
				Config: []ConfigCandidate{
					{Path: "global/rules/foo.md", StorePath: layout.Rule("foo.md"), Timestamp: 1000, Deleted: false},
				},
			},
		}}

		result, err := MergeConfig(context.Background(), reposDir, workDir, scan, newConverter())
		require.NoError(t, err)
		assert.Empty(t, result.Changed)
		require.Len(t, result.Skipped, 1)
		assert.Equal(t, "secret", result.Skipped[0].Reason)
		assert.NoFileExists(t, filepath.Join(workDir, filepath.FromSlash(layout.Rule("foo.md"))))
	})
}
