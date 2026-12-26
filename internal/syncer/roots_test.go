package syncer

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/synclist"
)

func plainRootSet(t *testing.T, claudeDir, notesDir string) rootSet {
	t.Helper()
	client := claudeClient(claudeDir)
	client.Roots["notes"] = synclist.Root{
		Path:    notesDir,
		Kind:    synclist.KindPlain,
		Send:    synclist.Rules{Include: []string{"docs"}, Exclude: []string{}},
		Receive: synclist.Rules{Include: []string{"docs"}, Exclude: []string{}},
	}
	return newRootSet(t, client, "-home-alice")
}

func TestResolveRootPath(t *testing.T) {
	t.Run("a bare tilde is the home directory", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)

		got, err := ResolveRootPath("notes", "~")

		require.NoError(t, err)
		assert.Equal(t, home, got)
	})

	t.Run("a tilde prefix expands to the home directory", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)

		got, err := ResolveRootPath("notes", "~/work/notes")

		require.NoError(t, err)
		assert.Equal(t, filepath.Join(home, "work", "notes"), got)
	})

	t.Run("an absolute path is cleaned", func(t *testing.T) {
		got, err := ResolveRootPath("notes", "/data/notes/../docs/")

		require.NoError(t, err)
		assert.Equal(t, "/data/docs", got)
	})

	t.Run("a relative path is a validation error", func(t *testing.T) {
		_, err := ResolveRootPath("notes", "notes/here")

		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("a tilde with a user name is a validation error", func(t *testing.T) {
		_, err := ResolveRootPath("notes", "~bob/notes")

		require.ErrorIs(t, err, domain.ErrValidation)
	})
}

func TestResolveRoots(t *testing.T) {
	t.Run("resolves every root and fails on the first bad one", func(t *testing.T) {
		client := claudeClient("/claude")
		client.Roots["notes"] = synclist.Root{Path: "relative/notes", Kind: synclist.KindPlain}

		_, err := resolveRoots(client, "-home-alice")

		require.ErrorIs(t, err, domain.ErrValidation)
	})
}

func TestRootSetClaudeDir(t *testing.T) {
	t.Run("returns the claude root path", func(t *testing.T) {
		roots := plainRootSet(t, "/claude", "/notes")

		dir, ok := roots.claudeDir()

		assert.True(t, ok)
		assert.Equal(t, "/claude", dir)
	})

	t.Run("reports no claude root when there is none", func(t *testing.T) {
		client := synclist.Client{Conflict: synclist.ConflictLocal, Roots: map[string]synclist.Root{
			"notes": {Path: "/notes", Kind: synclist.KindPlain},
		}}

		_, ok := newRootSet(t, client, "-home-alice").claudeDir()

		assert.False(t, ok)
	})
}

func TestRootSetTarget(t *testing.T) {
	roots := plainRootSet(t, "/claude", "/notes")

	t.Run("a global path maps into the claude root", func(t *testing.T) {
		got, err := roots.target("global/rules/a.md")

		require.NoError(t, err)
		assert.Equal(t, target{root: "claude", dir: "/claude", rel: "rules/a.md"}, got)
	})

	t.Run("a project path maps back to the machine slug", func(t *testing.T) {
		got, err := roots.target("projects/HOME-dev-app/memory/n.md")

		require.NoError(t, err)
		assert.Equal(t, target{root: "claude", dir: "/claude", rel: "projects/-home-alice-dev-app/memory/n.md"}, got)
	})

	t.Run("a plain path maps into its root", func(t *testing.T) {
		got, err := roots.target("roots/notes/docs/a.md")

		require.NoError(t, err)
		assert.Equal(t, target{root: "notes", dir: "/notes", rel: "docs/a.md"}, got)
	})

	t.Run("a root this machine lacks has no local root", func(t *testing.T) {
		_, err := roots.target("roots/other/docs/a.md")

		require.ErrorIs(t, err, errNoLocalRoot)
	})

	t.Run("a plain path escaping its root is invalid", func(t *testing.T) {
		_, err := roots.target("roots/notes/../x")

		require.ErrorIs(t, err, errInvalidNamespacePath)
	})

	t.Run("an unknown prefix is invalid when a claude root exists", func(t *testing.T) {
		_, err := roots.target("unknown/x")

		require.ErrorIs(t, err, errInvalidNamespacePath)
	})

	t.Run("a global path has no local root without a claude root", func(t *testing.T) {
		client := synclist.Client{Conflict: synclist.ConflictLocal, Roots: map[string]synclist.Root{
			"notes": {Path: "/notes", Kind: synclist.KindPlain},
		}}

		_, err := newRootSet(t, client, "-home-alice").target("global/rules/a.md")

		require.ErrorIs(t, err, errNoLocalRoot)
	})
}

func TestScopeContains(t *testing.T) {
	roots := plainRootSet(t, "/claude", "/notes")
	sc := scope{roots: roots}

	t.Run("a plain path matching receive is in scope", func(t *testing.T) {
		assert.True(t, sc.contains("roots/notes/docs/a.md"))
	})

	t.Run("a plain path outside receive is out of scope", func(t *testing.T) {
		assert.False(t, sc.contains("roots/notes/other/a.md"))
	})

	t.Run("a root this machine lacks is out of scope", func(t *testing.T) {
		assert.False(t, sc.contains("roots/other/docs/a.md"))
	})

	t.Run("an unmappable path stays in scope", func(t *testing.T) {
		assert.True(t, sc.contains("unknown/x"))
	})

	t.Run("the server list must match the namespace path", func(t *testing.T) {
		server := synclist.Rules{Include: []string{"roots/notes/docs/a.md"}, Exclude: []string{}}
		serverScope := scope{roots: roots, server: &server}

		assert.True(t, serverScope.contains("roots/notes/docs/a.md"))
		assert.False(t, serverScope.contains("roots/notes/docs/b.md"))
	})
}

func TestRootConfinement(t *testing.T) {
	t.Run("a write through a symlink out of the root fails", func(t *testing.T) {
		dir := t.TempDir()
		outside := t.TempDir()
		require.NoError(t, os.Symlink(outside, filepath.Join(dir, "link")))

		err := writeUnderRoot(dir, "link/x.md", []byte("x"))

		require.Error(t, err)
		assert.NoFileExists(t, filepath.Join(outside, "x.md"))
	})

	t.Run("a delete through a symlink out of the root fails", func(t *testing.T) {
		dir := t.TempDir()
		outside := t.TempDir()
		writeFile(t, filepath.Join(outside, "x.md"), "x")
		require.NoError(t, os.Symlink(outside, filepath.Join(dir, "link")))

		err := removeUnderRoot(dir, "link/x.md")

		require.Error(t, err)
		assert.FileExists(t, filepath.Join(outside, "x.md"))
	})

	t.Run("a delete under a missing root is not an error", func(t *testing.T) {
		require.NoError(t, removeUnderRoot(filepath.Join(t.TempDir(), "absent"), "x.md"))
	})
}
