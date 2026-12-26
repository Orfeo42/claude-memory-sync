package sessionextract

import (
	"cmp"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"claude-memory-sync/internal/githook"
)

const (
	maxTextRunes     = 4000
	headRunes        = 2500
	tailRunes        = maxTextRunes - headRunes
	maxCallRunes     = 200
	minLearnedRunes  = 8
	gitleaksReason   = "gitleaks: "
	urlPrefix        = "http"
	wordJoiners      = "_-.:"
	pathSeparator    = "/"
	replacerPairSize = 2
)

var versionPattern = regexp.MustCompile(`^v?\d+\.\d+\.\d+(?:[-+][0-9A-Za-z.+-]+)?$`)

func (s *session) learn(text string) {
	for _, secret := range githook.StrictSecrets([]byte(text)) {
		value := strings.TrimSpace(string(secret))
		wordLike := !strings.ContainsFunc(value, func(r rune) bool { return !unicode.IsLetter(r) && !strings.ContainsRune(wordJoiners, r) })
		onlyDigits := strings.IndexFunc(value, func(r rune) bool { return !unicode.IsDigit(r) }) < 0
		plainPath := strings.Contains(value, pathSeparator) && !strings.ContainsFunc(value, unicode.IsDigit)
		if utf8.RuneCountInString(value) < minLearnedRunes || wordLike || onlyDigits || plainPath ||
			strings.HasPrefix(value, urlPrefix) || versionPattern.MatchString(value) {
			continue
		}
		s.learned[value] = true
	}
}

func (s *session) finish() {
	values := slices.AppendSeq(slices.Clone(s.extractor.knownSecrets), maps.Keys(s.learned))
	slices.SortFunc(values, func(a, b string) int { return cmp.Or(cmp.Compare(len(b), len(a)), cmp.Compare(a, b)) })
	pairs := make([]string, 0, replacerPairSize*len(values))
	for _, value := range slices.Compact(values) {
		pairs = append(pairs, value, githook.RedactedMarker)
	}
	replacer := strings.NewReplacer(pairs...)

	for _, item := range s.pending {
		if item.reason != "" {
			s.result.Stats.DroppedSensitive++
			s.drop(replacer, item)
			continue
		}
		cleaned, rule := s.clean(replacer, item.entry.Text)
		if rule != "" {
			s.result.Stats.DroppedSuspicious++
			item.reason = gitleaksReason + rule
			s.drop(replacer, item)
			continue
		}
		s.keep(item.entry, cleaned)
	}
	s.result.Stats.Entries = len(s.result.Entries)
}

func (s *session) clean(replacer *strings.Replacer, text string) (string, string) {
	cleaned := string(githook.RedactStrict([]byte(replacer.Replace(text))))
	for _, finding := range s.extractor.detector.DetectString(cleaned) {
		if !strings.Contains(finding.Secret, githook.RedactedMarker) {
			return "", finding.RuleID
		}
	}
	return cleaned, ""
}

func (s *session) drop(replacer *strings.Replacer, item pending) {
	call, _ := s.clean(replacer, item.call)
	if runes := []rune(call); len(runes) > maxCallRunes {
		call = string(runes[:maxCallRunes])
	}
	s.result.Dropped = append(s.result.Dropped, Drop{
		Time:   item.entry.Time,
		Kind:   item.entry.Kind,
		Tool:   item.entry.Tool,
		Reason: item.reason,
		Call:   call,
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
