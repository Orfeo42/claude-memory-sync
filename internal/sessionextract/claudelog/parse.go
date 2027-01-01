package claudelog

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/jsonl"
	"claude-memory-sync/internal/sessionextract"
)

const (
	recordUser         = "user"
	recordAssistant    = "assistant"
	recordAttachment   = "attachment"
	blockText          = "text"
	blockToolUse       = "tool_use"
	blockToolResult    = "tool_result"
	queuedCommand      = "queued_command"
	originHuman        = "human"
	entrypointHeadless = "sdk-cli"
	inputCommand       = "command"
	commandTagPrefix   = "<command-"
	shellTool          = "Bash"
	errorTagOpen       = "<tool_use_error>"
	errorTagClose      = "</tool_use_error>"

	interruption        = "[Request interrupted by user]"
	interruptionOfTools = "[Request interrupted by user for tool use]"
)

var (
	systemReminderPattern = regexp.MustCompile(`(?s)<system-reminder>.*?</system-reminder>`)
	injectedTextPattern   = regexp.MustCompile(`^(?:<task-notification>|<agent-message|<local-command-|<bash-stdout>|<bash-stderr>)`)
	commandNamePattern    = regexp.MustCompile(`<command-name>/*([^<]*)</command-name>`)
	commandArgsPattern    = regexp.MustCompile(`(?s)<command-args>(.*?)</command-args>`)
)

type scan struct {
	sink   sessionextract.Sink
	seen   map[string]bool
	offset int64
	next   int64
}

type header struct {
	Type      string `json:"type"`
	UUID      string `json:"uuid"`
	Timestamp string `json:"timestamp"`
	IsMeta    bool   `json:"isMeta"`

	Entrypoint string `json:"entrypoint"`

	IsCompactSummary bool `json:"isCompactSummary"`
}

type block struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	ToolUseID string          `json:"tool_use_id"`
	Input     json.RawMessage `json:"input"`
	Content   json.RawMessage `json:"content"`
	IsError   bool            `json:"is_error"`
}

func (r Reader) Read(source io.Reader, sink sessionextract.Sink) error {
	s := &scan{sink: sink, seen: map[string]bool{}}
	lines := jsonl.NewReader(source)
	for {
		err := lines.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return domain.Error(domain.ErrInternal, "read session log failed", slog.String("cause", err.Error()))
		}
		s.offset = s.next
		s.next += lines.Consumed()
		if lines.Oversize() {
			sink.Skip(sessionextract.SkipOversize)
			continue
		}
		s.handleLine(lines.Line())
	}
}

func (s *scan) handleLine(line []byte) {
	var head header
	if err := json.Unmarshal(line, &head); err != nil {
		s.sink.Skip(sessionextract.SkipUnreadable)
		return
	}
	switch head.Type {
	case recordUser, recordAssistant, recordAttachment:
	default:
		return
	}
	if head.Entrypoint == entrypointHeadless {
		s.sink.Skip(sessionextract.SkipHeadless)
		return
	}
	at, err := time.Parse(time.RFC3339, head.Timestamp)
	if err != nil {
		s.sink.Skip(sessionextract.SkipUnreadable)
		return
	}
	if s.seen[head.UUID] {
		return
	}
	s.seen[head.UUID] = head.UUID != ""

	switch head.Type {
	case recordAttachment:
		s.handleAttachment(line, at)
	case recordAssistant:
		s.handleAssistant(line, at)
	default:
		s.handleUser(line, at, head)
	}
}

func (s *scan) messageBlocks(line []byte) []block {
	var record struct {
		Message struct {
			Content json.RawMessage `json:"content"`
		} `json:"message"`
	}
	if err := json.Unmarshal(line, &record); err != nil {
		s.sink.Skip(sessionextract.SkipUnreadable)
		return nil
	}
	blocks, ok := contentBlocks(record.Message.Content)
	if !ok {
		s.sink.Skip(sessionextract.SkipUnreadable)
	}
	return blocks
}

func contentBlocks(raw json.RawMessage) ([]block, bool) {
	if text, ok := stringValue(raw); ok {
		return []block{{Type: blockText, Text: text}}, true
	}
	var blocks []block
	if err := json.Unmarshal(raw, &blocks); err != nil {
		return nil, false
	}
	return blocks, true
}

func joinText(blocks []block) string {
	texts := make([]string, 0, len(blocks))
	for _, b := range blocks {
		if b.Type == blockText {
			texts = append(texts, b.Text)
		}
	}
	return strings.Join(texts, "\n")
}

func stringValue(raw json.RawMessage) (string, bool) {
	if !bytes.HasPrefix(raw, []byte(`"`)) {
		return "", false
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", false
	}
	return value, true
}

func (s *scan) handleUser(line []byte, at time.Time, head header) {
	if head.IsMeta || head.IsCompactSummary {
		return
	}
	for _, b := range s.messageBlocks(line) {
		switch b.Type {
		case blockText:
			s.addUser(at, b.Text)
		case blockToolResult:
			s.addToolOutput(at, b)
		}
	}
}

func (s *scan) handleAssistant(line []byte, at time.Time) {
	for _, b := range s.messageBlocks(line) {
		switch b.Type {
		case blockText:
			if strings.TrimSpace(b.Text) != "" {
				s.sink.Event(sessionextract.Event{Time: at, Kind: sessionextract.KindAssistant, Text: b.Text, Offset: s.offset})
			}
		case blockToolUse:
			s.addToolCall(at, b)
		}
	}
}

func (s *scan) handleAttachment(line []byte, at time.Time) {
	var record struct {
		Attachment struct {
			Type   string          `json:"type"`
			Prompt json.RawMessage `json:"prompt"`
			Origin struct {
				Kind string `json:"kind"`
			} `json:"origin"`
		} `json:"attachment"`
	}
	if err := json.Unmarshal(line, &record); err != nil {
		s.sink.Skip(sessionextract.SkipUnreadable)
		return
	}
	attachment := record.Attachment
	if attachment.Type != queuedCommand || attachment.Origin.Kind != originHuman {
		return
	}
	blocks, ok := contentBlocks(attachment.Prompt)
	if !ok {
		s.sink.Skip(sessionextract.SkipUnreadable)
	}
	s.addUser(at, joinText(blocks))
}

func (s *scan) addUser(at time.Time, text string) {
	text = strings.TrimSpace(systemReminderPattern.ReplaceAllLiteralString(text, ""))
	if strings.HasPrefix(text, commandTagPrefix) {
		name := commandNamePattern.FindStringSubmatch(text)
		args := commandArgsPattern.FindStringSubmatch(text)
		if name == nil || args == nil || strings.TrimSpace(args[1]) == "" {
			return
		}
		text = "/" + name[1] + " " + strings.TrimSpace(args[1])
	}
	if text == "" || injectedTextPattern.MatchString(text) {
		return
	}
	if text == interruption || text == interruptionOfTools {
		text = sessionextract.InterruptionText
	}
	s.sink.Event(sessionextract.Event{Time: at, Kind: sessionextract.KindUser, Text: text, Offset: s.offset})
}

func (s *scan) addToolOutput(at time.Time, b block) {
	blocks, _ := contentBlocks(b.Content)
	text := systemReminderPattern.ReplaceAllLiteralString(joinText(blocks), "")
	if tagged, opened := strings.CutPrefix(strings.TrimSpace(text), errorTagOpen); opened {
		if inner, closed := strings.CutSuffix(tagged, errorTagClose); closed {
			text = inner
		}
	}
	s.sink.Event(sessionextract.Event{Time: at, Kind: sessionextract.KindToolOutput, CallID: b.ToolUseID, Text: text, Failed: b.IsError, Offset: s.offset})
}

func (s *scan) addToolCall(at time.Time, b block) {
	var input map[string]json.RawMessage
	if err := json.Unmarshal(b.Input, &input); err != nil {
		input = nil
	}
	command, hasCommand := stringValue(input[inputCommand])
	event := sessionextract.Event{
		Time:    at,
		Kind:    sessionextract.KindToolCall,
		Tool:    b.Name,
		CallID:  b.ID,
		Command: command,
		Paths:   stringFields(input, "file_path", "path", "notebook_path", "glob"),
		Text:    command,
		Offset:  s.offset,
	}
	if b.Name == shellTool {
		event.Tool = sessionextract.ToolShell
	}
	if !hasCommand {
		event.Text = inputText(input)
	}
	s.sink.Event(event)
}

func stringFields(input map[string]json.RawMessage, names ...string) []string {
	values := make([]string, 0, len(names))
	for _, name := range names {
		if value, ok := stringValue(input[name]); ok && value != "" {
			values = append(values, value)
		}
	}
	return values
}

func inputText(input map[string]json.RawMessage) string {
	lines := make([]string, 0, len(input))
	for _, name := range slices.Sorted(maps.Keys(input)) {
		value, ok := stringValue(input[name])
		if !ok {
			var compact bytes.Buffer
			if err := json.Compact(&compact, input[name]); err != nil {
				continue
			}
			value = compact.String()
		}
		lines = append(lines, name+": "+value)
	}
	return strings.Join(lines, "\n")
}
