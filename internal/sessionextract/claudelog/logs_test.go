package claudelog_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/sessionextract"
	"claude-memory-sync/internal/sessionextract/claudelog"
)

const (
	alphaSlug = "-home-alice-alpha-project"
	alphaKey  = "HOME-alpha-project"
	firstUUID = "11111111-1111-4111-8111-111111111111"
)

func writeLog(t *testing.T, root, rel string) {
	t.Helper()
	path := filepath.Join(root, "projects", filepath.FromSlash(rel))
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	require.NoError(t, os.WriteFile(path, []byte("{}\n"), 0o600))
}

func logs(t *testing.T, rel string) []sessionextract.Log {
	t.Helper()
	root := t.TempDir()
	writeLog(t, root, rel)
	got, err := claudelog.New("-home-alice").Logs(root)
	require.NoError(t, err)
	return got
}

func TestLogs(t *testing.T) {
	t.Run("main log", func(t *testing.T) {
		root := t.TempDir()
		rel := alphaSlug + "/" + firstUUID + ".jsonl"
		writeLog(t, root, rel)
		at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
		require.NoError(t, os.Chtimes(filepath.Join(root, "projects", filepath.FromSlash(rel)), at, at))

		got, err := claudelog.New("-home-alice").Logs(root)

		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.True(t, at.Equal(got[0].ModTime))
		got[0].ModTime = time.Time{}
		assert.Equal(t, sessionextract.Log{Rel: "projects/" + rel, Project: alphaKey, Session: firstUUID, Name: "main", Size: 3}, got[0])
	})

	t.Run("log of the home folder", func(t *testing.T) {
		got := logs(t, "-home-alice/"+firstUUID+".jsonl")

		require.Len(t, got, 1)
		assert.Equal(t, "HOME", got[0].Project)
	})

	t.Run("subagent log", func(t *testing.T) {
		got := logs(t, alphaSlug+"/"+firstUUID+"/subagents/agent-a1_b-2.jsonl")

		require.Len(t, got, 1)
		assert.Equal(t, firstUUID, got[0].Session)
		assert.Equal(t, "agent-a1_b-2", got[0].Name)
	})

	t.Run("subagent log in nested folders", func(t *testing.T) {
		rel := alphaSlug + "/" + firstUUID + "/subagents/workflows/run-1/agent-x.jsonl"

		got := logs(t, rel)

		require.Len(t, got, 1)
		assert.Equal(t, "projects/"+rel, got[0].Rel)
		assert.Equal(t, firstUUID, got[0].Session)
		assert.Equal(t, "agent-x", got[0].Name)
	})

	t.Run("nested folders outside subagents", func(t *testing.T) {
		assert.Empty(t, logs(t, alphaSlug+"/"+firstUUID+"/other/subagents/agent-x.jsonl"))
	})

	t.Run("folder other than subagents", func(t *testing.T) {
		assert.Empty(t, logs(t, alphaSlug+"/"+firstUUID+"/other/agent-a.jsonl"))
	})

	t.Run("file beside the session folders", func(t *testing.T) {
		assert.Empty(t, logs(t, alphaSlug+"/notes.jsonl"))
	})

	t.Run("session that is not a uuid", func(t *testing.T) {
		assert.Empty(t, logs(t, alphaSlug+"/s1.jsonl"))
	})

	t.Run("session uuid that is not lowercase", func(t *testing.T) {
		assert.Empty(t, logs(t, alphaSlug+"/AAAAAAAA-1111-4111-8111-111111111111.jsonl"))
	})

	t.Run("subagent id too long", func(t *testing.T) {
		assert.Empty(t, logs(t, alphaSlug+"/"+firstUUID+"/subagents/agent-"+strings.Repeat("a", 65)+".jsonl"))
	})

	t.Run("subagent file without prefix", func(t *testing.T) {
		assert.Empty(t, logs(t, alphaSlug+"/"+firstUUID+"/subagents/x.jsonl"))
	})

	t.Run("file at the projects root", func(t *testing.T) {
		assert.Empty(t, logs(t, firstUUID+".jsonl"))
	})

	t.Run("folder outside the slug prefix", func(t *testing.T) {
		assert.Empty(t, logs(t, "-home-bob-alpha-project/"+firstUUID+".jsonl"))
	})

	t.Run("missing dir", func(t *testing.T) {
		got, err := claudelog.New("-home-alice").Logs(filepath.Join(t.TempDir(), "nope"))

		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("returns the other logs when one cannot be stat", func(t *testing.T) {
		root := t.TempDir()
		writeLog(t, root, alphaSlug+"/"+firstUUID+".jsonl")
		writeLog(t, root, "-home-alice-locked/"+firstUUID+".jsonl")
		locked := filepath.Join(root, "projects", "-home-alice-locked")
		require.NoError(t, os.Chmod(locked, 0o400))
		t.Cleanup(func() { assert.NoError(t, os.Chmod(locked, 0o700)) })

		got, err := claudelog.New("-home-alice").Logs(root)

		require.ErrorIs(t, err, domain.ErrInternal)
		assert.Equal(t, "projects/-home-alice-locked/"+firstUUID+".jsonl", domain.ErrorAttrs(err)[0].Value.String())
		require.Len(t, got, 1)
		assert.Equal(t, alphaKey, got[0].Project)
	})
}
