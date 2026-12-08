package usagescan

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/usage"
)

func assistantLine(t *testing.T, stamp, id string, sidechain bool, in, write, read, out int) string {
	t.Helper()
	line := map[string]any{
		"type":        "assistant",
		"timestamp":   stamp,
		"isSidechain": sidechain,
		"message": map[string]any{
			"id": id,
			"usage": map[string]int{
				"input_tokens":                in,
				"cache_creation_input_tokens": write,
				"cache_read_input_tokens":     read,
				"output_tokens":               out,
			},
		},
	}
	data, err := json.Marshal(line)
	require.NoError(t, err)
	return string(data)
}

func TestScanTokens(t *testing.T) {
	t.Run("one request written as three lines counts once", func(t *testing.T) {
		dir := t.TempDir()
		line := assistantLine(t, ts, "m1", false, 10, 20, 30, 40)
		writeLog(t, dir, testSlug+"/s.jsonl", line, line, line)

		state, err := Scan(dir, State{}, testNow)
		require.NoError(t, err)
		assert.Equal(t, usage.Tokens{Sessions: 1, Requests: 1, Input: 10, CacheWrite: 20, CacheRead: 30, Output: 40, StartContext: 60}, state.Tokens[testSlug][day])
	})

	t.Run("two requests in one file start one session", func(t *testing.T) {
		dir := t.TempDir()
		writeLog(t, dir, testSlug+"/s.jsonl",
			assistantLine(t, ts, "m1", false, 1, 2, 3, 4),
			assistantLine(t, ts, "m2", false, 10, 20, 30, 40),
		)

		state, err := Scan(dir, State{}, testNow)
		require.NoError(t, err)
		assert.Equal(t, usage.Tokens{Sessions: 1, Requests: 2, Input: 11, CacheWrite: 22, CacheRead: 33, Output: 44, StartContext: 6}, state.Tokens[testSlug][day])
	})

	t.Run("a subagent log adds tokens but no session", func(t *testing.T) {
		dir := t.TempDir()
		writeLog(t, dir, testSlug+"/sess/subagents/agent-1.jsonl", assistantLine(t, ts, "m1", true, 5, 6, 7, 8))

		state, err := Scan(dir, State{}, testNow)
		require.NoError(t, err)
		assert.Equal(t, usage.Tokens{Requests: 1, Input: 5, CacheWrite: 6, CacheRead: 7, Output: 8}, state.Tokens[testSlug][day])
	})

	t.Run("a sidechain line does not start the session", func(t *testing.T) {
		dir := t.TempDir()
		writeLog(t, dir, testSlug+"/s.jsonl",
			assistantLine(t, ts, "m1", true, 1, 1, 1, 1),
			assistantLine(t, ts, "m2", false, 2, 3, 4, 5),
		)

		state, err := Scan(dir, State{}, testNow)
		require.NoError(t, err)
		assert.Equal(t, usage.Tokens{Sessions: 1, Requests: 2, Input: 3, CacheWrite: 4, CacheRead: 5, Output: 6, StartContext: 9}, state.Tokens[testSlug][day])
	})

	t.Run("second scan adds only the appended request", func(t *testing.T) {
		dir := t.TempDir()
		path := writeLog(t, dir, testSlug+"/s.jsonl", assistantLine(t, ts, "m1", false, 1, 0, 0, 1))
		state, err := Scan(dir, State{}, testNow)
		require.NoError(t, err)

		appendLog(t, path, assistantLine(t, ts, "m1", false, 1, 0, 0, 1), assistantLine(t, ts, "m2", false, 2, 0, 0, 2))
		state, err = Scan(dir, state, testNow)
		require.NoError(t, err)
		assert.Equal(t, usage.Tokens{Sessions: 1, Requests: 2, Input: 3, Output: 3, StartContext: 1}, state.Tokens[testSlug][day])
	})

	t.Run("backfill reads tokens without doubling tool counts", func(t *testing.T) {
		dir := t.TempDir()
		path := writeLog(t, dir, testSlug+"/s.jsonl",
			readLine(t, ts, "t1", memPath("a.md")),
			assistantLine(t, ts, "m1", false, 1, 2, 3, 4),
		)
		info, err := os.Stat(path)
		require.NoError(t, err)
		old := State{
			Version: StateVersion,
			Since:   day,
			Files:   map[string]FileState{testSlug + "/s.jsonl": {Size: info.Size(), Offset: info.Size()}},
			Counts:  map[string]map[string]int{"projects/" + testSlug + "/memory/a.md": {day: 1}},
			Recent:  []string{"t1"},
		}

		state, err := Scan(dir, old, testNow)
		require.NoError(t, err)
		assert.Equal(t, 1, state.Counts["projects/"+testSlug+"/memory/a.md"][day])
		assert.Equal(t, 1, state.Tokens[testSlug][day].Requests)
		assert.Equal(t, info.Size(), state.Files[testSlug+"/s.jsonl"].TokenOffset)
	})

	t.Run("a truncated file resets the token state", func(t *testing.T) {
		dir := t.TempDir()
		path := writeLog(t, dir, testSlug+"/s.jsonl",
			assistantLine(t, ts, "m1", false, 1, 0, 0, 1),
			assistantLine(t, ts, "m2", false, 1, 0, 0, 1),
		)
		state, err := Scan(dir, State{}, testNow)
		require.NoError(t, err)

		require.NoError(t, os.WriteFile(path, []byte(assistantLine(t, ts, "m3", false, 7, 0, 0, 7)+"\n"), 0o600))
		state, err = Scan(dir, state, testNow)
		require.NoError(t, err)
		assert.Equal(t, usage.Tokens{Sessions: 2, Requests: 3, Input: 9, Output: 9, StartContext: 8}, state.Tokens[testSlug][day])
	})

	t.Run("prunes token days older than the retention window", func(t *testing.T) {
		dir := t.TempDir()
		old := testNow.AddDate(0, 0, -usage.RetentionDays-1).Format("2006-01-02T15:04:05Z07:00")
		writeLog(t, dir, testSlug+"/s.jsonl", assistantLine(t, old, "m1", false, 1, 1, 1, 1))
		state := State{Tokens: map[string]map[string]usage.Tokens{
			"-gone": {"2020-01-01": {Requests: 1}},
		}}

		state, err := Scan(dir, state, testNow)
		require.NoError(t, err)
		assert.Empty(t, state.Tokens)
	})

	t.Run("ignores lines without usage and malformed json", func(t *testing.T) {
		dir := t.TempDir()
		writeLog(t, dir, testSlug+"/s.jsonl",
			`{"type":"assistant","timestamp":"`+ts+`","message":{"id":"m1"}}`,
			`{"type":"user","timestamp":"`+ts+`","message":{"id":"m2","usage":{"input_tokens":5}}}`,
			`{"type":"assistant","timestamp":"`+ts+`","message":{"usage":{"input_tokens":5}}}`,
			`{"type":"assistant","timestamp":"`+ts+`","usage": not json`,
		)

		state, err := Scan(dir, State{}, testNow)
		require.NoError(t, err)
		assert.Empty(t, state.Tokens)
	})
}
