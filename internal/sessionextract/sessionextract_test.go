package sessionextract

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/githook"
	"claude-memory-sync/internal/jsonl"
)

const stamp = "2026-12-01T10:00:00.000Z"

func encode(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	require.NoError(t, err)
	return string(data)
}

func userLine(t *testing.T, uuid string, content any) string {
	t.Helper()
	return encode(t, map[string]any{"type": "user", "uuid": uuid, "timestamp": stamp, "message": map[string]any{"content": content}})
}

func assistantLine(t *testing.T, uuid string, blocks ...any) string {
	t.Helper()
	return encode(t, map[string]any{"type": "assistant", "uuid": uuid, "timestamp": stamp, "message": map[string]any{"content": blocks}})
}

func textBlock(text string) map[string]any {
	return map[string]any{"type": "text", "text": text}
}

func useLine(t *testing.T, id, name string, input map[string]any) string {
	t.Helper()
	return assistantLine(t, "a-"+id, map[string]any{"type": "tool_use", "id": id, "name": name, "input": input})
}

func resultLine(t *testing.T, id string, content any) string {
	t.Helper()
	return userLine(t, "r-"+id, []any{map[string]any{"type": "tool_result", "tool_use_id": id, "content": content}})
}

func read(t *testing.T, known []string, lines ...string) Extract {
	t.Helper()
	extractor, err := New(known)
	require.NoError(t, err)
	got, err := extractor.Read(strings.NewReader(strings.Join(lines, "\n") + "\n"))
	require.NoError(t, err)
	return got
}

func texts(extract Extract) []string {
	out := make([]string, 0, len(extract.Entries))
	for _, e := range extract.Entries {
		out = append(out, e.Text)
	}
	return out
}

func assertSensitiveOutput(t *testing.T, command string) {
	t.Helper()
	got := read(t, nil, useLine(t, "1", "Bash", map[string]any{"command": command}), resultLine(t, "1", "some output"))

	assert.Equal(t, []string{command}, texts(got))
	assert.Equal(t, 1, got.Stats.DroppedSensitive)
}

func assertPlainOutput(t *testing.T, command string) {
	t.Helper()
	got := read(t, nil, useLine(t, "1", "Bash", map[string]any{"command": command}), resultLine(t, "1", "some output"))

	assert.Equal(t, []string{command, "some output"}, texts(got))
	assert.Zero(t, got.Stats.DroppedSensitive)
}

func TestRead(t *testing.T) {
	password := "Zq8vN3kL" + "p2Xr7Tb9"

	t.Run("maps user, assistant, tool call and tool output records in order", func(t *testing.T) {
		got := read(t, nil,
			userLine(t, "u1", "hello"),
			assistantLine(t, "a1", map[string]any{"type": "thinking", "thinking": "hidden"}, textBlock("hi alice")),
			useLine(t, "t1", "Bash", map[string]any{"command": "ls alpha-project", "description": "list"}),
			resultLine(t, "t1", []any{textBlock("one"), map[string]any{"type": "image"}, textBlock("two")}),
		)

		at, err := time.Parse(time.RFC3339, stamp)
		require.NoError(t, err)
		assert.Equal(t, []Entry{
			{Time: at, Kind: KindUser, Text: "hello"},
			{Time: at, Kind: KindAssistant, Text: "hi alice"},
			{Time: at, Kind: KindToolCall, Tool: "Bash", Text: "ls alpha-project"},
			{Time: at, Kind: KindToolOutput, Tool: "Bash", Text: "one\ntwo"},
		}, got.Entries)
		assert.Equal(t, Stats{Entries: 4}, got.Stats)
	})

	t.Run("takes user text blocks", func(t *testing.T) {
		got := read(t, nil, userLine(t, "u1", []any{textBlock("first"), textBlock("second")}))

		assert.Equal(t, []string{"first", "second"}, texts(got))
	})

	t.Run("lists tool input fields sorted by name without a command", func(t *testing.T) {
		got := read(t, nil, useLine(t, "1", "Edit", map[string]any{"new": "b c", "count": 2, "all": []any{"x", true}}))

		assert.Equal(t, []string{"all: [\"x\",true]\ncount: 2\nnew: b c"}, texts(got))
	})

	t.Run("skips empty tool results", func(t *testing.T) {
		got := read(t, nil, useLine(t, "1", "Bash", map[string]any{"command": "true"}), resultLine(t, "1", ""))

		assert.Equal(t, []string{"true"}, texts(got))
		assert.Zero(t, got.Stats.DroppedSensitive)
	})

	t.Run("skips meta user records", func(t *testing.T) {
		line := encode(t, map[string]any{"type": "user", "isMeta": true, "timestamp": stamp, "message": map[string]any{"content": "meta"}})

		assert.Empty(t, read(t, nil, line).Entries)
	})

	t.Run("ignores api-request-blob and other types", func(t *testing.T) {
		blob := encode(t, map[string]any{"type": "api-request-blob", "timestamp": stamp, "message": map[string]any{"content": "repeated"}})
		summary := encode(t, map[string]any{"type": "summary", "timestamp": stamp, "message": map[string]any{"content": "summary"}})

		assert.Empty(t, read(t, nil, blob, summary).Entries)
	})

	t.Run("removes system reminders", func(t *testing.T) {
		got := read(t, nil,
			userLine(t, "u1", "<system-reminder>\nnoise\n</system-reminder>\nkeep<system-reminder>more</system-reminder>"),
			userLine(t, "u2", "<system-reminder>only</system-reminder>"),
		)

		assert.Equal(t, []string{"keep"}, texts(got))
	})

	t.Run("skips injected user text", func(t *testing.T) {
		got := read(t, nil,
			userLine(t, "u1", "<task-notification>x"),
			userLine(t, "u2", "<agent-message from=\"b\">x"),
			userLine(t, "u3", "<command-name>/clear</command-name>"),
			userLine(t, "u4", "<local-command-stdout>x"),
			userLine(t, "u5", "<bash-stdout>x"),
			userLine(t, "u6", "<bash-stderr>x"),
		)

		assert.Empty(t, got.Entries)
	})

	t.Run("takes a queued human message", func(t *testing.T) {
		plain := encode(t, map[string]any{"type": "attachment", "uuid": "q1", "timestamp": stamp, "attachment": map[string]any{"type": "queued_command", "prompt": "also this", "origin": map[string]any{"kind": "human"}}})
		blocks := encode(t, map[string]any{"type": "attachment", "uuid": "q2", "timestamp": stamp, "attachment": map[string]any{"type": "queued_command", "prompt": []any{textBlock("and"), textBlock("that")}, "origin": map[string]any{"kind": "human"}}})

		got := read(t, nil, plain, blocks)

		assert.Equal(t, []string{"also this", "and\nthat"}, texts(got))
		assert.Equal(t, KindUser, got.Entries[0].Kind)
	})

	t.Run("skips queued messages not from a human", func(t *testing.T) {
		line := encode(t, map[string]any{"type": "attachment", "timestamp": stamp, "attachment": map[string]any{"type": "queued_command", "prompt": "done", "origin": map[string]any{"kind": "task"}}})

		assert.Empty(t, read(t, nil, line).Entries)
	})

	t.Run("emits each uuid once", func(t *testing.T) {
		got := read(t, nil, userLine(t, "u1", "once"), userLine(t, "u1", "once"))

		assert.Equal(t, []string{"once"}, texts(got))
	})

	t.Run("skips invalid, timestampless and oversize lines", func(t *testing.T) {
		got := read(t, nil,
			userLine(t, "u1", "before"),
			"{not json",
			`{"type":"user","message":{"content":"no time"}}`,
			userLine(t, "u2", strings.Repeat("x", jsonl.MaxLineBytes)),
			userLine(t, "u3", "after"),
		)

		assert.Equal(t, []string{"before", "after"}, texts(got))
	})

	t.Run("reuses an extractor without carrying state", func(t *testing.T) {
		extractor, err := New(nil)
		require.NoError(t, err)
		first := useLine(t, "1", "Bash", map[string]any{"command": "ls"}) + "\n"
		second := resultLine(t, "1", "output") + "\n" + userLine(t, "a-1", "same uuid") + "\n"

		_, err = extractor.Read(strings.NewReader(first))
		require.NoError(t, err)
		got, err := extractor.Read(strings.NewReader(second))
		require.NoError(t, err)

		assert.Equal(t, []string{"same uuid"}, texts(got))
		assert.Equal(t, Stats{Entries: 1, DroppedSensitive: 1}, got.Stats)
	})

	t.Run("drops output of an unknown tool call", func(t *testing.T) {
		got := read(t, nil, resultLine(t, "missing", "output"))

		assert.Empty(t, got.Entries)
		assert.Equal(t, 1, got.Stats.DroppedSensitive)
	})

	t.Run("drops kubectl secret output and keeps the call", func(t *testing.T) {
		assertSensitiveOutput(t, "kubectl get secret -n alpha-project db -o yaml")
	})

	t.Run("drops kubectl secrets output with leading output flag", func(t *testing.T) {
		assertSensitiveOutput(t, "kubectl --output=json get secrets")
	})

	t.Run("drops secret output of a kubectl shell alias", func(t *testing.T) {
		assertSensitiveOutput(t, "kc -n alpha-project get secret db -o yaml")
	})

	t.Run("drops secret output when listed with other kinds", func(t *testing.T) {
		assertSensitiveOutput(t, "kubectl get configmap,secret -o yaml")
	})

	t.Run("keeps kubectl secret listing", func(t *testing.T) {
		assertPlainOutput(t, "kubectl get secrets")
	})

	t.Run("drops vault output", func(t *testing.T) {
		assertSensitiveOutput(t, "cd /x && bao kv get kv/alpha-project")
	})

	t.Run("drops secret helper output", func(t *testing.T) {
		assertSensitiveOutput(t, "get-secret alpha")
	})

	t.Run("drops secret-tool output", func(t *testing.T) {
		assertSensitiveOutput(t, "secret-tool lookup a b")
	})

	t.Run("drops printenv output", func(t *testing.T) {
		assertSensitiveOutput(t, "printenv HOME")
	})

	t.Run("drops bare env output", func(t *testing.T) {
		assertSensitiveOutput(t, "env")
	})

	t.Run("drops piped env output", func(t *testing.T) {
		assertSensitiveOutput(t, "docker exec app env | sort")
	})

	t.Run("keeps env used to set a variable", func(t *testing.T) {
		assertPlainOutput(t, "env LANG=C sort file")
	})

	t.Run("drops output of reading an env file", func(t *testing.T) {
		assertSensitiveOutput(t, "true; grep -E 'a|b' deploy/.env.local")
	})

	t.Run("keeps output of reading an example env file", func(t *testing.T) {
		assertPlainOutput(t, "cat .env.example")
	})

	t.Run("drops sops decrypt output", func(t *testing.T) {
		assertSensitiveOutput(t, "sops --decrypt values.yaml")
	})

	t.Run("drops openssl key output", func(t *testing.T) {
		assertSensitiveOutput(t, "openssl rand -hex 32")
	})

	t.Run("drops base64 decode output", func(t *testing.T) {
		assertSensitiveOutput(t, "echo abc | base64 -d")
	})

	t.Run("drops age key output", func(t *testing.T) {
		assertSensitiveOutput(t, "age-keygen")
	})

	t.Run("drops gh token output", func(t *testing.T) {
		assertSensitiveOutput(t, "gh auth token")
	})

	t.Run("drops docker inspect output", func(t *testing.T) {
		assertSensitiveOutput(t, "docker inspect app")
	})

	t.Run("drops compose config output", func(t *testing.T) {
		assertSensitiveOutput(t, "docker compose -f compose.yaml config")
	})

	t.Run("drops a write to an env file entirely", func(t *testing.T) {
		got := read(t, nil, useLine(t, "1", "Write", map[string]any{"file_path": "/x/.env", "content": "A=1"}), resultLine(t, "1", "written"))

		assert.Empty(t, got.Entries)
		assert.Equal(t, 2, got.Stats.DroppedSensitive)
	})

	t.Run("keeps a write to an example env file", func(t *testing.T) {
		got := read(t, nil, useLine(t, "1", "Write", map[string]any{"file_path": "/x/.env.example", "content": "A=1"}))

		assert.Len(t, got.Entries, 1)
	})

	t.Run("drops a search in a key file", func(t *testing.T) {
		got := read(t, nil, useLine(t, "1", "Grep", map[string]any{"path": "certs/tls.key", "pattern": "A"}))

		assert.Empty(t, got.Entries)
	})

	t.Run("drops a notebook secret file", func(t *testing.T) {
		got := read(t, nil, useLine(t, "1", "NotebookEdit", map[string]any{"notebook_path": "/home/alice/.ssh/id_ed25519"}))

		assert.Empty(t, got.Entries)
	})

	t.Run("keeps a public ssh key", func(t *testing.T) {
		got := read(t, nil, useLine(t, "1", "Read", map[string]any{"file_path": "/home/alice/.ssh/id_ed25519.pub"}))

		assert.Len(t, got.Entries, 1)
	})

	t.Run("replaces known values longest first", func(t *testing.T) {
		long := "orchid-" + "lantern-meadow"
		short := "orchid-" + "lantern"

		got := read(t, []string{short, "  " + long + "\n"}, userLine(t, "u1", "a "+long+" b "+short))

		assert.Equal(t, []string{"a " + githook.RedactedMarker + " b " + githook.RedactedMarker}, texts(got))
		assert.Equal(t, 1, got.Stats.Redacted)
	})

	t.Run("ignores short known values", func(t *testing.T) {
		got := read(t, []string{" alice  "}, userLine(t, "u1", "alice"))

		assert.Equal(t, []string{"alice"}, texts(got))
		assert.Zero(t, got.Stats.Redacted)
	})

	t.Run("redacts patterns", func(t *testing.T) {
		got := read(t, nil, userLine(t, "u1", "password: "+password))

		assert.Equal(t, []string{"password: " + githook.RedactedMarker}, texts(got))
		assert.Equal(t, 1, got.Stats.Redacted)
	})

	t.Run("drops an entry gitleaks still flags", func(t *testing.T) {
		leftover := "shp" + "at_" + "9f3a1c7e5b2d8046" + "c1e7a9f4b6d20385"

		got := read(t, nil, userLine(t, "u1", "use "+leftover+" now"))

		assert.Empty(t, got.Entries)
		assert.Equal(t, Stats{DroppedSuspicious: 1}, got.Stats)
	})

	t.Run("cuts long text on rune boundaries after counting", func(t *testing.T) {
		text := strings.Repeat("é", 2500) + strings.Repeat("m", 700) + strings.Repeat("ü", 1500)

		got := read(t, nil, userLine(t, "u1", text))

		require.Len(t, got.Entries, 1)
		assert.Equal(t, 700, got.Entries[0].Cut)
		assert.Equal(t, strings.Repeat("é", 2500)+"\n[... 700 characters cut ...]\n"+strings.Repeat("ü", 1500), got.Entries[0].Text)
		assert.True(t, utf8.ValidString(got.Entries[0].Text))
	})

	t.Run("redacts a secret straddling the cut point before cutting", func(t *testing.T) {
		text := strings.Repeat("a ", 1240) + "password: " + password + strings.Repeat(" b", 3000)

		got := read(t, nil, userLine(t, "u1", text))

		require.Len(t, got.Entries, 1)
		assert.Positive(t, got.Entries[0].Cut)
		assert.NotContains(t, got.Entries[0].Text, password[:8])
	})

	t.Run("removes a known value straddling the cut point", func(t *testing.T) {
		known := "orchid-" + "lantern-meadow"
		text := strings.Repeat("a ", 1246) + known + strings.Repeat(" b", 3000)

		got := read(t, []string{known}, userLine(t, "u1", text))

		require.Len(t, got.Entries, 1)
		assert.NotContains(t, got.Entries[0].Text, "orchid")
	})
}
