package lessons

import (
	"regexp"
	"slices"
	"strings"
	"time"

	"claude-memory-sync/internal/sessionextract"
)

const (
	contextSentences = 1
	neighbourJoin    = " "
	gapJoin          = " [...] "
)

var (
	fencedCode  = regexp.MustCompile("(?s)```.*?(```|$)")
	sentenceEnd = regexp.MustCompile(`[.!?:]\s+`)
	signalWord  = regexp.MustCompile(`(?i)\b(because|root cause|cause|caused|causes|reason|turns out|instead|never|` +
		`always|must|cannot|can't|won't|doesn't|does not|didn't|wrong|mistake|unless|require|requires|rejected|` +
		`dropped|decided|rather than|prefer|avoid|workaround)\b`)
)

type timedPassage struct {
	at      time.Time
	passage Passage
}

func selectTimed(entries []sessionextract.Entry) []timedPassage {
	dialog := slices.DeleteFunc(slices.Clone(entries), func(entry sessionextract.Entry) bool {
		return entry.Kind != sessionextract.KindUser && entry.Kind != sessionextract.KindAssistant
	})
	var passages []timedPassage
	for i, entry := range dialog {
		if entry.Cut == 0 {
			entry.Text = sessionextract.Shorten(entry.Text)
		}
		passage := Passage{Category: CategoryUser, Text: strings.TrimSpace(entry.Text)}
		if entry.Kind == sessionextract.KindAssistant {
			passage = Passage{Category: CategoryBetween, Text: signalSentences(entry.Text)}
			if i == len(dialog)-1 || dialog[i+1].Kind == sessionextract.KindUser {
				passage.Category = CategoryAnswer
			}
		}
		if passage.Text != "" {
			passages = append(passages, timedPassage{at: entry.Time, passage: passage})
		}
	}
	return passages
}

func signalSentences(text string) string {
	sentences := splitSentences(fencedCode.ReplaceAllString(text, "\n"))
	kept := make([]bool, len(sentences))
	for i, sentence := range sentences {
		if !signalWord.MatchString(strings.ReplaceAll(sentence, "’", "'")) {
			continue
		}
		for j := max(i-contextSentences, 0); j <= min(i+contextSentences, len(sentences)-1); j++ {
			kept[j] = true
		}
	}
	var joined strings.Builder
	previous := 0
	for i, sentence := range sentences {
		if !kept[i] {
			continue
		}
		if joined.Len() > 0 {
			join := neighbourJoin
			if i > previous+1 {
				join = gapJoin
			}
			joined.WriteString(join)
		}
		joined.WriteString(sentence)
		previous = i
	}
	return joined.String()
}

func splitSentences(text string) []string {
	var sentences []string
	for line := range strings.SplitSeq(text, "\n") {
		start := 0
		for _, end := range sentenceEnd.FindAllStringIndex(line, -1) {
			sentences = append(sentences, line[start:end[0]+1])
			start = end[1]
		}
		sentences = append(sentences, line[start:])
	}
	for i := range sentences {
		sentences[i] = strings.TrimSpace(sentences[i])
	}
	return slices.DeleteFunc(sentences, func(sentence string) bool { return sentence == "" })
}
