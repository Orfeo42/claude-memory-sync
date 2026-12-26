package usagescan

import (
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/jsonl"
	"claude-memory-sync/internal/usage"
)

const testSlug = "-home-u-proj"

var testNow = time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)

func toolLine(t *testing.T, ts, id, name string, input map[string]string) string {
	t.Helper()
	line := map[string]any{
		"timestamp": ts,
		"message": map[string]any{
			"content": []map[string]any{{"type": "tool_use", "id": id, "name": name, "input": input}},
		},
	}
	out, err := json.Marshal(line)
	require.NoError(t, err)
	return string(out)
}

func readLine(t *testing.T, ts, id, hostPath string) string {
	t.Helper()
	return toolLine(t, ts, id, "Read", map[string]string{"file_path": hostPath})
}

func memPath(file string) string {
	return "/home/u/.claude/projects/" + testSlug + "/memory/" + file
}

func writeLog(t *testing.T, claudeDir, rel string, lines ...string) string {
	t.Helper()
	path := filepath.Join(claudeDir, "projects", filepath.FromSlash(rel))
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	require.NoError(t, os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600))
	return path
}

func appendLog(t *testing.T, path string, lines ...string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	require.NoError(t, err)
	_, err = f.WriteString(strings.Join(lines, "\n") + "\n")
	require.NoError(t, err)
	require.NoError(t, f.Close())
}

func writeSkill(t *testing.T, claudeDir, name string) {
	t.Helper()
	dir := filepath.Join(claudeDir, "skills", name)
	require.NoError(t, os.MkdirAll(dir, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("x"), 0o600))
}

const (
	day = "2026-12-05"
	ts  = "2026-12-05T10:00:00.123Z"
)

func TestScan(t *testing.T) {
	t.Run("counts a memory read under its raw project path", func(t *testing.T) {
		dir := t.TempDir()
		writeLog(t, dir, testSlug+"/s.jsonl", readLine(t, ts, "t1", memPath("a.md")))

		state, err := Scan(dir, State{}, testNow)
		require.NoError(t, err)
		assert.Equal(t, 1, state.Counts["projects/"+testSlug+"/memory/a.md"][day])
		assert.Equal(t, day, state.Since)
	})

	t.Run("ignores index, nested paths and non memory files", func(t *testing.T) {
		dir := t.TempDir()
		writeLog(t, dir, testSlug+"/s.jsonl",
			readLine(t, ts, "t1", memPath("MEMORY.md")),
			readLine(t, ts, "t2", memPath("sub/a.md")),
			readLine(t, ts, "t3", memPath("a.txt")),
			readLine(t, ts, "t4", "/home/u/other/memory/a.md"),
		)

		state, err := Scan(dir, State{}, testNow)
		require.NoError(t, err)
		assert.Empty(t, state.Counts)
	})

	t.Run("counts a skill only when its directory exists", func(t *testing.T) {
		dir := t.TempDir()
		writeSkill(t, dir, "forgejo")
		writeLog(t, dir, testSlug+"/s.jsonl",
			toolLine(t, ts, "t1", "Skill", map[string]string{"skill": "forgejo"}),
			toolLine(t, ts, "t2", "Skill", map[string]string{"skill": "missing"}),
			toolLine(t, ts, "t3", "Skill", map[string]string{"skill": "caveman:caveman"}),
			toolLine(t, ts, "t4", "Skill", map[string]string{"skill": "../x"}),
		)

		state, err := Scan(dir, State{}, testNow)
		require.NoError(t, err)
		assert.Len(t, state.Counts, 1)
		assert.Equal(t, 1, state.Counts["global/skills/forgejo/SKILL.md"][day])
	})

	t.Run("counts a duplicated tool_use id once", func(t *testing.T) {
		dir := t.TempDir()
		line := readLine(t, ts, "t1", memPath("a.md"))
		writeLog(t, dir, testSlug+"/s.jsonl", line, line)
		writeLog(t, dir, testSlug+"/s2.jsonl", line)

		state, err := Scan(dir, State{}, testNow)
		require.NoError(t, err)
		assert.Equal(t, 1, state.Counts["projects/"+testSlug+"/memory/a.md"][day])
	})

	t.Run("scans nested subagent logs and skips the memory directory", func(t *testing.T) {
		dir := t.TempDir()
		writeLog(t, dir, testSlug+"/sess/subagents/agent-1.jsonl", readLine(t, ts, "t1", memPath("a.md")))
		writeLog(t, dir, testSlug+"/memory/notes.jsonl", readLine(t, ts, "t2", memPath("b.md")))

		state, err := Scan(dir, State{}, testNow)
		require.NoError(t, err)
		assert.Equal(t, 1, state.Counts["projects/"+testSlug+"/memory/a.md"][day])
		assert.NotContains(t, state.Counts, "projects/"+testSlug+"/memory/b.md")
	})

	t.Run("second scan reads only appended lines", func(t *testing.T) {
		dir := t.TempDir()
		path := writeLog(t, dir, testSlug+"/s.jsonl", readLine(t, ts, "t1", memPath("a.md")))

		state, err := Scan(dir, State{}, testNow)
		require.NoError(t, err)
		state, err = Scan(dir, state, testNow)
		require.NoError(t, err)
		assert.Equal(t, 1, state.Counts["projects/"+testSlug+"/memory/a.md"][day])

		appendLog(t, path, readLine(t, ts, "t2", memPath("a.md")))
		state, err = Scan(dir, state, testNow)
		require.NoError(t, err)
		assert.Equal(t, 2, state.Counts["projects/"+testSlug+"/memory/a.md"][day])
	})

	t.Run("does not consume a partial last line", func(t *testing.T) {
		dir := t.TempDir()
		full := readLine(t, ts, "t1", memPath("a.md"))
		path := filepath.Join(dir, "projects", testSlug, "s.jsonl")
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
		require.NoError(t, os.WriteFile(path, []byte(full[:20]), 0o600))

		state, err := Scan(dir, State{}, testNow)
		require.NoError(t, err)
		assert.Empty(t, state.Counts)

		require.NoError(t, os.WriteFile(path, []byte(full+"\n"), 0o600))
		state, err = Scan(dir, state, testNow)
		require.NoError(t, err)
		assert.Equal(t, 1, state.Counts["projects/"+testSlug+"/memory/a.md"][day])
	})

	t.Run("rescans a truncated file without double counting seen ids", func(t *testing.T) {
		dir := t.TempDir()
		path := writeLog(t, dir, testSlug+"/s.jsonl",
			readLine(t, ts, "t1", memPath("a.md")),
			readLine(t, ts, "t2", memPath("a.md")),
		)
		state, err := Scan(dir, State{}, testNow)
		require.NoError(t, err)

		require.NoError(t, os.WriteFile(path, []byte(readLine(t, ts, "t3", memPath("b.md"))+"\n"), 0o600))
		state, err = Scan(dir, state, testNow)
		require.NoError(t, err)
		assert.Equal(t, 2, state.Counts["projects/"+testSlug+"/memory/a.md"][day])
		assert.Equal(t, 1, state.Counts["projects/"+testSlug+"/memory/b.md"][day])
	})

	t.Run("drops state of vanished files and keeps counts", func(t *testing.T) {
		dir := t.TempDir()
		path := writeLog(t, dir, testSlug+"/s.jsonl", readLine(t, ts, "t1", memPath("a.md")))
		state, err := Scan(dir, State{}, testNow)
		require.NoError(t, err)

		require.NoError(t, os.Remove(path))
		state, err = Scan(dir, state, testNow)
		require.NoError(t, err)
		assert.Empty(t, state.Files)
		assert.Equal(t, 1, state.Counts["projects/"+testSlug+"/memory/a.md"][day])
	})

	t.Run("skips malformed, timestampless and oversized lines", func(t *testing.T) {
		dir := t.TempDir()
		huge := `{"timestamp":"` + ts + `","pad":"` + strings.Repeat("x", jsonl.MaxLineBytes) + `"}`
		writeLog(t, dir, testSlug+"/s.jsonl",
			"not json",
			`{"message":{"content":[]}}`,
			huge,
			readLine(t, ts, "t1", memPath("a.md")),
		)

		state, err := Scan(dir, State{}, testNow)
		require.NoError(t, err)
		assert.Equal(t, 1, state.Counts["projects/"+testSlug+"/memory/a.md"][day])
	})

	t.Run("prunes days older than the retention window", func(t *testing.T) {
		dir := t.TempDir()
		old := testNow.AddDate(0, 0, -usage.RetentionDays-1).Format(time.RFC3339)
		writeLog(t, dir, testSlug+"/s.jsonl", readLine(t, old, "t1", memPath("a.md")))
		state := State{Counts: map[string]map[string]int{
			"projects/" + testSlug + "/memory/b.md": {"2020-01-01": 3},
		}}

		state, err := Scan(dir, state, testNow)
		require.NoError(t, err)
		assert.Empty(t, state.Counts)
		assert.Equal(t, testNow.Format(usage.DayLayout), state.Since)
	})

	t.Run("since only moves earlier", func(t *testing.T) {
		dir := t.TempDir()
		path := writeLog(t, dir, testSlug+"/s.jsonl", readLine(t, "2026-12-03T10:00:00Z", "t1", memPath("a.md")))
		state, err := Scan(dir, State{}, testNow)
		require.NoError(t, err)
		assert.Equal(t, "2026-12-03", state.Since)

		appendLog(t, path, readLine(t, "2026-12-05T10:00:00Z", "t2", memPath("a.md")))
		state, err = Scan(dir, state, testNow)
		require.NoError(t, err)
		assert.Equal(t, "2026-12-03", state.Since)

		appendLog(t, path, readLine(t, "2026-12-01T10:00:00Z", "t3", memPath("a.md")))
		state, err = Scan(dir, state, testNow)
		require.NoError(t, err)
		assert.Equal(t, "2026-12-01", state.Since)
	})

	t.Run("empty claude dir yields since today", func(t *testing.T) {
		state, err := Scan(t.TempDir(), State{}, testNow)
		require.NoError(t, err)
		assert.Equal(t, "2026-12-06", state.Since)
		assert.Empty(t, state.Counts)
	})

	t.Run("bounds the remembered ids", func(t *testing.T) {
		dir := t.TempDir()
		lines := make([]string, 0, maxRecentIDs+10)
		for i := range maxRecentIDs + 10 {
			lines = append(lines, readLine(t, ts, "id-"+strings.Repeat("x", i%7)+string(rune('a'+i%26))+time.Duration(i).String(), memPath("a.md")))
		}
		writeLog(t, dir, testSlug+"/s.jsonl", lines...)

		state, err := Scan(dir, State{}, testNow)
		require.NoError(t, err)
		assert.Len(t, state.Recent, maxRecentIDs)
	})

	t.Run("reports an unreadable log and keeps the others", func(t *testing.T) {
		dir := t.TempDir()
		bad := writeLog(t, dir, testSlug+"/bad.jsonl", readLine(t, ts, "t1", memPath("a.md")))
		writeLog(t, dir, testSlug+"/ok.jsonl", readLine(t, ts, "t2", memPath("b.md")))
		require.NoError(t, os.Chmod(bad, 0))

		state, err := Scan(dir, State{}, testNow)
		require.Error(t, err)
		assert.NotContains(t, err.Error(), dir)
		assert.Equal(t, 1, state.Counts["projects/"+testSlug+"/memory/b.md"][day])
	})
}

func TestListLogs(t *testing.T) {
	t.Run("returns slash paths relative to the projects dir and skips memory dirs", func(t *testing.T) {
		root := t.TempDir()
		for _, rel := range []string{"alpha-project/s1.jsonl", "alpha-project/s1/subagents/a.jsonl", "alpha-project/memory/x.jsonl"} {
			path := filepath.Join(root, rel)
			require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
			require.NoError(t, os.WriteFile(path, nil, 0o600))
		}

		logs, err := ListLogs(root)

		require.NoError(t, err)
		assert.ElementsMatch(t, []string{"alpha-project/s1.jsonl", "alpha-project/s1/subagents/a.jsonl"}, logs)
	})

	t.Run("returns nothing for a missing dir", func(t *testing.T) {
		logs, err := ListLogs(filepath.Join(t.TempDir(), "nope"))

		require.NoError(t, err)
		assert.Empty(t, logs)
	})

	t.Run("carries the root and the cause when a dir cannot be read", func(t *testing.T) {
		root := t.TempDir()
		locked := filepath.Join(root, "alpha-project")
		require.NoError(t, os.Mkdir(locked, 0o000))
		t.Cleanup(func() { assert.NoError(t, os.Chmod(locked, 0o700)) })

		_, err := ListLogs(root)

		require.ErrorIs(t, err, domain.ErrInternal)
		attrs := domain.ErrorAttrs(err)
		require.GreaterOrEqual(t, len(attrs), 2)
		assert.Equal(t, slog.String("path", root), attrs[0])
		assert.Contains(t, attrs[1].Value.String(), "permission denied")
	})
}
