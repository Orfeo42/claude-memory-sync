package sessionextract

import (
	"bytes"
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	recordUser       = "user"
	recordAssistant  = "assistant"
	recordAttachment = "attachment"
	blockText        = "text"
	blockToolUse     = "tool_use"
	blockToolResult  = "tool_result"
	queuedCommand    = "queued_command"
	originHuman      = "human"
	inputCommand     = "command"
)

var (
	systemReminderPattern = regexp.MustCompile(`(?s)<system-reminder>.*?</system-reminder>`)
	injectedTextPattern   = regexp.MustCompile(`^(?:<task-notification>|<agent-message|<command-|<local-command-|<bash-stdout>|<bash-stderr>)`)
)

type session struct {
	extractor *Extractor
	result    Extract
	seen      map[string]bool
	calls     map[string]toolCall
}

type toolCall struct {
	name      string
	sensitive bool
}

type header struct {
	Type      string `json:"type"`
	UUID      string `json:"uuid"`
	Timestamp string `json:"timestamp"`
	IsMeta    bool   `json:"isMeta"`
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
		return
	}
	switch head.Type {
	case recordUser, recordAssistant, recordAttachment:
	default:
		return
	}
	at, err := time.Parse(time.RFC3339, head.Timestamp)
	if err != nil || s.seen[head.UUID] {
		return
	}
	if head.UUID != "" {
		s.seen[head.UUID] = true
	}

	switch {
	case head.Type == recordAttachment:
		s.handleAttachment(line, at)
	case head.Type == recordAssistant:
		s.handleAssistant(line, at)
	case !head.IsMeta:
		s.handleUser(line, at)
	}
}

func messageBlocks(line []byte) []block {
	var record struct {
		Message struct {
			Content json.RawMessage `json:"content"`
		} `json:"message"`
	}
	if err := json.Unmarshal(line, &record); err != nil {
		return nil
	}
	return contentBlocks(record.Message.Content)
}

func contentBlocks(raw json.RawMessage) []block {
	if text, ok := stringValue(raw); ok {
		return []block{{Type: blockText, Text: text}}
	}
	var blocks []block
	if err := json.Unmarshal(raw, &blocks); err != nil {
		return nil
	}
	return blocks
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

func (s *session) handleUser(line []byte, at time.Time) {
	for _, b := range messageBlocks(line) {
		switch b.Type {
		case blockText:
			s.addUser(at, b.Text)
		case blockToolResult:
			s.addToolOutput(at, b)
		}
	}
}

func (s *session) handleAssistant(line []byte, at time.Time) {
	for _, b := range messageBlocks(line) {
		switch b.Type {
		case blockText:
			if strings.TrimSpace(b.Text) != "" {
				s.add(Entry{Time: at, Kind: KindAssistant, Text: b.Text})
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
		return
	}
	attachment := record.Attachment
	if attachment.Type != queuedCommand || attachment.Origin.Kind != originHuman {
		return
	}
	s.addUser(at, joinText(contentBlocks(attachment.Prompt)))
}

func (s *session) addUser(at time.Time, text string) {
	text = strings.TrimSpace(systemReminderPattern.ReplaceAllLiteralString(text, ""))
	if text == "" || injectedTextPattern.MatchString(text) {
		return
	}
	s.add(Entry{Time: at, Kind: KindUser, Text: text})
}

func (s *session) addToolOutput(at time.Time, b block) {
	text := joinText(contentBlocks(b.Content))
	if text == "" {
		return
	}
	call, known := s.calls[b.ToolUseID]
	if !known || call.sensitive {
		s.result.Stats.DroppedSensitive++
		return
	}
	s.add(Entry{Time: at, Kind: KindToolOutput, Tool: call.name, Text: text})
}

func (s *session) addToolCall(at time.Time, b block) {
	var input map[string]json.RawMessage
	if err := json.Unmarshal(b.Input, &input); err != nil {
		input = nil
	}
	command, hasCommand := stringValue(input[inputCommand])
	filePath, _ := stringValue(input["file_path"])
	searchPath, _ := stringValue(input["path"])
	notebookPath, _ := stringValue(input["notebook_path"])
	secretFile := isSecretFile(filePath) || isSecretFile(searchPath) || isSecretFile(notebookPath)

	if b.ID != "" {
		s.calls[b.ID] = toolCall{name: b.Name, sensitive: secretFile || printsSecrets(command)}
	}
	if secretFile {
		s.result.Stats.DroppedSensitive++
		return
	}
	text := command
	if !hasCommand {
		text = inputText(input)
	}
	s.add(Entry{Time: at, Kind: KindToolCall, Tool: b.Name, Text: text})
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
