package footprint_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/footprint"
	"claude-memory-sync/internal/layout"
)

func write(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, rel)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
}

func TestBuild(t *testing.T) {
	now := time.Date(2026, 11, 21, 10, 0, 0, 0, time.UTC)

	t.Run("missing work dir returns not found", func(t *testing.T) {
		_, err := footprint.Build(filepath.Join(t.TempDir(), "nope"), now)
		require.ErrorIs(t, err, domain.ErrNotFound)
	})

	t.Run("empty work dir yields zero report with empty slices", func(t *testing.T) {
		got, err := footprint.Build(t.TempDir(), now)
		require.NoError(t, err)
		assert.Equal(t, now, got.GeneratedAt)
		assert.NotNil(t, got.Projects)
		assert.Empty(t, got.Projects)
		assert.NotNil(t, got.Global.ScopedRules)
		assert.NotNil(t, got.Global.UnconditionalRules)
		assert.Equal(t, 0, got.Global.Skills)
		assert.Equal(t, 0, got.Global.InstructionsBytes)
	})

	t.Run("notes bytes sum the note files", func(t *testing.T) {
		root := t.TempDir()
		write(t, root, layout.Note("alpha-project", "one.md"), "12345")
		write(t, root, layout.Note("alpha-project", "two.md"), "123")
		got, err := footprint.Build(root, now)
		require.NoError(t, err)
		require.Len(t, got.Projects, 1)
		assert.Equal(t, int64(8), got.Projects[0].NotesBytes)
		assert.Equal(t, 2, got.Projects[0].Entries)
	})

	t.Run("entries exclude non markdown and subdirectories", func(t *testing.T) {
		root := t.TempDir()
		write(t, root, layout.Note("alpha-project", "one.md"), "1")
		write(t, root, layout.Note("alpha-project", "notes.txt"), "3")
		write(t, root, layout.Note("alpha-project", "sub/three.md"), "4")
		got, err := footprint.Build(root, now)
		require.NoError(t, err)
		assert.Equal(t, 1, got.Projects[0].Entries)
		assert.Equal(t, int64(1), got.Projects[0].NotesBytes)
	})

	t.Run("projects without notes dir are skipped", func(t *testing.T) {
		root := t.TempDir()
		write(t, root, layout.ProjectDir("alpha-nonotes")+"/other.md", "x")
		write(t, root, layout.Note("alpha-empty", "one.md"), "x")
		got, err := footprint.Build(root, now)
		require.NoError(t, err)
		require.Len(t, got.Projects, 1)
		assert.Equal(t, "alpha-empty", got.Projects[0].Key)
		assert.Equal(t, 1, got.Projects[0].Entries)
	})

	t.Run("projects sorted by notes bytes desc then key asc", func(t *testing.T) {
		root := t.TempDir()
		write(t, root, layout.Note("alpha-b", "n.md"), "12")
		write(t, root, layout.Note("alpha-a", "n.md"), "12")
		write(t, root, layout.Note("alpha-c", "n.md"), "12345")
		got, err := footprint.Build(root, now)
		require.NoError(t, err)
		require.Len(t, got.Projects, 3)
		assert.Equal(t, "alpha-c", got.Projects[0].Key)
		assert.Equal(t, "alpha-a", got.Projects[1].Key)
		assert.Equal(t, "alpha-b", got.Projects[2].Key)
	})

	t.Run("rules split into scoped and unconditional", func(t *testing.T) {
		root := t.TempDir()
		write(t, root, layout.Instructions(), "12345")
		scoped := "---\napplies_to:\n  - src/**\n---\nbody\n"
		write(t, root, layout.Rule("z-scoped.md"), scoped)
		write(t, root, layout.Rule("a-scoped.md"), scoped)
		write(t, root, layout.Rule("body-only.md"), "---\nname: x\n---\napplies_to: in body\n")
		write(t, root, layout.Rule("no-paths.md"), "---\ndescription: d\n---\nbody\n")
		write(t, root, layout.Rule("plain.md"), "plain")
		write(t, root, layout.Rule("unclosed.md"), "---\napplies_to: x\n")
		write(t, root, layout.Rule("ignored.txt"), "x")
		got, err := footprint.Build(root, now)
		require.NoError(t, err)
		assert.Equal(t, 5, got.Global.InstructionsBytes)
		scopedPaths := make([]string, 0, len(got.Global.ScopedRules))
		for _, entry := range got.Global.ScopedRules {
			scopedPaths = append(scopedPaths, entry.Path)
		}
		assert.ElementsMatch(t, []string{layout.Rule("a-scoped.md"), layout.Rule("z-scoped.md")}, scopedPaths)
		assert.Equal(t, 2*len(scoped), got.Global.RulesScopedBytes)
		unconditionalPaths := make([]string, 0, len(got.Global.UnconditionalRules))
		for _, entry := range got.Global.UnconditionalRules {
			unconditionalPaths = append(unconditionalPaths, entry.Path)
		}
		assert.ElementsMatch(t, []string{layout.Rule("body-only.md"), layout.Rule("no-paths.md"), layout.Rule("plain.md"), layout.Rule("unclosed.md")}, unconditionalPaths)
		assert.Equal(t, len("---\nname: x\n---\napplies_to: in body\n")+len("---\ndescription: d\n---\nbody\n")+len("plain")+len("---\napplies_to: x\n"), got.Global.RulesUnconditionalBytes)
	})

	t.Run("lists the rules of each group by bytes then path", func(t *testing.T) {
		root := t.TempDir()
		named := "---\nname: Alpha naming\napplies_to:\n  - src/**\n---\nbody\n"
		write(t, root, layout.Rule("scoped.md"), named)
		write(t, root, layout.Rule("b-small.md"), "12")
		write(t, root, layout.Rule("a-small.md"), "12")
		write(t, root, layout.Rule("large.md"), "12345")

		got, err := footprint.Build(root, now)

		require.NoError(t, err)
		assert.Equal(t, []footprint.RuleEntry{{Path: layout.Rule("scoped.md"), Name: "Alpha naming", Bytes: len(named), AppliesTo: []string{"src/**"}}}, got.Global.ScopedRules)
		assert.Equal(t, []footprint.RuleEntry{
			{Path: layout.Rule("large.md"), Name: "large", Bytes: 5},
			{Path: layout.Rule("a-small.md"), Name: "a-small", Bytes: 2},
			{Path: layout.Rule("b-small.md"), Name: "b-small", Bytes: 2},
		}, got.Global.UnconditionalRules)
		assert.Equal(t, len(named), got.Global.RulesScopedBytes)
		assert.Equal(t, 5+2+2, got.Global.RulesUnconditionalBytes)
	})

	t.Run("no rules gives empty rule lists", func(t *testing.T) {
		got, err := footprint.Build(t.TempDir(), now)

		require.NoError(t, err)
		assert.Equal(t, []footprint.RuleEntry{}, got.Global.ScopedRules)
		assert.Equal(t, []footprint.RuleEntry{}, got.Global.UnconditionalRules)
	})

	t.Run("skills count ignores dirs without a skill file", func(t *testing.T) {
		root := t.TempDir()
		write(t, root, layout.Skill("one"), "x")
		write(t, root, layout.Skill("two"), "x")
		write(t, root, layout.SkillFile("three", "readme.md"), "x")
		write(t, root, layout.SkillsDir()+"/file.md", "x")
		got, err := footprint.Build(root, now)
		require.NoError(t, err)
		assert.Equal(t, 2, got.Global.Skills)
	})

	t.Run("symlinks are skipped", func(t *testing.T) {
		root := t.TempDir()
		outside := t.TempDir()
		write(t, outside, "secret.md", "outside content")
		write(t, outside, layout.SkillFileName(), "x")
		require.NoError(t, os.MkdirAll(filepath.Join(root, layout.InstructionsDir()), 0o755))
		require.NoError(t, os.MkdirAll(filepath.Join(root, layout.RulesDir()), 0o755))
		require.NoError(t, os.MkdirAll(filepath.Join(root, layout.SkillsDir()), 0o755))
		require.NoError(t, os.MkdirAll(filepath.Join(root, layout.NotesDir("alpha-p")), 0o755))
		require.NoError(t, os.Symlink(filepath.Join(outside, "secret.md"), filepath.Join(root, layout.Rule("link.md"))))
		require.NoError(t, os.Symlink(filepath.Join(outside, "secret.md"), filepath.Join(root, layout.Instructions())))
		require.NoError(t, os.Symlink(outside, filepath.Join(root, layout.SkillDir("linked"))))
		require.NoError(t, os.Symlink(filepath.Join(outside, "secret.md"), filepath.Join(root, layout.Note("alpha-p", "linked.md"))))
		require.NoError(t, os.Symlink(outside, filepath.Join(root, layout.ProjectDir("alpha-linked"))))
		got, err := footprint.Build(root, now)
		require.NoError(t, err)
		assert.Empty(t, got.Global.UnconditionalRules)
		assert.Empty(t, got.Global.ScopedRules)
		assert.Equal(t, 0, got.Global.InstructionsBytes)
		assert.Equal(t, 0, got.Global.Skills)
		require.Len(t, got.Projects, 1)
		assert.Equal(t, int64(0), got.Projects[0].NotesBytes)
	})
}
