package syncer

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLocalPath(t *testing.T) {
	t.Run("maps global CLAUDE.md", func(t *testing.T) {
		got, err := localPath("global/CLAUDE.md", "/claude", "-home-orfeo42")
		require.NoError(t, err)
		assert.Equal(t, filepath.Join("/claude", "CLAUDE.md"), got)
	})

	t.Run("maps global rules file", func(t *testing.T) {
		got, err := localPath("global/rules/go.md", "/claude", "-home-orfeo42")
		require.NoError(t, err)
		assert.Equal(t, filepath.Join("/claude", "rules", "go.md"), got)
	})

	t.Run("maps global skills file", func(t *testing.T) {
		got, err := localPath("global/skills/pr-description/SKILL.md", "/claude", "-home-orfeo42")
		require.NoError(t, err)
		assert.Equal(t, filepath.Join("/claude", "skills", "pr-description", "SKILL.md"), got)
	})

	t.Run("maps global agents file", func(t *testing.T) {
		got, err := localPath("global/agents/implementer.md", "/claude", "-home-orfeo42")
		require.NoError(t, err)
		assert.Equal(t, filepath.Join("/claude", "agents", "implementer.md"), got)
	})

	t.Run("errors on empty global skills path", func(t *testing.T) {
		_, err := localPath("global/skills/", "/claude", "-home-orfeo42")
		require.ErrorIs(t, err, errInvalidNamespacePath)
	})

	t.Run("errors on empty global agents path", func(t *testing.T) {
		_, err := localPath("global/agents/", "/claude", "-home-orfeo42")
		require.ErrorIs(t, err, errInvalidNamespacePath)
	})

	t.Run("maps HOME project memory file back to slug prefix", func(t *testing.T) {
		got, err := localPath("projects/HOME/memory/notes.md", "/claude", "-home-orfeo42")
		require.NoError(t, err)
		assert.Equal(t, filepath.Join("/claude", "projects", "-home-orfeo42", "memory", "notes.md"), got)
	})

	t.Run("maps HOME-suffix project memory file back to prefixed slug", func(t *testing.T) {
		got, err := localPath("projects/HOME-my-project/memory/sub/a.md", "/claude", "-home-orfeo42")
		require.NoError(t, err)
		assert.Equal(t, filepath.Join("/claude", "projects", "-home-orfeo42-my-project", "memory", "sub", "a.md"), got)
	})

	t.Run("errors on unknown canonical key", func(t *testing.T) {
		_, err := localPath("projects/OTHER/memory/notes.md", "/claude", "-home-orfeo42")
		require.ErrorIs(t, err, errUnknownCanonicalKey)
	})

	t.Run("errors on unrecognized namespace path", func(t *testing.T) {
		_, err := localPath("unknown/path.md", "/claude", "-home-orfeo42")
		require.ErrorIs(t, err, errInvalidNamespacePath)
	})

	t.Run("maps a global file outside the old whitelist", func(t *testing.T) {
		got, err := localPath("global/commands/x.md", "/claude", "-home-alice")
		require.NoError(t, err)
		assert.Equal(t, filepath.Join("/claude", "commands", "x.md"), got)
	})

	t.Run("maps a project file outside memory", func(t *testing.T) {
		got, err := localPath("projects/HOME-dev-app/notes/n.md", "/claude", "-home-alice")
		require.NoError(t, err)
		assert.Equal(t, filepath.Join("/claude", "projects", "-home-alice-dev-app", "notes", "n.md"), got)
	})

	t.Run("errors on a project path without a file", func(t *testing.T) {
		_, err := localPath("projects/HOME", "/claude", "-home-alice")
		require.ErrorIs(t, err, errInvalidNamespacePath)
	})

	t.Run("errors on a path escaping the claude dir", func(t *testing.T) {
		_, err := localPath("global/../x", "/claude", "-home-alice")
		require.ErrorIs(t, err, errInvalidNamespacePath)
	})
}

func TestNamespacePath(t *testing.T) {
	t.Run("maps CLAUDE.md under global", func(t *testing.T) {
		got, ok := namespacePath("CLAUDE.md", "-home-alice")
		require.True(t, ok)
		assert.Equal(t, "global/CLAUDE.md", got)
	})

	t.Run("maps a project file to its canonical key", func(t *testing.T) {
		got, ok := namespacePath("projects/-home-alice-dev-app/memory/n.md", "-home-alice")
		require.True(t, ok)
		assert.Equal(t, "projects/HOME-dev-app/memory/n.md", got)
	})

	t.Run("reports a slug outside the prefix", func(t *testing.T) {
		_, ok := namespacePath("projects/C--Users-x/memory/n.md", "-home-alice")
		assert.False(t, ok)
	})

	t.Run("maps a file directly under projects to global", func(t *testing.T) {
		got, ok := namespacePath("projects/readme.md", "-home-alice")
		require.True(t, ok)
		assert.Equal(t, "global/projects/readme.md", got)
	})

	t.Run("round trips a global file with localRel", func(t *testing.T) {
		ns, ok := namespacePath("commands/x.md", "-home-alice")
		require.True(t, ok)
		back, err := localRel(ns, "-home-alice")
		require.NoError(t, err)
		assert.Equal(t, "commands/x.md", back)
	})

	t.Run("round trips a project file outside memory with localRel", func(t *testing.T) {
		ns, ok := namespacePath("projects/-home-alice-dev-app/notes/n.md", "-home-alice")
		require.True(t, ok)
		back, err := localRel(ns, "-home-alice")
		require.NoError(t, err)
		assert.Equal(t, "projects/-home-alice-dev-app/notes/n.md", back)
	})
}
