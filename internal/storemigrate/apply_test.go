package storemigrate_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/dream"
	"claude-memory-sync/internal/gitutil/gittest"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/storemigrate"
	"claude-memory-sync/internal/workrepo"
)

func expectedNewPaths() []string {
	paths := []string{
		layout.Instructions(),
		layout.Rule("go.md"),
		layout.Rule("plain.md"),
		layout.Skill("deploy"),
		layout.SkillFile("deploy", "helper.sh"),
		layout.Agent("reviewer.md"),
		layout.Note("alpha-project", "note-a.md"),
		layout.Note("alpha-project", "note-b.md"),
		layout.Note("beta-project", "note-c.md"),
		layout.Topic("alpha-topic"),
		layout.TopicsIndex(),
		layout.ArchivedNote("alpha-project", "old.md"),
		layout.PlainFile("scripts", "run.sh"),
		layout.ListsFile(),
		"global/commands/x.md",
	}
	slices.Sort(paths)
	return paths
}

func TestApply(t *testing.T) {
	ctx := context.Background()

	t.Run("migrates the tree in one commit", func(t *testing.T) {
		store := seedLegacyStore(t)
		result, err := storemigrate.Apply(ctx, store.opts)
		require.NoError(t, err)

		head := gitOutput(t, store.canonical, "rev-parse", "refs/heads/main")
		require.True(t, result.Migrated)
		require.Equal(t, head, result.Commit)
		require.Equal(t, migrationTrees, result.Moved)
		require.Equal(t, []string{"projects/alpha-project/memory/MEMORY.md", "projects/beta-project/memory/MEMORY.md"}, result.Dropped)
		require.Equal(t, []string{"global/commands/x.md"}, result.Unplaced)
		require.Equal(t, expectedNewPaths(), treePaths(t, store.canonical, head))
		require.Equal(t, store.head, gitOutput(t, store.canonical, "rev-parse", head+"^"))
		require.Equal(t, "2", gitOutput(t, store.canonical, "rev-list", "--count", head))
		require.Equal(t, store.head, gitOutput(t, store.canonical, "rev-parse", "refs/migrations/store-layout/pre-main"))
		require.Contains(t, blob(t, store.canonical, head, layout.Topic("alpha-topic")), "[["+layout.Note("alpha-project", "note-a.md")+"]]")
		require.Contains(t, blob(t, store.canonical, head, layout.Note("alpha-project", "note-a.md")), "\ntype: feedback\n")
		require.Equal(t, "command\n", blob(t, store.canonical, head, "global/commands/x.md"))
	})

	t.Run("work tree matches the new head", func(t *testing.T) {
		store := seedLegacyStore(t)
		result, err := storemigrate.Apply(ctx, store.opts)
		require.NoError(t, err)

		workHead, err := workrepo.Head(ctx, store.opts.WorkDir)
		require.NoError(t, err)
		require.Equal(t, result.Commit, workHead)
		require.Empty(t, gitOutput(t, store.opts.WorkDir, "status", "--porcelain"))
		require.NoDirExists(t, filepath.Join(store.opts.WorkDir, "projects"))
		require.NoDirExists(t, filepath.Join(store.opts.WorkDir, "topics"))
		require.FileExists(t, filepath.Join(store.opts.WorkDir, "global", "commands", "x.md"))
	})

	t.Run("second run does nothing", func(t *testing.T) {
		store := seedLegacyStore(t)
		first, err := storemigrate.Apply(ctx, store.opts)
		require.NoError(t, err)

		second, err := storemigrate.Apply(ctx, store.opts)
		require.NoError(t, err)
		require.False(t, second.Migrated)
		require.Equal(t, first.Commit, gitOutput(t, store.canonical, "rev-parse", "refs/heads/main"))
	})

	t.Run("dry run writes nothing", func(t *testing.T) {
		store := seedLegacyStore(t)
		store.opts.DryRun = true
		result, err := storemigrate.Apply(ctx, store.opts)
		require.NoError(t, err)

		require.False(t, result.Migrated)
		require.Empty(t, result.Commit)
		require.Equal(t, migrationTrees, result.Moved)
		require.Equal(t, []string{"global/commands/x.md"}, result.Unplaced)
		require.Equal(t, store.head, gitOutput(t, store.canonical, "rev-parse", "refs/heads/main"))
		require.Empty(t, gitOutput(t, store.canonical, "for-each-ref", "refs/migrations"))
		require.NoDirExists(t, store.opts.WorkDir)
	})

	t.Run("store without commits does nothing", func(t *testing.T) {
		store := seedLegacyStore(t)
		emptyRepos := t.TempDir()
		gittest.InitBareRepo(t, filepath.Join(emptyRepos, "canonical.git"))
		store.opts.ReposDir = emptyRepos

		result, err := storemigrate.Apply(ctx, store.opts)
		require.NoError(t, err)
		require.Equal(t, storemigrate.Result{}, result)
	})

	t.Run("dirty work tree is refused", func(t *testing.T) {
		store := seedLegacyStore(t)
		require.NoError(t, workrepo.EnsureWork(ctx, store.opts.ReposDir, store.opts.WorkDir))
		require.NoError(t, os.WriteFile(filepath.Join(store.opts.WorkDir, "stray.txt"), []byte("x"), 0o600))

		_, err := storemigrate.Apply(ctx, store.opts)
		require.ErrorIs(t, err, storemigrate.ErrDirtyWorkTree)
		require.Equal(t, store.head, gitOutput(t, store.canonical, "rev-parse", "refs/heads/main"))
	})

	t.Run("work tree with an ignored leftover file is refused", func(t *testing.T) {
		store := seedLegacyStore(t)
		require.NoError(t, workrepo.EnsureWork(ctx, store.opts.ReposDir, store.opts.WorkDir))
		require.NoError(t, os.WriteFile(filepath.Join(store.opts.WorkDir, ".git", "info", "exclude"), []byte("stray.txt\n"), 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(store.opts.WorkDir, "stray.txt"), []byte("x"), 0o600))

		_, err := storemigrate.Apply(ctx, store.opts)

		require.ErrorIs(t, err, storemigrate.ErrDirtyWorkTree)
		require.Equal(t, store.head, gitOutput(t, store.canonical, "rev-parse", "refs/heads/main"))
	})

	t.Run("round trip mismatch leaves everything untouched", func(t *testing.T) {
		store := seedLegacyStore(t)
		store.opts.Converter = shiftedConverter()

		_, err := storemigrate.Apply(ctx, store.opts)
		require.ErrorIs(t, err, storemigrate.ErrRoundTripMismatch)
		require.Equal(t, store.head, gitOutput(t, store.canonical, "rev-parse", "refs/heads/main"))
		require.Empty(t, gitOutput(t, store.canonical, "for-each-ref", "refs/migrations"))
		require.NoDirExists(t, store.opts.WorkDir)
	})

	t.Run("migrated store with a work clone ahead of origin is left alone", func(t *testing.T) {
		store := seedLegacyStore(t)
		migrated, err := storemigrate.Apply(ctx, store.opts)
		require.NoError(t, err)
		unpushed := commitUnpushed(t, store.opts.WorkDir)

		result, err := storemigrate.Apply(ctx, store.opts)
		require.NoError(t, err)
		require.False(t, result.Migrated)
		require.Equal(t, migrated.Commit, gitOutput(t, store.canonical, "rev-parse", "refs/heads/main"))
		require.Equal(t, unpushed, gitOutput(t, store.opts.WorkDir, "rev-parse", "HEAD"))
	})

	t.Run("legacy store with a work clone ahead of origin is refused", func(t *testing.T) {
		store := seedLegacyStore(t)
		require.NoError(t, workrepo.EnsureWork(ctx, store.opts.ReposDir, store.opts.WorkDir))
		unpushed := commitUnpushed(t, store.opts.WorkDir)

		_, err := storemigrate.Apply(ctx, store.opts)
		require.ErrorIs(t, err, storemigrate.ErrUnpushedWork)
		require.Equal(t, store.head, gitOutput(t, store.canonical, "rev-parse", "refs/heads/main"))
		require.Empty(t, gitOutput(t, store.canonical, "for-each-ref", "refs/migrations"))
		require.Equal(t, unpushed, gitOutput(t, store.opts.WorkDir, "rev-parse", "HEAD"))
	})
}

func commitUnpushed(t *testing.T, workDir string) string {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(workDir, "unpushed.txt"), []byte("x"), 0o600))
	gittest.RunGit(t, workDir, nil, "add", "-A")
	gittest.RunGit(t, workDir, nil, "commit", "-m", "unpushed")
	return gitOutput(t, workDir, "rev-parse", "HEAD")
}

func TestApplyMarkers(t *testing.T) {
	ctx := context.Background()

	t.Run("markers follow the migration", func(t *testing.T) {
		store := seedLegacyStore(t)
		behind := store.head
		ahead := gittest.CommitFiles(t, store.canonical, map[string]string{"projects/alpha-project/memory/note-b.md": updatedNoteB}, "change note", seedTime)
		require.NoError(t, dream.AdvanceMarker(ctx, store.opts.ReposDir, behind))
		require.NoError(t, dream.AdvanceRulesMarker(ctx, store.opts.ReposDir, ahead))

		result, err := storemigrate.Apply(ctx, store.opts)
		require.NoError(t, err)
		require.Equal(t, []string{"refs/dream/last-processed", "refs/dream/rules-processed"}, result.Markers)

		behindMarker, err := dream.Marker(ctx, store.opts.ReposDir)
		require.NoError(t, err)
		changed, err := workrepo.ChangedPaths(ctx, store.canonical, behindMarker, result.Commit)
		require.NoError(t, err)
		require.Equal(t, []string{layout.Note("alpha-project", "note-b.md")}, changed)

		rulesMarker, err := dream.RulesMarker(ctx, store.opts.ReposDir)
		require.NoError(t, err)
		require.Equal(t, result.Commit, rulesMarker)
		changed, err = workrepo.ChangedPaths(ctx, store.canonical, rulesMarker, result.Commit)
		require.NoError(t, err)
		require.Empty(t, changed)
	})

	t.Run("markers can be diffed in an existing work clone after fetching them", func(t *testing.T) {
		store := seedLegacyStore(t)
		behind := store.head
		ahead := gittest.CommitFiles(t, store.canonical, map[string]string{"projects/alpha-project/memory/note-b.md": updatedNoteB}, "change note", seedTime)
		require.NoError(t, dream.AdvanceMarker(ctx, store.opts.ReposDir, behind))
		require.NoError(t, dream.AdvanceRulesMarker(ctx, store.opts.ReposDir, ahead))
		freshWork := filepath.Join(t.TempDir(), "fresh")
		require.NoError(t, workrepo.EnsureWork(ctx, store.opts.ReposDir, freshWork))
		result, err := storemigrate.Apply(ctx, store.opts)
		require.NoError(t, err)

		require.NoError(t, workrepo.EnsureWork(ctx, store.opts.ReposDir, freshWork))
		behindMarker, err := dream.Marker(ctx, store.opts.ReposDir)
		require.NoError(t, err)
		_, err = workrepo.ChangedPaths(ctx, freshWork, behindMarker, result.Commit)
		require.Error(t, err)
		require.NoError(t, workrepo.FetchRefs(ctx, freshWork, dream.MarkerRefs()))
		changed, err := workrepo.ChangedPaths(ctx, freshWork, behindMarker, result.Commit)
		require.NoError(t, err)
		require.Equal(t, []string{layout.Note("alpha-project", "note-b.md")}, changed)

		rulesMarker, err := dream.RulesMarker(ctx, store.opts.ReposDir)
		require.NoError(t, err)
		changed, err = workrepo.ChangedPaths(ctx, freshWork, rulesMarker, result.Commit)
		require.NoError(t, err)
		require.Empty(t, changed)
	})
}

func TestRevert(t *testing.T) {
	ctx := context.Background()

	t.Run("restores head tree and markers", func(t *testing.T) {
		store := seedLegacyStore(t)
		require.NoError(t, dream.AdvanceMarker(ctx, store.opts.ReposDir, store.head))
		_, err := storemigrate.Apply(ctx, store.opts)
		require.NoError(t, err)

		require.NoError(t, storemigrate.Revert(ctx, store.opts))

		require.Equal(t, store.head, gitOutput(t, store.canonical, "rev-parse", "refs/heads/main"))
		workHead, err := workrepo.Head(ctx, store.opts.WorkDir)
		require.NoError(t, err)
		require.Equal(t, store.head, workHead)
		require.FileExists(t, filepath.Join(store.opts.WorkDir, "projects", "alpha-project", "memory", "MEMORY.md"))
		marker, err := dream.Marker(ctx, store.opts.ReposDir)
		require.NoError(t, err)
		require.Equal(t, store.head, marker)
		require.Empty(t, gitOutput(t, store.canonical, "for-each-ref", "refs/migrations"))
	})

	t.Run("refused after a later commit", func(t *testing.T) {
		store := seedLegacyStore(t)
		_, err := storemigrate.Apply(ctx, store.opts)
		require.NoError(t, err)
		later := gittest.CommitFiles(t, store.canonical, map[string]string{"later.txt": "x"}, "later", seedTime)

		err = storemigrate.Revert(ctx, store.opts)
		require.ErrorIs(t, err, storemigrate.ErrLaterCommits)
		require.Equal(t, later, gitOutput(t, store.canonical, "rev-parse", "refs/heads/main"))
	})

	t.Run("refused without a migration", func(t *testing.T) {
		store := seedLegacyStore(t)
		err := storemigrate.Revert(ctx, store.opts)
		require.ErrorIs(t, err, storemigrate.ErrNotMigrated)
	})
}

func TestResultNormalize(t *testing.T) {
	t.Run("nil lists become empty lists", func(t *testing.T) {
		normalized := storemigrate.Result{}.Normalize()
		require.NotNil(t, normalized.Dropped)
		require.NotNil(t, normalized.Unplaced)
		require.NotNil(t, normalized.Markers)
	})

	t.Run("filled lists are kept", func(t *testing.T) {
		normalized := storemigrate.Result{Dropped: []string{"a"}}.Normalize()
		require.Equal(t, []string{"a"}, normalized.Dropped)
	})
}
