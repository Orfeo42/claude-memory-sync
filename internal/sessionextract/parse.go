package sessionextract

import (
	"bytes"
	"cmp"
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"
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
)

var (
	systemReminderPattern = regexp.MustCompile(`(?s)<system-reminder>.*?</system-reminder>`)
	injectedTextPattern   = regexp.MustCompile(`^(?:<task-notification>|<agent-message|<local-command-|<bash-stdout>|<bash-stderr>)`)
	commandNamePattern    = regexp.MustCompile(`<command-name>/*([^<]*)</command-name>`)
	commandArgsPattern    = regexp.MustCompile(`(?s)<command-args>(.*?)</command-args>`)
)

type session struct {
	extractor *Extractor
	result    Extract
	seen      map[string]bool
	calls     map[string]toolCall
}

type toolCall struct {
	name   string
	reason string
	label  string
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
}

func (s *session) handleLine(line []byte) {
	var head header
	if err := json.Unmarshal(line, &head); err != nil {
		s.result.Stats.SkippedUnreadable++
		return
	}
	switch head.Type {
	case recordUser, recordAssistant, recordAttachment:
	default:
		return
	}
	if head.Entrypoint == entrypointHeadless {
		s.result.Stats.SkippedHeadless++
		return
	}
	at, err := time.Parse(time.RFC3339, head.Timestamp)
	if err != nil {
		s.result.Stats.SkippedUnreadable++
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

func (s *session) messageBlocks(line []byte) []block {
	var record struct {
		Message struct {
			Content json.RawMessage `json:"content"`
		} `json:"message"`
	}
	if err := json.Unmarshal(line, &record); err != nil {
		s.result.Stats.SkippedUnreadable++
		return nil
	}
	blocks, ok := contentBlocks(record.Message.Content)
	if !ok {
		s.result.Stats.SkippedUnreadable++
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

func (s *session) handleUser(line []byte, at time.Time, head header) {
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

func (s *session) handleAssistant(line []byte, at time.Time) {
	for _, b := range s.messageBlocks(line) {
		switch b.Type {
		case blockText:
			if strings.TrimSpace(b.Text) != "" {
				s.add(Entry{Time: at, Kind: KindAssistant, Text: b.Text}, "")
			}
		case blockToolUse:
			s.addToolCall(at, b)
		}
	}
}

func (s *session) handleAttachment(line []byte, at time.Time) {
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
		s.result.Stats.SkippedUnreadable++
		return
	}
	attachment := record.Attachment
	if attachment.Type != queuedCommand || attachment.Origin.Kind != originHuman {
		return
	}
	blocks, ok := contentBlocks(attachment.Prompt)
	if !ok {
		s.result.Stats.SkippedUnreadable++
	}
	s.addUser(at, joinText(blocks))
}

func (s *session) addUser(at time.Time, text string) {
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
	s.add(Entry{Time: at, Kind: KindUser, Text: text}, "")
}

func (s *session) addToolOutput(at time.Time, b block) {
	blocks, _ := contentBlocks(b.Content)
	text := systemReminderPattern.ReplaceAllLiteralString(joinText(blocks), "")
	if strings.TrimSpace(text) == "" {
		return
	}
	call, known := s.calls[b.ToolUseID]
	entry := Entry{Time: at, Kind: KindToolOutput, Tool: call.name, Text: text}
	if !known {
		call.reason = reasonUnknownCall
	}
	if call.reason == "" {
		s.add(entry, call.label)
		return
	}
	s.result.Stats.DroppedSensitive++
	s.drop(entry, call.reason, call.label)
}

func (s *session) addToolCall(at time.Time, b block) {
	var input map[string]json.RawMessage
	if err := json.Unmarshal(b.Input, &input); err != nil {
		input = nil
	}
	command, hasCommand := stringValue(input[inputCommand])
	paths := stringFields(input, "file_path", "path", "notebook_path", "glob")

	call := toolCall{name: b.Name, label: command, reason: secretReason(command, paths)}
	secretPath := ""
	if index := slices.IndexFunc(paths, namesSecretFile); index >= 0 {
		secretPath = paths[index]
	}
	if call.label == "" {
		call.label = cmp.Or(append([]string{secretPath}, paths...)...)
	}
	if b.ID != "" {
		s.calls[b.ID] = call
	}

	entry := Entry{Time: at, Kind: KindToolCall, Tool: b.Name, Text: command}
	if secretPath != "" {
		s.result.Stats.DroppedSensitive++
		s.drop(entry, reasonSecretFile, call.label)
		return
	}
	if !hasCommand {
		entry.Text = inputText(input)
	}
	s.add(entry, "")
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
