package sessionextract

import (
	"strconv"
	"strings"

	"claude-memory-sync/internal/githook"
)

const (
	maxTextRunes = 4000
	headRunes    = 2500
	tailRunes    = maxTextRunes - headRunes
)

func (s *session) add(entry Entry) {
	original := entry.Text
	for _, secret := range s.extractor.knownSecrets {
		entry.Text = strings.ReplaceAll(entry.Text, secret, githook.RedactedMarker)
	}
	entry.Text = string(githook.RedactStrict([]byte(entry.Text)))
	redacted := entry.Text != original

	for _, finding := range s.extractor.detector.DetectString(entry.Text) {
		if !strings.Contains(finding.Secret, githook.RedactedMarker) {
			s.result.Stats.DroppedSuspicious++
			return
		}
	}
	if redacted {
		s.result.Stats.Redacted++
	}

	if runes := []rune(entry.Text); len(runes) > maxTextRunes {
		entry.Cut = len(runes) - maxTextRunes
		entry.Text = string(runes[:headRunes]) +
			"\n[... " + strconv.Itoa(entry.Cut) + " characters cut ...]\n" +
			string(runes[len(runes)-tailRunes:])
	}
	s.result.Entries = append(s.result.Entries, entry)
}
