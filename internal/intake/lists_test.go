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
	"claude-memory-sync/internal/synclist"
)

type listsFixture struct {
	reposDir string
	workDir  string
	now      time.Time
}

func newListsFixture(t *testing.T) *listsFixture {
	t.Helper()
	base := t.TempDir()
	return &listsFixture{
		reposDir: filepath.Join(base, "repos"),
		workDir:  filepath.Join(base, "work"),
		now:      time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC),
	}
}

func (f *listsFixture) writeWork(t *testing.T, path, content string) {
	t.Helper()
	full := filepath.Join(f.workDir, filepath.FromSlash(path))
	require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o750))
	require.NoError(t, os.WriteFile(full, []byte(content), 0o600))
}

func (f *listsFixture) addClient(t *testing.T, id string, files map[string]string, when time.Time) {
	t.Helper()
	repo := filepath.Join(f.reposDir, "clients", id+".git")
	gittest.InitBareRepo(t, repo)
	gittest.CommitFiles(t, repo, files, "seed", when)
}

func (f *listsFixture) scan(ctx context.Context, t *testing.T) ScanResult {
	t.Helper()
	result, err := Scan(ctx, f.reposDir, synclist.DefaultServer())
	require.NoError(t, err)
	return result
}

func (f *listsFixture) writeLists(t *testing.T, rules synclist.Rules) {
	t.Helper()
	data, err := synclist.MarshalServer(rules)
	require.NoError(t, err)
	f.writeWork(t, synclist.FileName, string(data))
}

func TestApplyLists(t *testing.T) {
	ctx := context.Background()
	defaults := synclist.DefaultServer()
	noSkills := synclist.Rules{Include: defaults.Include, Exclude: append([]string{"global/skills"}, defaults.Exclude...)}

	t.Run("equal lists do nothing", func(t *testing.T) {
		f := newListsFixture(t)
		f.writeLists(t, defaults)
		f.writeWork(t, "global/hooks/run.sh", "x")

		result, err := ApplyLists(ctx, f.reposDir, f.workDir, defaults, ScanResult{}, f.now)

		require.NoError(t, err)
		assert.False(t, result.Changed)
		assert.Empty(t, result.Removed)
		assert.FileExists(t, filepath.Join(f.workDir, "global", "hooks", "run.sh"))
	})

	t.Run("first run removes unmanaged global files and writes the lists", func(t *testing.T) {
		f := newListsFixture(t)
		f.writeWork(t, "global/CLAUDE.md", "keep")
		f.writeWork(t, "global/skills/a/SKILL.md", "drop")
		f.writeWork(t, "projects/p/memory/skills.md", "untouched")
		f.writeWork(t, "topics/t.md", "untouched")

		result, err := ApplyLists(ctx, f.reposDir, f.workDir, noSkills, ScanResult{}, f.now)

		require.NoError(t, err)
		assert.True(t, result.Changed)
		assert.Equal(t, []string{"global/skills/a/SKILL.md"}, result.Removed)
		assert.Empty(t, result.Restored)
		assert.FileExists(t, filepath.Join(f.workDir, "global", "CLAUDE.md"))
		assert.NoDirExists(t, filepath.Join(f.workDir, "global", "skills"))
		assert.DirExists(t, filepath.Join(f.workDir, "global"))
		assert.FileExists(t, filepath.Join(f.workDir, "projects", "p", "memory", "skills.md"))
		assert.FileExists(t, filepath.Join(f.workDir, "topics", "t.md"))
		data, err := os.ReadFile(filepath.Join(f.workDir, synclist.FileName))
		require.NoError(t, err)
		written, err := synclist.ParseServer(data)
		require.NoError(t, err)
		assert.Equal(t, noSkills, written)
	})

	t.Run("a client without lists blocks the removal", func(t *testing.T) {
		f := newListsFixture(t)
		f.addClient(t, "alpha-pc", map[string]string{"global/CLAUDE.md": "x"}, f.now.Add(-24*time.Hour))
		f.addClient(t, "beta-laptop", map[string]string{"global/CLAUDE.md": "x", "sync.yaml": "conflict: local\n"}, f.now.Add(-24*time.Hour))
		f.writeWork(t, "global/skills/a/SKILL.md", "keep for now")

		result, err := ApplyLists(ctx, f.reposDir, f.workDir, noSkills, f.scan(ctx, t), f.now)

		require.NoError(t, err)
		assert.False(t, result.Changed)
		assert.Equal(t, []string{"alpha-pc"}, result.Waiting)
		assert.Empty(t, result.Removed)
		assert.FileExists(t, filepath.Join(f.workDir, "global", "skills", "a", "SKILL.md"))
		assert.NoFileExists(t, filepath.Join(f.workDir, synclist.FileName))
	})

	t.Run("a client older than 30 days does not block", func(t *testing.T) {
		f := newListsFixture(t)
		f.addClient(t, "alpha-pc", map[string]string{"global/CLAUDE.md": "x"}, f.now.Add(-40*24*time.Hour))
		f.writeWork(t, "global/skills/a/SKILL.md", "drop")

		result, err := ApplyLists(ctx, f.reposDir, f.workDir, noSkills, f.scan(ctx, t), f.now)

		require.NoError(t, err)
		assert.True(t, result.Changed)
		assert.Empty(t, result.Waiting)
		assert.Equal(t, []string{"global/skills/a/SKILL.md"}, result.Removed)
	})

	t.Run("a client without lists does not block when nothing is removed", func(t *testing.T) {
		f := newListsFixture(t)
		f.addClient(t, "alpha-pc", map[string]string{"global/CLAUDE.md": "x"}, f.now.Add(-24*time.Hour))
		f.writeLists(t, defaults)
		f.writeWork(t, "global/CLAUDE.md", "x")

		result, err := ApplyLists(ctx, f.reposDir, f.workDir, noSkills, f.scan(ctx, t), f.now)

		require.NoError(t, err)
		assert.True(t, result.Changed)
		assert.Empty(t, result.Waiting)
	})

	t.Run("re-including restores from the newest client", func(t *testing.T) {
		f := newListsFixture(t)
		f.addClient(t, "alpha-pc", map[string]string{"global/skills/a/SKILL.md": "older", "sync.yaml": "conflict: local\n"}, f.now.Add(-48*time.Hour))
		f.addClient(t, "beta-laptop", map[string]string{"global/skills/a/SKILL.md": "newer", "sync.yaml": "conflict: local\n"}, f.now.Add(-24*time.Hour))
		f.writeLists(t, noSkills)

		result, err := ApplyLists(ctx, f.reposDir, f.workDir, defaults, f.scan(ctx, t), f.now)

		require.NoError(t, err)
		assert.True(t, result.Changed)
		assert.Equal(t, []string{"global/skills/a/SKILL.md"}, result.Restored)
		content, err := os.ReadFile(filepath.Join(f.workDir, "global", "skills", "a", "SKILL.md"))
		require.NoError(t, err)
		assert.Equal(t, "newer", string(content))
	})

	t.Run("a path the previous lists matched is not restored", func(t *testing.T) {
		f := newListsFixture(t)
		f.addClient(t, "alpha-pc", map[string]string{
			"global/CLAUDE.md":         "deleted on purpose",
			"global/skills/a/SKILL.md": "returns",
			"sync.yaml":                "conflict: local\n",
		}, f.now.Add(-24*time.Hour))
		f.writeLists(t, noSkills)

		result, err := ApplyLists(ctx, f.reposDir, f.workDir, defaults, f.scan(ctx, t), f.now)

		require.NoError(t, err)
		assert.Equal(t, []string{"global/skills/a/SKILL.md"}, result.Restored)
		assert.NoFileExists(t, filepath.Join(f.workDir, "global", "CLAUDE.md"))
	})

	t.Run("an existing file is not overwritten on restore", func(t *testing.T) {
		f := newListsFixture(t)
		f.addClient(t, "alpha-pc", map[string]string{"global/skills/a/SKILL.md": "client", "sync.yaml": "conflict: local\n"}, f.now.Add(-24*time.Hour))
		f.writeLists(t, noSkills)
		f.writeWork(t, "global/skills/a/SKILL.md", "canonical")

		result, err := ApplyLists(ctx, f.reposDir, f.workDir, defaults, f.scan(ctx, t), f.now)

		require.NoError(t, err)
		assert.Empty(t, result.Restored)
		content, err := os.ReadFile(filepath.Join(f.workDir, "global", "skills", "a", "SKILL.md"))
		require.NoError(t, err)
		assert.Equal(t, "canonical", string(content))
	})

	t.Run("secret content is skipped on restore", func(t *testing.T) {
		f := newListsFixture(t)
		f.addClient(t, "alpha-pc", map[string]string{
			"global/skills/a/SKILL.md": "api_key: abcdefgh12345678",
			"global/skills/b/SKILL.md": "fine",
			"sync.yaml":                "conflict: local\n",
		}, f.now.Add(-24*time.Hour))
		f.writeLists(t, noSkills)

		result, err := ApplyLists(ctx, f.reposDir, f.workDir, defaults, f.scan(ctx, t), f.now)

		require.NoError(t, err)
		assert.Equal(t, []string{"global/skills/b/SKILL.md"}, result.Restored)
		assert.NoFileExists(t, filepath.Join(f.workDir, "global", "skills", "a", "SKILL.md"))
	})

	t.Run("newly excluded roots files are removed and empty directories cleaned", func(t *testing.T) {
		f := newListsFixture(t)
		withTool := synclist.Rules{Include: append([]string{"roots/tool"}, defaults.Include...), Exclude: defaults.Exclude}
		f.writeLists(t, withTool)
		f.writeWork(t, "roots/tool/sub/a.md", "drop")
		f.writeWork(t, "roots/tool/b.md", "drop too")

		result, err := ApplyLists(ctx, f.reposDir, f.workDir, defaults, ScanResult{}, f.now)

		require.NoError(t, err)
		assert.True(t, result.Changed)
		assert.Equal(t, []string{"roots/tool/b.md", "roots/tool/sub/a.md"}, result.Removed)
		assert.NoDirExists(t, filepath.Join(f.workDir, "roots", "tool"))
		assert.DirExists(t, filepath.Join(f.workDir, "roots"))
	})

	t.Run("newly included roots files are restored from the client", func(t *testing.T) {
		f := newListsFixture(t)
		withTool := synclist.Rules{Include: append([]string{"roots/tool"}, defaults.Include...), Exclude: defaults.Exclude}
		f.addClient(t, "alpha-pc", map[string]string{"roots/tool/a.md": "from client", "sync.yaml": "conflict: local\n"}, f.now.Add(-24*time.Hour))
		f.writeLists(t, defaults)
		scan, err := Scan(ctx, f.reposDir, withTool)
		require.NoError(t, err)

		result, err := ApplyLists(ctx, f.reposDir, f.workDir, withTool, scan, f.now)

		require.NoError(t, err)
		assert.Equal(t, []string{"roots/tool/a.md"}, result.Restored)
		content, err := os.ReadFile(filepath.Join(f.workDir, "roots", "tool", "a.md"))
		require.NoError(t, err)
		assert.Equal(t, "from client", string(content))
	})
}
