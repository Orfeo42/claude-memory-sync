package syncstatus

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"claude-memory-sync/internal/gitutil/gittest"
	"claude-memory-sync/internal/machines"
	"claude-memory-sync/internal/synclist"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var seedTime = time.Date(2026, 11, 20, 9, 30, 0, 0, time.UTC)

func seedClient(t *testing.T, reposDir, id string, files map[string]string) {
	t.Helper()
	repo := filepath.Join(reposDir, "clients", id+".git")
	gittest.InitBareRepo(t, repo)
	gittest.CommitFiles(t, repo, files, "seed", seedTime)
}

func TestMachines(t *testing.T) {
	rules := synclist.Rules{Include: []string{"global/skills", "projects/*/memory"}, Exclude: []string{"global/skills/.trash"}}

	t.Run("no clients directory gives an empty list", func(t *testing.T) {
		machines, err := Machines(t.Context(), t.TempDir(), rules)
		require.NoError(t, err)
		assert.Empty(t, machines)
	})

	t.Run("repo with lists", func(t *testing.T) {
		reposDir := t.TempDir()
		seedClient(t, reposDir, "alpha-pc", map[string]string{
			"sync.yaml":                  "conflict: remote\nroots:\n  claude:\n    path: ~/.claude\n    kind: claude\n    send:\n      include: [skills]\n      exclude: []\n    receive:\n      include: [rules]\n",
			"global/skills/a/SKILL.md":   "a",
			"projects/p1/memory/note.md": "n",
			"global/rules/x.md":          "x",
			"projects/p1/other/y.md":     "y",
		})

		machines, err := Machines(t.Context(), reposDir, rules)

		require.NoError(t, err)
		require.Len(t, machines, 1)
		got := machines[0]
		assert.Equal(t, "alpha-pc", got.ID)
		require.NotNil(t, got.LastPush)
		assert.True(t, got.LastPush.Equal(seedTime))
		assert.True(t, got.HasLists)
		require.NotNil(t, got.Lists)
		assert.Equal(t, "remote", got.Lists.Conflict)
		require.Len(t, got.Lists.Roots, 1)
		root := got.Lists.Roots[0]
		assert.Equal(t, "claude", root.Name)
		assert.Equal(t, "~/.claude", root.Path)
		assert.Equal(t, "claude", root.Kind)
		assert.Equal(t, []string{"skills"}, root.Send.Include)
		assert.Equal(t, []string{}, root.Send.Exclude)
		assert.Equal(t, []string{"rules"}, root.Receive.Include)
		assert.Equal(t, []string{}, root.Receive.Exclude)
		assert.Equal(t, 4, got.Sent)
		assert.Equal(t, 2, got.Unused)
		assert.Equal(t, []string{"global/rules/x.md", "projects/p1/other/y.md"}, got.UnusedSample)
	})

	t.Run("roots are returned sorted by name", func(t *testing.T) {
		reposDir := t.TempDir()
		seedClient(t, reposDir, "alpha-pc", map[string]string{
			"sync.yaml": "roots:\n  tool:\n    path: ~/.tool\n  claude:\n    path: ~/.claude\n    kind: claude\n",
		})

		machines, err := Machines(t.Context(), reposDir, rules)

		require.NoError(t, err)
		require.Len(t, machines, 1)
		require.NotNil(t, machines[0].Lists)
		require.Len(t, machines[0].Lists.Roots, 2)
		assert.Equal(t, "claude", machines[0].Lists.Roots[0].Name)
		assert.Equal(t, "tool", machines[0].Lists.Roots[1].Name)
		assert.Equal(t, "plain", machines[0].Lists.Roots[1].Kind)
		assert.Equal(t, "~/.tool", machines[0].Lists.Roots[1].Path)
	})

	t.Run("machine with no roots has an empty roots array", func(t *testing.T) {
		reposDir := t.TempDir()
		seedClient(t, reposDir, "alpha-pc", map[string]string{"sync.yaml": "roots: {}\n"})

		machines, err := Machines(t.Context(), reposDir, rules)

		require.NoError(t, err)
		require.Len(t, machines, 1)
		assert.True(t, machines[0].HasLists)
		require.NotNil(t, machines[0].Lists)
		assert.Equal(t, []Root{}, machines[0].Lists.Roots)
	})

	t.Run("files under roots are counted and unused when the server rules do not match", func(t *testing.T) {
		reposDir := t.TempDir()
		seedClient(t, reposDir, "alpha-pc", map[string]string{"roots/tool/x": "x", "global/skills/a.md": "a"})

		machines, err := Machines(t.Context(), reposDir, rules)

		require.NoError(t, err)
		require.Len(t, machines, 1)
		assert.Equal(t, 2, machines[0].Sent)
		assert.Equal(t, 1, machines[0].Unused)
		assert.Equal(t, []string{"roots/tool/x"}, machines[0].UnusedSample)
	})

	t.Run("repo without lists and unparseable lists", func(t *testing.T) {
		reposDir := t.TempDir()
		seedClient(t, reposDir, "beta-laptop", map[string]string{"global/skills/a.md": "a"})
		seedClient(t, reposDir, "gamma-pc", map[string]string{"sync.yaml": "conflict: sideways\n", "global/skills/a.md": "a"})

		machines, err := Machines(t.Context(), reposDir, rules)

		require.NoError(t, err)
		require.Len(t, machines, 2)
		for _, machine := range machines {
			assert.False(t, machine.HasLists)
			assert.Nil(t, machine.Lists)
			assert.Equal(t, 1, machine.Sent)
			assert.Equal(t, 0, machine.Unused)
			assert.Equal(t, []string{}, machine.UnusedSample)
		}
	})

	t.Run("files outside global and projects are not counted", func(t *testing.T) {
		reposDir := t.TempDir()
		seedClient(t, reposDir, "alpha-pc", map[string]string{"sync.yaml": "{}\n", "other/a.md": "a", "global/skills/a.md": "a"})

		machines, err := Machines(t.Context(), reposDir, rules)

		require.NoError(t, err)
		require.Len(t, machines, 1)
		assert.Equal(t, 1, machines[0].Sent)
	})

	t.Run("sample is capped at 20 and sorted", func(t *testing.T) {
		reposDir := t.TempDir()
		files := map[string]string{}
		for i := range 25 {
			files[fmt.Sprintf("global/rules/r%02d.md", i)] = "r"
		}
		seedClient(t, reposDir, "alpha-pc", files)

		machines, err := Machines(t.Context(), reposDir, rules)

		require.NoError(t, err)
		require.Len(t, machines, 1)
		assert.Equal(t, 25, machines[0].Unused)
		require.Len(t, machines[0].UnusedSample, 20)
		assert.Equal(t, "global/rules/r00.md", machines[0].UnusedSample[0])
		assert.Equal(t, "global/rules/r19.md", machines[0].UnusedSample[19])
	})

	t.Run("sorted by id and repo without main is skipped", func(t *testing.T) {
		reposDir := t.TempDir()
		seedClient(t, reposDir, "zeta-pc", map[string]string{"global/skills/a.md": "a"})
		seedClient(t, reposDir, "alpha-pc", map[string]string{"global/skills/a.md": "a"})
		gittest.InitBareRepo(t, filepath.Join(reposDir, "clients", "empty-pc.git"))

		machines, err := Machines(t.Context(), reposDir, rules)

		require.NoError(t, err)
		require.Len(t, machines, 2)
		assert.Equal(t, "alpha-pc", machines[0].ID)
		assert.Equal(t, "zeta-pc", machines[1].ID)
	})
}

func TestSourceMachines(t *testing.T) {
	rules := synclist.Rules{Include: []string{"global/skills"}, Exclude: []string{}}
	issuedAt := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)

	t.Run("repo only has no access", func(t *testing.T) {
		reposDir := t.TempDir()
		seedClient(t, reposDir, "alpha-pc", map[string]string{"global/skills/a.md": "a"})
		source := Source{ReposDir: reposDir, Registry: machines.Store{Path: filepath.Join(t.TempDir(), "machines.json")}}

		got, err := source.Machines(t.Context(), rules)

		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, "alpha-pc", got[0].ID)
		assert.NotNil(t, got[0].LastPush)
		assert.Nil(t, got[0].Access)
	})

	t.Run("registry only has no last push", func(t *testing.T) {
		store := machines.Store{Path: filepath.Join(t.TempDir(), "machines.json")}
		_, err := store.Issue(t.Context(), "beta-laptop", issuedAt)
		require.NoError(t, err)
		source := Source{ReposDir: t.TempDir(), Registry: store}

		got, err := source.Machines(t.Context(), rules)

		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, "beta-laptop", got[0].ID)
		assert.Nil(t, got[0].LastPush)
		assert.False(t, got[0].HasLists)
		assert.Equal(t, []string{}, got[0].UnusedSample)
		require.NotNil(t, got[0].Access)
		assert.True(t, got[0].Access.CreatedAt.Equal(issuedAt))
		assert.Nil(t, got[0].Access.RevokedAt)
	})

	t.Run("repo and registry are joined by name and sorted", func(t *testing.T) {
		reposDir := t.TempDir()
		seedClient(t, reposDir, "gamma-pc", map[string]string{"global/skills/a.md": "a"})
		seedClient(t, reposDir, "alpha-pc", map[string]string{"global/skills/a.md": "a"})
		store := machines.Store{Path: filepath.Join(t.TempDir(), "machines.json")}
		_, err := store.Issue(t.Context(), "gamma-pc", issuedAt)
		require.NoError(t, err)
		_, err = store.Issue(t.Context(), "beta-laptop", issuedAt)
		require.NoError(t, err)
		source := Source{ReposDir: reposDir, Registry: store}

		got, err := source.Machines(t.Context(), rules)

		require.NoError(t, err)
		require.Len(t, got, 3)
		assert.Equal(t, "alpha-pc", got[0].ID)
		assert.Nil(t, got[0].Access)
		assert.Equal(t, "beta-laptop", got[1].ID)
		assert.Nil(t, got[1].LastPush)
		assert.Equal(t, "gamma-pc", got[2].ID)
		assert.NotNil(t, got[2].LastPush)
		assert.NotNil(t, got[2].Access)
	})

	t.Run("revoked entry followed by a newer active one picks the active one", func(t *testing.T) {
		store := machines.Store{Path: filepath.Join(t.TempDir(), "machines.json")}
		first, err := store.Issue(t.Context(), "alpha-pc", issuedAt)
		require.NoError(t, err)
		require.NoError(t, store.Revoke(t.Context(), first.Machine.ID, issuedAt.Add(time.Hour)))
		second, err := store.Issue(t.Context(), "alpha-pc", issuedAt.Add(2*time.Hour))
		require.NoError(t, err)
		source := Source{ReposDir: t.TempDir(), Registry: store}

		got, err := source.Machines(t.Context(), rules)

		require.NoError(t, err)
		require.Len(t, got, 1)
		require.NotNil(t, got[0].Access)
		assert.Equal(t, second.Machine.ID, got[0].Access.ID)
		assert.Nil(t, got[0].Access.RevokedAt)
	})

	t.Run("only revoked entries picks the most recently created", func(t *testing.T) {
		store := machines.Store{Path: filepath.Join(t.TempDir(), "machines.json")}
		first, err := store.Issue(t.Context(), "alpha-pc", issuedAt)
		require.NoError(t, err)
		require.NoError(t, store.Revoke(t.Context(), first.Machine.ID, issuedAt.Add(time.Hour)))
		second, err := store.Issue(t.Context(), "alpha-pc", issuedAt.Add(2*time.Hour))
		require.NoError(t, err)
		require.NoError(t, store.Revoke(t.Context(), second.Machine.ID, issuedAt.Add(3*time.Hour)))
		source := Source{ReposDir: t.TempDir(), Registry: store}

		got, err := source.Machines(t.Context(), rules)

		require.NoError(t, err)
		require.Len(t, got, 1)
		require.NotNil(t, got[0].Access)
		assert.Equal(t, second.Machine.ID, got[0].Access.ID)
		assert.NotNil(t, got[0].Access.RevokedAt)
	})

	t.Run("rotated token shows the rotation date", func(t *testing.T) {
		store := machines.Store{Path: filepath.Join(t.TempDir(), "machines.json")}
		_, err := store.Issue(t.Context(), "alpha-pc", issuedAt)
		require.NoError(t, err)
		_, err = store.Issue(t.Context(), "alpha-pc", issuedAt.Add(time.Hour))
		require.NoError(t, err)
		source := Source{ReposDir: t.TempDir(), Registry: store}

		got, err := source.Machines(t.Context(), rules)

		require.NoError(t, err)
		require.Len(t, got, 1)
		require.NotNil(t, got[0].Access)
		require.NotNil(t, got[0].Access.RotatedAt)
		assert.True(t, got[0].Access.RotatedAt.Equal(issuedAt.Add(time.Hour)))
	})
}
