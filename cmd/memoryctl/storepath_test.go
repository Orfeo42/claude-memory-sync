package main

import (
	"context"
	"testing"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/layout"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func runStorePath(t *testing.T, args ...string) (string, error) {
	t.Helper()

	var err error
	out := captureStdout(t, func() {
		err = cmdStorePath(context.Background(), args)
	})
	return out, err
}

func TestCmdStorePath(t *testing.T) {
	t.Run("instructions", func(t *testing.T) {
		out, err := runStorePath(t, "--kind", "instructions")

		require.NoError(t, err)
		assert.Equal(t, layout.Instructions()+"\n", out)
	})

	t.Run("rule", func(t *testing.T) {
		out, err := runStorePath(t, "--kind", "rule", "--file", "alpha.md")

		require.NoError(t, err)
		assert.Equal(t, layout.Rule("alpha.md")+"\n", out)
	})

	t.Run("rule without file fails", func(t *testing.T) {
		out, err := runStorePath(t, "--kind", "rule")

		require.ErrorIs(t, err, domain.ErrValidation)
		assert.Empty(t, out)
	})

	t.Run("skill", func(t *testing.T) {
		out, err := runStorePath(t, "--kind", "skill", "--name", "alpha-skill")

		require.NoError(t, err)
		assert.Equal(t, layout.Skill("alpha-skill")+"\n", out)
	})

	t.Run("skill without name fails", func(t *testing.T) {
		_, err := runStorePath(t, "--kind", "skill")

		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("agent", func(t *testing.T) {
		out, err := runStorePath(t, "--kind", "agent", "--file", "alpha.md")

		require.NoError(t, err)
		assert.Equal(t, layout.Agent("alpha.md")+"\n", out)
	})

	t.Run("agent without file fails", func(t *testing.T) {
		_, err := runStorePath(t, "--kind", "agent")

		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("note", func(t *testing.T) {
		out, err := runStorePath(t, "--kind", "note", "--project", "alpha-project", "--file", "alpha.md")

		require.NoError(t, err)
		assert.Equal(t, layout.Note("alpha-project", "alpha.md")+"\n", out)
	})

	t.Run("note without project fails", func(t *testing.T) {
		_, err := runStorePath(t, "--kind", "note", "--file", "alpha.md")

		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("notes dir", func(t *testing.T) {
		out, err := runStorePath(t, "--kind", "notes-dir", "--project", "alpha-project")

		require.NoError(t, err)
		assert.Equal(t, layout.NotesDir("alpha-project")+"\n", out)
	})

	t.Run("notes dir without project fails", func(t *testing.T) {
		_, err := runStorePath(t, "--kind", "notes-dir")

		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("project dir", func(t *testing.T) {
		out, err := runStorePath(t, "--kind", "project-dir", "--project", "alpha-project")

		require.NoError(t, err)
		assert.Equal(t, layout.ProjectDir("alpha-project")+"\n", out)
	})

	t.Run("project dir without project fails", func(t *testing.T) {
		_, err := runStorePath(t, "--kind", "project-dir")

		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("topic", func(t *testing.T) {
		out, err := runStorePath(t, "--kind", "topic", "--name", "alpha-topic")

		require.NoError(t, err)
		assert.Equal(t, layout.Topic("alpha-topic")+"\n", out)
	})

	t.Run("topic without name fails", func(t *testing.T) {
		_, err := runStorePath(t, "--kind", "topic")

		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("plain", func(t *testing.T) {
		out, err := runStorePath(t, "--kind", "plain", "--root", "alpha-root", "--file", "dir/alpha.txt")

		require.NoError(t, err)
		assert.Equal(t, layout.PlainFile("alpha-root", "dir/alpha.txt")+"\n", out)
	})

	t.Run("plain without root fails", func(t *testing.T) {
		_, err := runStorePath(t, "--kind", "plain", "--file", "alpha.txt")

		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("plain without file fails", func(t *testing.T) {
		_, err := runStorePath(t, "--kind", "plain", "--root", "alpha-root")

		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("missing kind fails", func(t *testing.T) {
		out, err := runStorePath(t)

		require.ErrorIs(t, err, domain.ErrValidation)
		assert.Empty(t, out)
	})

	t.Run("unknown kind fails", func(t *testing.T) {
		_, err := runStorePath(t, "--kind", "unknown")

		require.ErrorIs(t, err, domain.ErrValidation)
	})
}
