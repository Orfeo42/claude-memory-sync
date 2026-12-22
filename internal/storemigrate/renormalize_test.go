package storemigrate_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/gitutil/gittest"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/storemigrate"
)

const (
	oldShapeNote = "---\nname: n\ndescription: d\nextra:\n  claude:\n    metadata:\n      node_type: memory\n      type: feedback\n      originSessionId: abc\n---\nbody\n"
	normalNote   = "---\nname: m\ndescription: d\ntype: feedback\n---\nbody\n"
	plainContent = "---\nname: p\nextra:\n  claude:\n    metadata:\n      type: feedback\n---\nplain\n"
)

func seedNewStore(t *testing.T, files map[string]string) seeded {
	t.Helper()
	reposDir := t.TempDir()
	canonical := filepath.Join(reposDir, "canonical.git")
	gittest.InitBareRepo(t, canonical)
	head := gittest.CommitFiles(t, canonical, files, "seed", seedTime)
	return seeded{
		opts: storemigrate.Options{
			ReposDir:  reposDir,
			WorkDir:   filepath.Join(t.TempDir(), "work"),
			LockPath:  filepath.Join(reposDir, "canonical.lock"),
			Converter: newConverter(),
		},
		canonical: canonical,
		head:      head,
	}
}

func TestRenormalize(t *testing.T) {
	ctx := context.Background()
	oldPath := layout.Note("alpha-project", "old.md")
	normalPath := layout.Note("alpha-project", "normal.md")
	archivePath := layout.ArchivedNote("alpha-project", "gone.md")
	plainPath := layout.PlainFile("scripts", "old.md")
	files := map[string]string{
		oldPath:     oldShapeNote,
		normalPath:  normalNote,
		archivePath: oldShapeNote,
		plainPath:   plainContent,
	}

	t.Run("adds the top-level type and keeps the extra block", func(t *testing.T) {
		store := seedNewStore(t, files)
		result, err := storemigrate.Renormalize(ctx, store.opts)
		require.NoError(t, err)

		head := gitOutput(t, store.canonical, "rev-parse", "refs/heads/main")
		require.Equal(t, head, result.Commit)
		require.Equal(t, []string{oldPath}, result.Rewritten)
		require.Empty(t, result.Unstable)
		require.Equal(t, store.head, gitOutput(t, store.canonical, "rev-parse", head+"^"))
		require.Equal(t, "store: renormalize through tool adapters", gitOutput(t, store.canonical, "log", "-1", "--format=%s", head))
		rewritten := blob(t, store.canonical, head, oldPath)
		require.Contains(t, rewritten, "\ntype: feedback\n")
		require.Contains(t, rewritten, "originSessionId: abc")
		require.Contains(t, rewritten, "extra:")
	})

	t.Run("leaves normal, archived and plain files untouched", func(t *testing.T) {
		store := seedNewStore(t, files)
		_, err := storemigrate.Renormalize(ctx, store.opts)
		require.NoError(t, err)

		head := gitOutput(t, store.canonical, "rev-parse", "refs/heads/main")
		require.Equal(t, normalNote, blob(t, store.canonical, head, normalPath))
		require.Equal(t, oldShapeNote, blob(t, store.canonical, head, archivePath))
		require.Equal(t, plainContent, blob(t, store.canonical, head, plainPath))
	})

	t.Run("second run rewrites nothing", func(t *testing.T) {
		store := seedNewStore(t, files)
		first, err := storemigrate.Renormalize(ctx, store.opts)
		require.NoError(t, err)

		second, err := storemigrate.Renormalize(ctx, store.opts)
		require.NoError(t, err)
		require.Empty(t, second.Commit)
		require.Empty(t, second.Rewritten)
		require.Empty(t, second.Unstable)
		require.Equal(t, first.Commit, gitOutput(t, store.canonical, "rev-parse", "refs/heads/main"))
	})

	t.Run("does nothing for a store that still needs the layout migration", func(t *testing.T) {
		store := seedLegacyStore(t)
		result, err := storemigrate.Renormalize(ctx, store.opts)
		require.NoError(t, err)
		require.Empty(t, result.Commit)
		require.Empty(t, result.Rewritten)
		require.Equal(t, store.head, gitOutput(t, store.canonical, "rev-parse", "refs/heads/main"))
	})

	t.Run("reports an entry whose conversion is not a fixpoint and leaves it", func(t *testing.T) {
		store := seedNewStore(t, files)
		store.opts.Converter = shiftedConverter()
		result, err := storemigrate.Renormalize(ctx, store.opts)
		require.NoError(t, err)

		require.Empty(t, result.Commit)
		require.Empty(t, result.Rewritten)
		require.Contains(t, result.Unstable, oldPath)
		require.Equal(t, store.head, gitOutput(t, store.canonical, "rev-parse", "refs/heads/main"))
	})

	t.Run("reports an entry that would lose a tool section and leaves it", func(t *testing.T) {
		codexPath := layout.Note("alpha-project", "codex.md")
		codexNote := "---\nname: c\ndescription: d\nextra:\n  codex:\n    foo: bar\n  claude:\n    metadata:\n      type: feedback\n---\nbody\n"
		store := seedNewStore(t, map[string]string{codexPath: codexNote})
		result, err := storemigrate.Renormalize(ctx, store.opts)
		require.NoError(t, err)

		require.Empty(t, result.Commit)
		require.Empty(t, result.Rewritten)
		require.Equal(t, []string{codexPath}, result.Lossy)
		require.Equal(t, store.head, gitOutput(t, store.canonical, "rev-parse", "refs/heads/main"))
	})

	t.Run("reports an entry with an unknown type and leaves it", func(t *testing.T) {
		unknownPath := layout.Note("alpha-project", "unknown.md")
		unknownNote := "---\nname: u\ndescription: d\ntype: unknown\n---\nbody\n"
		store := seedNewStore(t, map[string]string{unknownPath: unknownNote})
		result, err := storemigrate.Renormalize(ctx, store.opts)
		require.NoError(t, err)

		require.Empty(t, result.Rewritten)
		require.Equal(t, store.head, gitOutput(t, store.canonical, "rev-parse", "refs/heads/main"))
		require.Equal(t, []string{unknownPath}, result.Lossy)
	})

	t.Run("rewrites a stored flow metadata block with more keys in block form", func(t *testing.T) {
		flowPath := layout.Note("alpha-project", "flow.md")
		flowNote := "---\nname: f\ndescription: d\ntype: user\nextra:\n  claude:\n    metadata: {type: user, a: b}\n---\nbody\n"
		store := seedNewStore(t, map[string]string{flowPath: flowNote})
		result, err := storemigrate.Renormalize(ctx, store.opts)
		require.NoError(t, err)

		require.Equal(t, []string{flowPath}, result.Rewritten)
		require.Empty(t, result.Lossy)
		want := "---\nname: f\ndescription: d\ntype: user\nextra:\n  claude:\n    metadata:\n      type: user\n      a: b\n---\nbody"
		require.Equal(t, want, strings.TrimRight(blob(t, store.canonical, result.Commit, flowPath), "\n"))
	})

	t.Run("reports a stored flow metadata block with only the type as lossy and leaves it", func(t *testing.T) {
		flowPath := layout.Note("alpha-project", "flow.md")
		flowNote := "---\nname: f\ndescription: d\ntype: user\nextra:\n  claude:\n    metadata: {type: user}\n---\nbody\n"
		store := seedNewStore(t, map[string]string{flowPath: flowNote})
		result, err := storemigrate.Renormalize(ctx, store.opts)
		require.NoError(t, err)

		require.Empty(t, result.Commit)
		require.Equal(t, []string{flowPath}, result.Lossy)
		require.Equal(t, store.head, gitOutput(t, store.canonical, "rev-parse", "refs/heads/main"))
	})

	t.Run("reports an unknown type next to a flow mapping without type as lossy", func(t *testing.T) {
		notePath := layout.Note("alpha-project", "stale.md")
		note := "---\nname: f\ndescription: d\ntype: unknown\nextra:\n  claude:\n    metadata: {a: b}\n---\nbody\n"
		store := seedNewStore(t, map[string]string{notePath: note})
		result, err := storemigrate.Renormalize(ctx, store.opts)
		require.NoError(t, err)

		require.Empty(t, result.Commit)
		require.Equal(t, []string{notePath}, result.Lossy)
		require.Equal(t, store.head, gitOutput(t, store.canonical, "rev-parse", "refs/heads/main"))
	})

	t.Run("reports a stale tool type next to the store type as lossy", func(t *testing.T) {
		notePath := layout.Note("alpha-project", "stale.md")
		note := "---\nname: f\ndescription: d\ntype: feedback\nextra:\n  claude:\n    type: project\n    metadata:\n      type: feedback\n      a: b\n---\nbody\n"
		store := seedNewStore(t, map[string]string{notePath: note})
		result, err := storemigrate.Renormalize(ctx, store.opts)
		require.NoError(t, err)

		require.Empty(t, result.Commit)
		require.Equal(t, []string{notePath}, result.Lossy)
		require.Equal(t, store.head, gitOutput(t, store.canonical, "rev-parse", "refs/heads/main"))
	})
}
