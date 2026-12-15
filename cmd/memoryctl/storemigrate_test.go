package main

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitutil/gittest"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/storemigrate"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	legacyInstructionsPath = "global/CLAUDE.md"
	unplacedLegacyPath     = "global/commands/x.md"
)

func newLegacyStoreFixture(t *testing.T) (string, string, string, string) {
	t.Helper()

	reposDir := filepath.Join(t.TempDir(), "repos")
	bare := filepath.Join(reposDir, "canonical.git")
	gittest.InitBareRepo(t, bare)
	gittest.CommitFiles(t, bare, map[string]string{
		legacyInstructionsPath: "instructions\n",
		unplacedLegacyPath:     "command\n",
	}, "seed", time.Now())

	return reposDir, bare, filepath.Join(t.TempDir(), "work"), filepath.Join(t.TempDir(), "canonical.lock")
}

func runStoreMigrate(t *testing.T, args []string) (storemigrate.Result, error) {
	t.Helper()

	var err error
	out := captureStdout(t, func() {
		err = cmdStoreMigrate(context.Background(), args)
	})
	if err != nil {
		return storemigrate.Result{}, err
	}

	var result storemigrate.Result
	require.NoError(t, json.Unmarshal([]byte(out), &result), out)
	return result, nil
}

func TestCmdStoreMigrate(t *testing.T) {
	t.Run("dry run lists the plan and writes nothing", func(t *testing.T) {
		reposDir, bare, workDir, lock := newLegacyStoreFixture(t)
		before := headOf(t, bare)

		result, err := runStoreMigrate(t, append(ensureWorkArgs(reposDir, workDir, lock), "--dry-run"))

		require.NoError(t, err)
		assert.False(t, result.Migrated)
		assert.Equal(t, 1, result.Moved)
		assert.Equal(t, []string{unplacedLegacyPath}, result.Unplaced)
		assert.Equal(t, before, headOf(t, bare))
	})

	t.Run("dry run prints lists as arrays and snake case keys", func(t *testing.T) {
		reposDir, _, workDir, lock := newLegacyStoreFixture(t)

		out := captureStdout(t, func() {
			require.NoError(t, cmdStoreMigrate(context.Background(), append(ensureWorkArgs(reposDir, workDir, lock), "--dry-run")))
		})

		assert.JSONEq(t, `{"migrated":false,"commit":"","moved":1,"dropped":[],"unplaced":["global/commands/x.md"],"markers":[]}`, out)
	})

	t.Run("apply migrates the store", func(t *testing.T) {
		reposDir, bare, workDir, lock := newLegacyStoreFixture(t)

		result, err := runStoreMigrate(t, append(ensureWorkArgs(reposDir, workDir, lock), "--apply"))

		require.NoError(t, err)
		assert.True(t, result.Migrated)
		assert.Equal(t, headOf(t, bare), result.Commit)
		assert.Contains(t, gittest.RunGit(t, bare, nil, "ls-tree", "-r", "--name-only", "main"), layout.Instructions())
	})

	t.Run("revert restores the previous head", func(t *testing.T) {
		reposDir, bare, workDir, lock := newLegacyStoreFixture(t)
		before := headOf(t, bare)
		_, err := runStoreMigrate(t, append(ensureWorkArgs(reposDir, workDir, lock), "--apply"))
		require.NoError(t, err)

		result, err := runStoreMigrate(t, append(ensureWorkArgs(reposDir, workDir, lock), "--revert"))

		require.NoError(t, err)
		assert.False(t, result.Migrated)
		assert.Equal(t, before, headOf(t, bare))
	})

	t.Run("no mode returns validation error", func(t *testing.T) {
		reposDir, _, workDir, lock := newLegacyStoreFixture(t)

		_, err := runStoreMigrate(t, ensureWorkArgs(reposDir, workDir, lock))

		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("two modes return validation error", func(t *testing.T) {
		reposDir, _, workDir, lock := newLegacyStoreFixture(t)

		_, err := runStoreMigrate(t, append(ensureWorkArgs(reposDir, workDir, lock), "--dry-run", "--apply"))

		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("missing lock flag returns validation error", func(t *testing.T) {
		reposDir, _, workDir, _ := newLegacyStoreFixture(t)

		_, err := runStoreMigrate(t, []string{"--repos-dir", reposDir, "--work-dir", workDir, "--dry-run"})

		require.ErrorIs(t, err, domain.ErrValidation)
	})
}
