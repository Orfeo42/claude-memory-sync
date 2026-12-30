package proposalapply

import (
	"os"
	"path/filepath"
	"testing"

	"claude-memory-sync/internal/layout"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/guardrails"
)

const validEntry = "---\n" +
	"name: foo\n" +
	"description: a test entry\n" +
	"type: fact\n" +
	"---\n" +
	"body\n"

func TestApplyFile(t *testing.T) {
	t.Run("valid rules path is written to work dir", func(t *testing.T) {
		workDir := t.TempDir()
		proposalsDir := t.TempDir()

		flattened := filepath.Join(proposalsDir, "new-rule.md")
		require.NoError(t, os.WriteFile(flattened, []byte(validEntry), 0o600))
		require.NoError(t, os.WriteFile(flattened+".path", []byte(layout.Rule("new-rule.md")), 0o600))

		err := ApplyFile(workDir, flattened)
		require.NoError(t, err)

		content, err := os.ReadFile(filepath.Join(workDir, filepath.FromSlash(layout.Rule("new-rule.md"))))
		require.NoError(t, err)
		assert.Equal(t, validEntry, string(content))
	})

	t.Run("path traversal in sidecar is rejected", func(t *testing.T) {
		workDir := t.TempDir()
		proposalsDir := t.TempDir()

		flattened := filepath.Join(proposalsDir, "evil.md")
		require.NoError(t, os.WriteFile(flattened, []byte(validEntry), 0o600))
		require.NoError(t, os.WriteFile(flattened+".path", []byte(layout.RulesDir()+"/../../../etc/passwd"), 0o600))

		err := ApplyFile(workDir, flattened)
		require.ErrorIs(t, err, domain.ErrValidation)

		_, statErr := os.Stat(filepath.Join(workDir, "etc", "passwd"))
		assert.True(t, os.IsNotExist(statErr))
	})

	t.Run("project memory entry path is written to work dir", func(t *testing.T) {
		workDir := t.TempDir()
		proposalsDir := t.TempDir()

		flattened := filepath.Join(proposalsDir, "bug-bar.md")
		require.NoError(t, os.WriteFile(flattened, []byte(validEntry), 0o600))
		require.NoError(t, os.WriteFile(flattened+".path", []byte(layout.Note("foo", "bug-bar.md")), 0o600))

		err := ApplyFile(workDir, flattened)
		require.NoError(t, err)

		content, err := os.ReadFile(filepath.Join(workDir, filepath.FromSlash(layout.Note("foo", "bug-bar.md"))))
		require.NoError(t, err)
		assert.Equal(t, validEntry, string(content))
	})

	t.Run("disallowed location is rejected", func(t *testing.T) {
		workDir := t.TempDir()
		proposalsDir := t.TempDir()

		flattened := filepath.Join(proposalsDir, "outside.md")
		require.NoError(t, os.WriteFile(flattened, []byte(validEntry), 0o600))
		require.NoError(t, os.WriteFile(flattened+".path", []byte("outside/foo/bar.md"), 0o600))

		err := ApplyFile(workDir, flattened)
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("a hidden character is rejected and nothing is written", func(t *testing.T) {
		workDir := t.TempDir()
		proposalsDir := t.TempDir()

		flattened := filepath.Join(proposalsDir, "bad-rule.md")
		require.NoError(t, os.WriteFile(flattened, []byte(validEntry+"a\u200Bb\n"), 0o600))
		require.NoError(t, os.WriteFile(flattened+".path", []byte(layout.Rule("bad-rule.md")), 0o600))

		err := ApplyFile(workDir, flattened)

		require.ErrorIs(t, err, guardrails.ErrHiddenCharacter)
		assert.NoFileExists(t, filepath.Join(workDir, filepath.FromSlash(layout.Rule("bad-rule.md"))))
	})
}
