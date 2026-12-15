package githook_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"claude-memory-sync/internal/githook"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const zeroSHA = "0000000000000000000000000000000000000000"

func execGit(t *testing.T, dir string, args ...string) string {
	t.Helper()

	cmd := exec.Command("git", args...)
	cmd.Dir = dir

	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %v: %s", args, out)

	return strings.TrimSpace(string(out))
}

func newBareRepo(t *testing.T) string {
	t.Helper()

	root := t.TempDir()
	execGit(t, root, "init", "--bare", "--initial-branch=main", "repo.git")

	return filepath.Join(root, "repo.git")
}

func newWorkTree(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	execGit(t, dir, "init", "--initial-branch=main")
	execGit(t, dir, "config", "user.email", "test@example.com")
	execGit(t, dir, "config", "user.name", "Test User")

	return dir
}

func commitFile(t *testing.T, workDir, relPath, content string) {
	t.Helper()

	fullPath := filepath.Join(workDir, relPath)
	require.NoError(t, os.MkdirAll(filepath.Dir(fullPath), 0o755))
	require.NoError(t, os.WriteFile(fullPath, []byte(content), 0o644))

	execGit(t, workDir, "add", relPath)
	execGit(t, workDir, "commit", "-m", "test commit")
}

func commitSymlink(t *testing.T, workDir, relPath, target string) {
	t.Helper()

	fullPath := filepath.Join(workDir, relPath)
	require.NoError(t, os.MkdirAll(filepath.Dir(fullPath), 0o755))
	require.NoError(t, os.Symlink(target, fullPath))

	execGit(t, workDir, "add", relPath)
	execGit(t, workDir, "commit", "-m", "test symlink commit")
}

func currentMainSHA(bareDir string) string {
	cmd := exec.Command("git", "rev-parse", "refs/heads/main")
	cmd.Dir = bareDir

	out, err := cmd.CombinedOutput()
	if err != nil {
		return zeroSHA
	}

	return strings.TrimSpace(string(out))
}

func pushCommit(t *testing.T, workDir, bareDir string) (string, string) {
	t.Helper()

	oldSHA := currentMainSHA(bareDir)
	execGit(t, workDir, "push", bareDir, "HEAD:refs/heads/main")
	newSHA := execGit(t, workDir, "rev-parse", "HEAD")

	return oldSHA, newSHA
}

func updateLine(oldSHA, newSHA, ref string) string {
	return fmt.Sprintf("%s %s %s\n", oldSHA, newSHA, ref)
}

func TestValidate(t *testing.T) {
	t.Run("accepts valid whitelisted paths", func(t *testing.T) {
		bareDir := newBareRepo(t)
		workDir := newWorkTree(t)
		execGit(t, workDir, "remote", "add", "origin", bareDir)
		commitFile(t, workDir, "global/skills/foo/SKILL.md", "hello")

		oldSHA, newSHA := pushCommit(t, workDir, bareDir)

		err := githook.Validate(t.Context(), bareDir, strings.NewReader(updateLine(oldSHA, newSHA, "refs/heads/main")))
		require.NoError(t, err)
	})

	t.Run("accepts a path outside the old whitelist", func(t *testing.T) {
		bareDir := newBareRepo(t)
		workDir := newWorkTree(t)
		execGit(t, workDir, "remote", "add", "origin", bareDir)
		commitFile(t, workDir, "notes.txt", "hello")

		oldSHA, newSHA := pushCommit(t, workDir, bareDir)

		err := githook.Validate(t.Context(), bareDir, strings.NewReader(updateLine(oldSHA, newSHA, "refs/heads/main")))
		require.NoError(t, err)
	})

	t.Run("rejects wrong branch", func(t *testing.T) {
		bareDir := newBareRepo(t)

		stdin := updateLine(zeroSHA, strings.Repeat("a", 40), "refs/heads/feature")
		err := githook.Validate(t.Context(), bareDir, strings.NewReader(stdin))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "refs/heads/feature")
	})

	t.Run("rejects branch deletion", func(t *testing.T) {
		bareDir := newBareRepo(t)

		stdin := updateLine(strings.Repeat("a", 40), zeroSHA, "refs/heads/main")
		err := githook.Validate(t.Context(), bareDir, strings.NewReader(stdin))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "refs/heads/main")
	})

	t.Run("rejects symlink entry", func(t *testing.T) {
		bareDir := newBareRepo(t)
		workDir := newWorkTree(t)
		execGit(t, workDir, "remote", "add", "origin", bareDir)
		commitSymlink(t, workDir, "global/skills/link", "/etc/passwd")

		oldSHA, newSHA := pushCommit(t, workDir, bareDir)

		err := githook.Validate(t.Context(), bareDir, strings.NewReader(updateLine(oldSHA, newSHA, "refs/heads/main")))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "global/skills/link")
	})

	t.Run("rejects secret content", func(t *testing.T) {
		bareDir := newBareRepo(t)
		workDir := newWorkTree(t)
		execGit(t, workDir, "remote", "add", "origin", bareDir)
		commitFile(t, workDir, "global/skills/foo/creds.md", "api_key: abcdefgh12345678")

		oldSHA, newSHA := pushCommit(t, workDir, bareDir)

		err := githook.Validate(t.Context(), bareDir, strings.NewReader(updateLine(oldSHA, newSHA, "refs/heads/main")))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "global/skills/foo/creds.md")
	})

	t.Run("rejects hidden character with path offset and code point", func(t *testing.T) {
		bareDir := newBareRepo(t)
		workDir := newWorkTree(t)
		execGit(t, workDir, "remote", "add", "origin", bareDir)
		commitFile(t, workDir, "global/skills/foo/SKILL.md", "ab\u202Ecd")

		oldSHA, newSHA := pushCommit(t, workDir, bareDir)

		err := githook.Validate(t.Context(), bareDir, strings.NewReader(updateLine(oldSHA, newSHA, "refs/heads/main")))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "global/skills/foo/SKILL.md")
		assert.Contains(t, err.Error(), "U+202E")
		assert.Contains(t, err.Error(), "byte 2")
	})

	t.Run("accepts emoji ZWJ sequence", func(t *testing.T) {
		bareDir := newBareRepo(t)
		workDir := newWorkTree(t)
		execGit(t, workDir, "remote", "add", "origin", bareDir)
		commitFile(t, workDir, "global/skills/foo/SKILL.md", "family \U0001F468\u200D\U0001F469\u200D\U0001F467\n")

		oldSHA, newSHA := pushCommit(t, workDir, bareDir)

		err := githook.Validate(t.Context(), bareDir, strings.NewReader(updateLine(oldSHA, newSHA, "refs/heads/main")))
		require.NoError(t, err)
	})

	t.Run("accepts docs that mention tokens in prose", func(t *testing.T) {
		bareDir := newBareRepo(t)
		workDir := newWorkTree(t)
		execGit(t, workDir, "remote", "add", "origin", bareDir)
		commitFile(t, workDir, "global/rules/forgejo.md", "Token: `~/.claude/skills/secrets/bin/get-secret forgejo` (probe chain).\nHeader: `Authorization: token <TOKEN>`.\n")

		oldSHA, newSHA := pushCommit(t, workDir, bareDir)

		err := githook.Validate(t.Context(), bareDir, strings.NewReader(updateLine(oldSHA, newSHA, "refs/heads/main")))
		require.NoError(t, err)
	})

	t.Run("multi-ref push where one ref is bad fails the whole push", func(t *testing.T) {
		bareDir := newBareRepo(t)
		workDir := newWorkTree(t)
		execGit(t, workDir, "remote", "add", "origin", bareDir)
		commitFile(t, workDir, "global/skills/foo/SKILL.md", "hello")

		oldSHA, newSHA := pushCommit(t, workDir, bareDir)

		var stdin strings.Builder
		stdin.WriteString(updateLine(oldSHA, newSHA, "refs/heads/main"))
		stdin.WriteString(updateLine(zeroSHA, strings.Repeat("b", 40), "refs/heads/other"))

		err := githook.Validate(t.Context(), bareDir, strings.NewReader(stdin.String()))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "refs/heads/other")
	})

	t.Run("accepts valid usage file at root", func(t *testing.T) {
		bareDir := newBareRepo(t)
		workDir := newWorkTree(t)
		execGit(t, workDir, "remote", "add", "origin", bareDir)
		commitFile(t, workDir, "usage.json", `{"version":1,"since":"2026-01-01","counts":{"global/skills/foo/SKILL.md":{"2026-02-01":3}}}`)

		oldSHA, newSHA := pushCommit(t, workDir, bareDir)

		err := githook.Validate(t.Context(), bareDir, strings.NewReader(updateLine(oldSHA, newSHA, "refs/heads/main")))
		require.NoError(t, err)
	})

	t.Run("rejects usage file with invalid json", func(t *testing.T) {
		bareDir := newBareRepo(t)
		workDir := newWorkTree(t)
		execGit(t, workDir, "remote", "add", "origin", bareDir)
		commitFile(t, workDir, "usage.json", "not json")

		oldSHA, newSHA := pushCommit(t, workDir, bareDir)

		err := githook.Validate(t.Context(), bareDir, strings.NewReader(updateLine(oldSHA, newSHA, "refs/heads/main")))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "usage.json")
	})

	t.Run("rejects usage file with disallowed path inside", func(t *testing.T) {
		bareDir := newBareRepo(t)
		workDir := newWorkTree(t)
		execGit(t, workDir, "remote", "add", "origin", bareDir)
		commitFile(t, workDir, "usage.json", `{"version":1,"since":"2026-01-01","counts":{"global/CLAUDE.md":{"2026-02-01":3}}}`)

		oldSHA, newSHA := pushCommit(t, workDir, bareDir)

		err := githook.Validate(t.Context(), bareDir, strings.NewReader(updateLine(oldSHA, newSHA, "refs/heads/main")))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "usage.json")
	})

	t.Run("rejects oversize usage file", func(t *testing.T) {
		bareDir := newBareRepo(t)
		workDir := newWorkTree(t)
		execGit(t, workDir, "remote", "add", "origin", bareDir)
		padding := strings.Repeat(" ", 1<<20)
		commitFile(t, workDir, "usage.json", `{"version":1,"since":"2026-01-01","counts":{}}`+padding)

		oldSHA, newSHA := pushCommit(t, workDir, bareDir)

		err := githook.Validate(t.Context(), bareDir, strings.NewReader(updateLine(oldSHA, newSHA, "refs/heads/main")))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "exceeds")
	})

	t.Run("accepts valid sync list at root", func(t *testing.T) {
		bareDir := newBareRepo(t)
		workDir := newWorkTree(t)
		execGit(t, workDir, "remote", "add", "origin", bareDir)
		commitFile(t, workDir, "sync.yaml", "conflict: local\nroots:\n  claude:\n    path: ~/.claude\n    kind: claude\n    send:\n      include: [CLAUDE.md]\n      exclude: []\n")

		oldSHA, newSHA := pushCommit(t, workDir, bareDir)

		err := githook.Validate(t.Context(), bareDir, strings.NewReader(updateLine(oldSHA, newSHA, "refs/heads/main")))
		require.NoError(t, err)
	})

	t.Run("rejects invalid sync list", func(t *testing.T) {
		bareDir := newBareRepo(t)
		workDir := newWorkTree(t)
		execGit(t, workDir, "remote", "add", "origin", bareDir)
		commitFile(t, workDir, "sync.yaml", "conflict: sideways\n")

		oldSHA, newSHA := pushCommit(t, workDir, bareDir)

		err := githook.Validate(t.Context(), bareDir, strings.NewReader(updateLine(oldSHA, newSHA, "refs/heads/main")))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "sync.yaml")
	})

	t.Run("rejects oversize sync list", func(t *testing.T) {
		bareDir := newBareRepo(t)
		workDir := newWorkTree(t)
		execGit(t, workDir, "remote", "add", "origin", bareDir)
		commitFile(t, workDir, "sync.yaml", "conflict: local\n"+strings.Repeat("#", 64<<10))

		oldSHA, newSHA := pushCommit(t, workDir, bareDir)

		err := githook.Validate(t.Context(), bareDir, strings.NewReader(updateLine(oldSHA, newSHA, "refs/heads/main")))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "exceeds")
	})

	t.Run("accepts valid deletions file at root", func(t *testing.T) {
		bareDir := newBareRepo(t)
		workDir := newWorkTree(t)
		execGit(t, workDir, "remote", "add", "origin", bareDir)
		commitFile(t, workDir, "deletions.json", `{"version":1,"deleted":[{"path":"global/CLAUDE.md","at":"2026-01-01T10:00:00Z"}]}`)

		oldSHA, newSHA := pushCommit(t, workDir, bareDir)

		err := githook.Validate(t.Context(), bareDir, strings.NewReader(updateLine(oldSHA, newSHA, "refs/heads/main")))
		require.NoError(t, err)
	})

	t.Run("rejects unparseable deletions file naming the path", func(t *testing.T) {
		bareDir := newBareRepo(t)
		workDir := newWorkTree(t)
		execGit(t, workDir, "remote", "add", "origin", bareDir)
		commitFile(t, workDir, "deletions.json", "not json")

		oldSHA, newSHA := pushCommit(t, workDir, bareDir)

		err := githook.Validate(t.Context(), bareDir, strings.NewReader(updateLine(oldSHA, newSHA, "refs/heads/main")))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "deletions.json")
	})

	t.Run("rejects oversize deletions file", func(t *testing.T) {
		bareDir := newBareRepo(t)
		workDir := newWorkTree(t)
		execGit(t, workDir, "remote", "add", "origin", bareDir)
		commitFile(t, workDir, "deletions.json", `{"version":1,"deleted":[]}`+strings.Repeat(" ", 1<<20))

		oldSHA, newSHA := pushCommit(t, workDir, bareDir)

		err := githook.Validate(t.Context(), bareDir, strings.NewReader(updateLine(oldSHA, newSHA, "refs/heads/main")))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "deletions.json")
		assert.Contains(t, err.Error(), "exceeds")
	})

	t.Run("deletions file in a subdirectory is an ordinary file", func(t *testing.T) {
		bareDir := newBareRepo(t)
		workDir := newWorkTree(t)
		execGit(t, workDir, "remote", "add", "origin", bareDir)
		commitFile(t, workDir, "global/deletions.json", "not json")

		oldSHA, newSHA := pushCommit(t, workDir, bareDir)

		err := githook.Validate(t.Context(), bareDir, strings.NewReader(updateLine(oldSHA, newSHA, "refs/heads/main")))
		require.NoError(t, err)
	})
}
