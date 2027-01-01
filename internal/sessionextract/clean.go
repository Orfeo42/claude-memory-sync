package sessionextract

import (
	"strconv"
	"strings"

	"claude-memory-sync/internal/githook"
)

const (
	maxModelRunes    = 400_000
	headRunes        = 250_000
	tailRunes        = maxModelRunes - headRunes
	maxCallRunes     = 200
	gitleaksReason   = "gitleaks: "
	replacerPairSize = 2
)

func (s *session) add(entry Entry, call string) {
	cleaned, rule := s.extractor.clean(entry.Text)
	if rule != "" {
		s.result.Stats.DroppedSuspicious++
		s.drop(entry, gitleaksReason+rule, call)
		return
	}
	s.keep(entry, cleaned)
}

func (e *Extractor) clean(text string) (string, string) {
	strict := githook.RedactStrict([]byte(e.known.Replace(text)))
	cleaned := redactRandom(string(strict))
	for _, finding := range e.detector.DetectString(cleaned) {
		if !strings.Contains(finding.Secret, githook.RedactedMarker) {
			return "", finding.RuleID
		}
	}
	return cleaned, ""
}

func (e *Extractor) CleanEntry(entry Entry) (Entry, bool) {
	cleaned, rule := e.clean(entry.Text)
	if rule != "" {
		return Entry{}, false
	}
	entry.Text = cleaned
	return entry, true
}

func (s *session) drop(entry Entry, reason, call string) {
	cleaned, _ := s.extractor.clean(call)
	if runes := []rune(cleaned); len(runes) > maxCallRunes {
		cleaned = string(runes[:maxCallRunes])
	}
	s.result.Dropped = append(s.result.Dropped, Drop{
		Time:   entry.Time,
		Kind:   entry.Kind,
		Tool:   entry.Tool,
		Reason: reason,
		Call:   cleaned,
	})
}

func (s *session) keep(entry Entry, cleaned string) {
	if cleaned != entry.Text {
		s.result.Stats.Redacted++
	}
	entry.Text = cleaned
	s.result.Entries = append(s.result.Entries, entry)
}

func FitOneCall(text string) string {
	runes := []rune(text)
	if len(runes) <= maxModelRunes {
		return text
	}
	return string(runes[:headRunes]) +
		"\n[... " + strconv.Itoa(len(runes)-maxModelRunes) + " characters cut ...]\n" +
		string(runes[len(runes)-tailRunes:])
}
