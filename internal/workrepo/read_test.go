package workrepo

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"claude-memory-sync/internal/layout"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitutil/gittest"
)

func commitFile(t *testing.T, workDir, name, content string) string {
	t.Helper()
	full := filepath.Join(workDir, name)
	require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o750))
	require.NoError(t, os.WriteFile(full, []byte(content), 0o600))
	gittest.RunGit(t, workDir, nil, "add", "-A")
	gittest.RunGit(t, workDir, nil, "commit", "-m", "change "+name)
	return strings.TrimSpace(gittest.RunGit(t, workDir, nil, "rev-parse", "HEAD"))
}

func TestListHead(t *testing.T) {
	t.Run("lists committed files under the prefix only", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		commitFile(t, workDir, layout.Rule("a.md"), "a")
		commitFile(t, workDir, layout.Note("HOME-dev-app", "n.md"), "n")
		require.NoError(t, os.WriteFile(filepath.Join(workDir, filepath.FromSlash(layout.Rule("dirty.md"))), []byte("d"), 0o600))

		got, err := ListHead(context.Background(), workDir, layout.RulesDir()+"/")

		require.NoError(t, err)
		assert.Equal(t, []string{layout.Rule("a.md")}, got)
	})

	t.Run("no match gives no paths", func(t *testing.T) {
		got, err := ListHead(context.Background(), newTestWorkDir(t), layout.RulesDir()+"/")

		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("a clone without commits has no paths", func(t *testing.T) {
		reposDir, _, workDir := newEmptyStoreFixture(t)
		require.NoError(t, EnsureWork(t.Context(), reposDir, workDir))

		got, err := ListHead(t.Context(), workDir, ".")

		require.NoError(t, err)
		assert.Empty(t, got)
	})
}

func TestReadHead(t *testing.T) {
	t.Run("returns the committed content, not the working tree", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		commitFile(t, workDir, layout.Rule("a.md"), "committed")
		require.NoError(t, os.WriteFile(filepath.Join(workDir, filepath.FromSlash(layout.Rule("a.md"))), []byte("edited"), 0o600))

		got, err := ReadHead(context.Background(), workDir, layout.Rule("a.md"))

		require.NoError(t, err)
		assert.Equal(t, "committed", string(got))
	})

	t.Run("unknown file is not found", func(t *testing.T) {
		_, err := ReadHead(context.Background(), newTestWorkDir(t), layout.Rule("none.md"))
		require.ErrorIs(t, err, domain.ErrNotFound)
	})

	t.Run("a directory is not found", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		commitFile(t, workDir, layout.Rule("a.md"), "a")

		_, err := ReadHead(context.Background(), workDir, layout.RulesDir())
		require.ErrorIs(t, err, domain.ErrNotFound)
	})
}

func TestShowPaths(t *testing.T) {
	t.Run("shows the commit limited to the given paths", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		require.NoError(t, os.MkdirAll(filepath.Join(workDir, filepath.FromSlash(layout.RulesDir())), 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(workDir, "other.md"), []byte("other"), 0o600))
		sha := commitFile(t, workDir, layout.Rule("a.md"), "line one\n")

		got, err := ShowPaths(context.Background(), workDir, sha, []string{layout.Rule("a.md")})

		require.NoError(t, err)
		assert.Contains(t, got, "+line one")
		assert.NotContains(t, got, "other")
	})

	t.Run("a long diff is cut with a final truncation line", func(t *testing.T) {
		workDir := newTestWorkDir(t)
		sha := commitFile(t, workDir, layout.Rule("big.md"), strings.Repeat("é line\n", ShowMaxBytes))

		got, err := ShowPaths(context.Background(), workDir, sha, []string{layout.Rule("big.md")})

		require.NoError(t, err)
		assert.LessOrEqual(t, len(got), ShowMaxBytes+len(showTruncated))
		assert.True(t, strings.HasSuffix(got, "… diff truncated\n"))
	})

	t.Run("unknown commit is an error", func(t *testing.T) {
		_, err := ShowPaths(context.Background(), newTestWorkDir(t), "0123456789abcdef0123456789abcdef01234567", []string{"a.md"})
		require.Error(t, err)
	})
}
