package sessionextract

import (
	"cmp"
	"slices"
	"strings"
)

type session struct {
	extractor *Extractor
	result    Extract
	calls     map[string]toolCall
	numbered  int
	from      int64
}

type toolCall struct {
	name   string
	reason string
	label  string
	number int
}

func (s *session) Event(event Event) {
	if event.Offset < s.from && event.Kind != KindToolCall {
		return
	}
	entry := Entry{Time: event.Time, Kind: event.Kind, Tool: event.Tool, Text: event.Text, Failed: event.Failed}
	switch event.Kind {
	case KindToolCall:
		s.addToolCall(entry, event)
	case KindToolOutput:
		s.addToolOutput(entry, event.CallID)
	default:
		s.add(entry, "")
	}
}

func (s *session) Skip(reason SkipReason) {
	switch reason {
	case SkipOversize:
		s.result.Stats.SkippedOversize++
	case SkipUnreadable:
		s.result.Stats.SkippedUnreadable++
	case SkipHeadless:
		s.result.Stats.SkippedHeadless++
	}
}

func (s *session) addToolOutput(entry Entry, callID string) {
	if strings.TrimSpace(entry.Text) == "" {
		return
	}
	call, known := s.calls[callID]
	entry.Tool = call.name
	entry.Call = call.number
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

func (s *session) addToolCall(entry Entry, event Event) {
	s.numbered++
	entry.Call = s.numbered
	call := toolCall{name: event.Tool, label: event.Command, reason: secretReason(event.Command, event.Paths), number: s.numbered}
	secretPath := ""
	if index := slices.IndexFunc(event.Paths, namesSecretFile); index >= 0 {
		secretPath = event.Paths[index]
	}
	if call.label == "" {
		call.label = cmp.Or(append([]string{secretPath}, event.Paths...)...)
	}
	if event.CallID != "" {
		s.calls[event.CallID] = call
	}
	if event.Offset < s.from {
		return
	}

	if secretPath != "" {
		s.result.Stats.DroppedSensitive++
		s.drop(entry, reasonSecretFile, call.label)
		return
	}
	s.add(entry, "")
}
