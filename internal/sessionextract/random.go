package sessionextract

import (
	"regexp"
	"strings"

	"claude-memory-sync/internal/githook"
)

const (
	minSymbolRuns       = 6
	maxShortRunLength   = 3
	minShortRunShare    = 0.7
	minSymbolWordLength = 5
	minWordLength       = 4
	minOneCaseLength    = 20
	minHexLength        = 16
	maxPlainWordShare   = 0.5
	minRunsWithDigit    = 3
	minRunsWithoutDigit = 4
	minLowDigitLength   = 10
	minDigitRuns        = 2
	maxLowDigitShare    = 0.65

	lowerLetters = "abcdefghijklmnopqrstuvwxyz"
	upperLetters = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	digitChars   = "0123456789"
	symbolChars  = "!@#$%^&*_+~?-"
	vowels       = "aeiouy"
)

var (
	symbolTokenPattern    = regexp.MustCompile(`[A-Za-z0-9!@#$%^&*_+~?-]{10,}`)
	plainTokenPattern     = regexp.MustCompile(`[A-Za-z0-9]{8,}`)
	consonantChainPattern = regexp.MustCompile(`[bcdfghjklmnpqrstvwxz]{5}`)
	lowerHexPattern       = regexp.MustCompile(`^[0-9a-f]+$`)
	upperHexPattern       = regexp.MustCompile(`^[0-9A-F]+$`)
)

func redactRandom(text string) string {
	text = symbolTokenPattern.ReplaceAllStringFunc(text, func(token string) string {
		if randomWithSymbols(token) {
			return githook.RedactedMarker
		}
		return token
	})
	return plainTokenPattern.ReplaceAllStringFunc(text, func(token string) string {
		if randomPlain(token) || randomLowerDigits(token) {
			return githook.RedactedMarker
		}
		return token
	})
}

func randomWithSymbols(token string) bool {
	for _, class := range []string{lowerLetters, upperLetters, digitChars, symbolChars} {
		if !strings.ContainsAny(token, class) {
			return false
		}
	}
	runs := splitRuns(token)
	short := 0
	for _, run := range runs {
		if len(run) >= minSymbolWordLength && isWord(run) {
			return false
		}
		if len(run) <= maxShortRunLength {
			short += len(run)
		}
	}
	return len(runs) >= minSymbolRuns && float64(short)/float64(len(token)) >= minShortRunShare
}

func randomPlain(token string) bool {
	hasDigit := strings.ContainsAny(token, digitChars)
	oneCase := strings.Trim(token, lowerLetters) == "" || strings.Trim(token, upperLetters) == ""
	switch {
	case strings.Trim(token, digitChars) == "", oneCase && len(token) < minOneCaseLength:
		return false
	case hasDigit && len(token) >= minHexLength && (lowerHexPattern.MatchString(token) || upperHexPattern.MatchString(token)):
		return true
	}
	runs := splitRuns(token)
	minRuns := minRunsWithoutDigit
	if hasDigit {
		minRuns = minRunsWithDigit
	}
	return wordShare(token, runs) < maxPlainWordShare && len(runs) >= minRuns
}

func randomLowerDigits(token string) bool {
	if len(token) < minLowDigitLength || strings.Trim(token, lowerLetters+digitChars) != "" {
		return false
	}
	runs := splitRuns(token)
	digitRuns := 0
	for _, run := range runs {
		if strings.IndexByte(digitChars, run[0]) >= 0 {
			digitRuns++
		}
	}
	return digitRuns >= minDigitRuns && wordShare(token, runs) < maxLowDigitShare
}

func wordShare(token string, runs []string) float64 {
	letters := 0
	for _, run := range runs {
		if isWord(run) {
			letters += len(run)
		}
	}
	return float64(letters) / float64(len(token))
}

func isWord(run string) bool {
	lower := strings.ToLower(run)
	return len(lower) >= minWordLength && strings.IndexByte(lowerLetters, lower[0]) >= 0 &&
		strings.ContainsAny(lower, vowels) && !consonantChainPattern.MatchString(lower)
}

func splitRuns(token string) []string {
	var runs []string
	for token != "" {
		length := runLength(token)
		runs = append(runs, token[:length])
		token = token[length:]
	}
	return runs
}

func runLength(token string) int {
	upper := len(token) - len(strings.TrimLeft(token, upperLetters))
	lower := len(token[upper:]) - len(strings.TrimLeft(token[upper:], lowerLetters))
	switch {
	case upper > 1 && lower > 0:
		return upper - 1
	case upper+lower > 0:
		return upper + lower
	}
	if digits := len(token) - len(strings.TrimLeft(token, digitChars)); digits > 0 {
		return digits
	}
	if end := strings.IndexAny(token, lowerLetters+upperLetters+digitChars); end >= 0 {
		return end
	}
	return len(token)
}
