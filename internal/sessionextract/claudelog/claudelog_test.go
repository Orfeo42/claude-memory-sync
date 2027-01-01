package claudelog_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/jsonl"
	"claude-memory-sync/internal/sessionextract"
	"claude-memory-sync/internal/sessionextract/claudelog"
)

const stamp = "2026-12-01T10:00:00.000Z"

type recorder struct {
	events []sessionextract.Event
	skips  []sessionextract.SkipReason
}

func (r *recorder) Event(event sessionextract.Event) {
	r.events = append(r.events, event)
}

func (r *recorder) Skip(reason sessionextract.SkipReason) {
	r.skips = append(r.skips, reason)
}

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

func read(t *testing.T, lines ...string) recorder {
	t.Helper()
	got := recorder{}
	require.NoError(t, claudelog.New("-home-alice").Read(strings.NewReader(strings.Join(lines, "\n")+"\n"), &got))
	return got
}

func texts(got recorder) []string {
	out := make([]string, 0, len(got.events))
	for _, event := range got.events {
		out = append(out, event.Text)
	}
	return out
}

func offsetAfter(lines ...string) int64 {
	return int64(len(strings.Join(lines, "\n") + "\n"))
}

func offsets(got recorder) []int64 {
	out := make([]int64, 0, len(got.events))
	for _, event := range got.events {
		out = append(out, event.Offset)
	}
	return out
}

func stampTime(t *testing.T) time.Time {
	t.Helper()
	at, err := time.Parse(time.RFC3339, stamp)
	require.NoError(t, err)
	return at
}

func TestTool(t *testing.T) {
	t.Run("names claude", func(t *testing.T) {
		assert.Equal(t, claudelog.Tool, claudelog.New("-home-alice").Tool())
	})
}

func TestRead(t *testing.T) {
	t.Run("maps user, assistant, tool call and tool output records in order", func(t *testing.T) {
		lines := []string{
			userLine(t, "u1", "hello"),
			assistantLine(t, "a1", map[string]any{"type": "thinking", "thinking": "hidden"}, textBlock("hi alice")),
			useLine(t, "t1", "Bash", map[string]any{"command": "ls alpha-project", "description": "list"}),
			resultLine(t, "t1", []any{textBlock("one"), map[string]any{"type": "image"}, textBlock("two")}),
		}
		got := read(t, lines...)

		at := stampTime(t)
		assert.Equal(t, []sessionextract.Event{
			{Time: at, Kind: sessionextract.KindUser, Text: "hello"},
			{Time: at, Kind: sessionextract.KindAssistant, Text: "hi alice", Offset: offsetAfter(lines[:1]...)},
			{Time: at, Kind: sessionextract.KindToolCall, Tool: sessionextract.ToolShell, CallID: "t1", Command: "ls alpha-project", Paths: []string{}, Text: "ls alpha-project", Offset: offsetAfter(lines[:2]...)},
			{Time: at, Kind: sessionextract.KindToolOutput, CallID: "t1", Text: "one\ntwo", Offset: offsetAfter(lines[:3]...)},
		}, got.events)
		assert.Empty(t, got.skips)
	})

	t.Run("counts skipped, ignored and oversize lines into the offset", func(t *testing.T) {
		lines := []string{
			userLine(t, "u1", "first"),
			"{not json",
			`{"type":"summary"}`,
			userLine(t, "u2", strings.Repeat("x", jsonl.MaxLineBytes)),
			userLine(t, "u1", "first"),
			userLine(t, "u3", "last"),
		}

		got := read(t, lines...)

		assert.Equal(t, []int64{0, offsetAfter(lines[:5]...)}, offsets(got))
	})

	t.Run("gives every event of a line the offset of the line", func(t *testing.T) {
		first := userLine(t, "u1", "first")

		got := read(t, first, assistantLine(t, "a1", textBlock("one"), textBlock("two")))

		assert.Equal(t, []int64{0, offsetAfter(first), offsetAfter(first)}, offsets(got))
	})

	t.Run("gives a queued message the offset of its line", func(t *testing.T) {
		first := userLine(t, "u1", "first")
		queued := encode(t, map[string]any{"type": "attachment", "uuid": "q1", "timestamp": stamp, "attachment": map[string]any{"type": "queued_command", "prompt": "also this", "origin": map[string]any{"kind": "human"}}})

		got := read(t, first, queued)

		assert.Equal(t, []int64{0, offsetAfter(first)}, offsets(got))
	})

	t.Run("keeps the name of another tool", func(t *testing.T) {
		got := read(t, useLine(t, "1", "Read", map[string]any{"file_path": "/x/a"}))

		require.Len(t, got.events, 1)
		assert.Equal(t, "Read", got.events[0].Tool)
		assert.Empty(t, got.events[0].Command)
		assert.Equal(t, "file_path: /x/a", got.events[0].Text)
	})

	t.Run("takes the path fields of the input and no other", func(t *testing.T) {
		got := read(t, useLine(t, "1", "Grep", map[string]any{"glob": "d", "notebook_path": "c", "path": "b", "file_path": "a", "pattern": ".env"}))

		require.Len(t, got.events, 1)
		assert.Equal(t, []string{"a", "b", "c", "d"}, got.events[0].Paths)
	})

	t.Run("flags a failed output", func(t *testing.T) {
		got := read(t, userLine(t, "u1", []any{map[string]any{"type": "tool_result", "tool_use_id": "1", "content": "boom", "is_error": true}}))

		require.Len(t, got.events, 1)
		assert.True(t, got.events[0].Failed)
		assert.Equal(t, "boom", got.events[0].Text)
	})

	t.Run("strips the error tags around a tool output", func(t *testing.T) {
		got := read(t, resultLine(t, "1", "<tool_use_error>file not found</tool_use_error>\n<system-reminder>noise</system-reminder>"))

		assert.Equal(t, []string{"file not found"}, texts(got))
	})

	t.Run("keeps an error tag that does not surround the output", func(t *testing.T) {
		got := read(t, resultLine(t, "1", "grep found <tool_use_error> in a file"))

		assert.Equal(t, []string{"grep found <tool_use_error> in a file"}, texts(got))
	})

	t.Run("takes user text blocks", func(t *testing.T) {
		got := read(t, userLine(t, "u1", []any{textBlock("first"), textBlock("second")}))

		assert.Equal(t, []string{"first", "second"}, texts(got))
	})

	t.Run("lists tool input fields sorted by name without a command", func(t *testing.T) {
		got := read(t, useLine(t, "1", "Edit", map[string]any{"new": "b c", "count": 2, "all": []any{"x", true}}))

		assert.Equal(t, []string{"all: [\"x\",true]\ncount: 2\nnew: b c"}, texts(got))
	})

	t.Run("skips meta user records", func(t *testing.T) {
		line := encode(t, map[string]any{"type": "user", "isMeta": true, "timestamp": stamp, "message": map[string]any{"content": "meta"}})

		assert.Empty(t, read(t, line).events)
	})

	t.Run("skips compact summaries", func(t *testing.T) {
		line := encode(t, map[string]any{"type": "user", "isCompactSummary": true, "timestamp": stamp, "message": map[string]any{"content": "summary"}})

		assert.Empty(t, read(t, line).events)
	})

	t.Run("ignores api-request-blob and other types", func(t *testing.T) {
		blob := encode(t, map[string]any{"type": "api-request-blob", "timestamp": stamp, "message": map[string]any{"content": "repeated"}})
		summary := encode(t, map[string]any{"type": "summary", "timestamp": stamp, "message": map[string]any{"content": "summary"}})

		assert.Empty(t, read(t, blob, summary).events)
	})

	t.Run("removes system reminders", func(t *testing.T) {
		got := read(t,
			userLine(t, "u1", "<system-reminder>\nnoise\n</system-reminder>\nkeep<system-reminder>more</system-reminder>"),
			userLine(t, "u2", "<system-reminder>only</system-reminder>"),
		)

		assert.Equal(t, []string{"keep"}, texts(got))
	})

	t.Run("removes system reminders from tool output", func(t *testing.T) {
		got := read(t, resultLine(t, "1", "kept<system-reminder>noise</system-reminder>"))

		assert.Equal(t, []string{"kept"}, texts(got))
	})

	t.Run("skips injected user text", func(t *testing.T) {
		got := read(t,
			userLine(t, "u1", "<task-notification>x"),
			userLine(t, "u2", "<agent-message from=\"b\">x"),
			userLine(t, "u3", "<command-name>/clear</command-name>"),
			userLine(t, "u4", "<local-command-stdout>x"),
			userLine(t, "u5", "<bash-stdout>x"),
			userLine(t, "u6", "<bash-stderr>x"),
		)

		assert.Empty(t, got.events)
	})

	t.Run("keeps a slash command with arguments", func(t *testing.T) {
		got := read(t, userLine(t, "u1", "<command-message>review</command-message>\n<command-name>/review</command-name>\n<command-args>alpha-project</command-args>"))

		assert.Equal(t, []string{"/review alpha-project"}, texts(got))
	})

	t.Run("skips a slash command without arguments", func(t *testing.T) {
		got := read(t, userLine(t, "u1", "<command-name>/clear</command-name>\n<command-args></command-args>"))

		assert.Empty(t, got.events)
	})

	t.Run("takes a queued human message", func(t *testing.T) {
		plain := encode(t, map[string]any{"type": "attachment", "uuid": "q1", "timestamp": stamp, "attachment": map[string]any{"type": "queued_command", "prompt": "also this", "origin": map[string]any{"kind": "human"}}})
		blocks := encode(t, map[string]any{"type": "attachment", "uuid": "q2", "timestamp": stamp, "attachment": map[string]any{"type": "queued_command", "prompt": []any{textBlock("and"), textBlock("that")}, "origin": map[string]any{"kind": "human"}}})

		got := read(t, plain, blocks)

		assert.Equal(t, []string{"also this", "and\nthat"}, texts(got))
		assert.Equal(t, sessionextract.KindUser, got.events[0].Kind)
	})

	t.Run("skips queued messages not from a human", func(t *testing.T) {
		line := encode(t, map[string]any{"type": "attachment", "timestamp": stamp, "attachment": map[string]any{"type": "queued_command", "prompt": "done", "origin": map[string]any{"kind": "task"}}})

		assert.Empty(t, read(t, line).events)
	})

	t.Run("emits each uuid once", func(t *testing.T) {
		got := read(t, userLine(t, "u1", "once"), userLine(t, "u1", "once"))

		assert.Equal(t, []string{"once"}, texts(got))
	})

	t.Run("skips invalid, timestampless and oversize lines", func(t *testing.T) {
		got := read(t,
			userLine(t, "u1", "before"),
			"{not json",
			`{"type":"user","message":{"content":"no time"}}`,
			userLine(t, "u2", strings.Repeat("x", jsonl.MaxLineBytes)),
			userLine(t, "u3", "after"),
		)

		assert.Equal(t, []string{"before", "after"}, texts(got))
		assert.Equal(t, []sessionextract.SkipReason{sessionextract.SkipUnreadable, sessionextract.SkipUnreadable, sessionextract.SkipOversize}, got.skips)
	})

	t.Run("keeps the cause of a read failure", func(t *testing.T) {
		err := claudelog.New("-home-alice").Read(iotest.ErrReader(errors.New("disk gone")), &recorder{})

		require.ErrorIs(t, err, domain.ErrInternal)
		attrs := domain.ErrorAttrs(err)
		require.NotEmpty(t, attrs)
		assert.Equal(t, "disk gone", attrs[0].Value.String())
	})
}

func TestReadSkipped(t *testing.T) {
	unreadable := []sessionextract.SkipReason{sessionextract.SkipUnreadable}

	t.Run("counts an oversize line", func(t *testing.T) {
		got := read(t, userLine(t, "u1", strings.Repeat("x", jsonl.MaxLineBytes)))

		assert.Equal(t, []sessionextract.SkipReason{sessionextract.SkipOversize}, got.skips)
		assert.Empty(t, got.events)
	})

	t.Run("counts an unreadable header", func(t *testing.T) {
		assert.Equal(t, unreadable, read(t, "{not json").skips)
	})

	t.Run("counts an unreadable timestamp", func(t *testing.T) {
		assert.Equal(t, unreadable, read(t, `{"type":"user","message":{"content":"no time"}}`).skips)
	})

	t.Run("counts unreadable message content", func(t *testing.T) {
		assert.Equal(t, unreadable, read(t, userLine(t, "u1", 7)).skips)
	})

	t.Run("counts an unreadable message", func(t *testing.T) {
		assert.Equal(t, unreadable, read(t, `{"type":"assistant","timestamp":"`+stamp+`","message":7}`).skips)
	})

	t.Run("counts an unreadable queued prompt", func(t *testing.T) {
		line := encode(t, map[string]any{"type": "attachment", "timestamp": stamp, "attachment": map[string]any{"type": "queued_command", "prompt": 7, "origin": map[string]any{"kind": "human"}}})

		assert.Equal(t, unreadable, read(t, line).skips)
	})

	t.Run("does not count an ignored record type", func(t *testing.T) {
		assert.Empty(t, read(t, `{"type":"summary"}`).skips)
	})
}

func TestReadHeadless(t *testing.T) {
	line := func(t *testing.T, uuid, entrypoint, text string) string {
		t.Helper()
		return encode(t, map[string]any{"type": "user", "uuid": uuid, "timestamp": stamp, "entrypoint": entrypoint, "message": map[string]any{"content": text}})
	}

	t.Run("skips and counts headless records", func(t *testing.T) {
		got := read(t, line(t, "u1", "sdk-cli", "first"), line(t, "u2", "sdk-cli", "second"))

		assert.Empty(t, got.events)
		assert.Equal(t, []sessionextract.SkipReason{sessionextract.SkipHeadless, sessionextract.SkipHeadless}, got.skips)
	})

	t.Run("keeps the interactive records of a mixed log", func(t *testing.T) {
		got := read(t, line(t, "u1", "sdk-cli", "headless"), line(t, "u2", "cli", "typed"))

		assert.Equal(t, []string{"typed"}, texts(got))
		assert.Equal(t, []sessionextract.SkipReason{sessionextract.SkipHeadless}, got.skips)
	})

	t.Run("keeps a record without an entrypoint", func(t *testing.T) {
		got := read(t, userLine(t, "u1", "plain"))

		assert.Equal(t, []string{"plain"}, texts(got))
		assert.Empty(t, got.skips)
	})
}

func TestReadInterruption(t *testing.T) {
	t.Run("turns the interruption text into the neutral one", func(t *testing.T) {
		got := read(t, userLine(t, "u1", "[Request interrupted by user]"))

		assert.Equal(t, []string{sessionextract.InterruptionText}, texts(got))
	})

	t.Run("turns the tool use interruption text into the neutral one", func(t *testing.T) {
		got := read(t, userLine(t, "u1", []any{textBlock("[Request interrupted by user for tool use]")}))

		assert.Equal(t, []string{sessionextract.InterruptionText}, texts(got))
	})

	t.Run("keeps a longer text that starts with the same words", func(t *testing.T) {
		got := read(t, userLine(t, "u1", "[Request interrupted by user] why did you stop"))

		assert.Equal(t, []string{"[Request interrupted by user] why did you stop"}, texts(got))
	})
}
