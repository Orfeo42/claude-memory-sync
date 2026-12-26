package sessionextract

import (
	"strconv"
	"strings"

	"claude-memory-sync/internal/githook"
)

const (
	maxTextRunes     = 4000
	headRunes        = 2500
	tailRunes        = maxTextRunes - headRunes
	maxCallRunes     = 200
	gitleaksReason   = "gitleaks: "
	replacerPairSize = 2
)

func (s *session) add(entry Entry, call string) {
	cleaned, rule := s.clean(entry.Text)
	if rule != "" {
		s.result.Stats.DroppedSuspicious++
		s.drop(entry, gitleaksReason+rule, call)
		return
	}
	s.keep(entry, cleaned)
}

func (s *session) clean(text string) (string, string) {
	strict := githook.RedactStrict([]byte(s.extractor.known.Replace(text)))
	cleaned := redactRandom(string(strict))
	for _, finding := range s.extractor.detector.DetectString(cleaned) {
		if !strings.Contains(finding.Secret, githook.RedactedMarker) {
			return "", finding.RuleID
		}
	}
	return cleaned, ""
}

func (s *session) drop(entry Entry, reason, call string) {
	cleaned, _ := s.clean(call)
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
	if runes := []rune(cleaned); len(runes) > maxTextRunes {
		entry.Cut = len(runes) - maxTextRunes
		entry.Text = string(runes[:headRunes]) +
			"\n[... " + strconv.Itoa(entry.Cut) + " characters cut ...]\n" +
			string(runes[len(runes)-tailRunes:])
	}
	s.result.Entries = append(s.result.Entries, entry)
}
