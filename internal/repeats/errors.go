package repeats

import (
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"claude-memory-sync/internal/githook"
	"claude-memory-sync/internal/sessionextract"
)

const (
	maxLineRunes    = 300
	maxPatternRunes = 160
	maxCommandRunes = 500
	placeholder     = "#"
	failureKeywords = "error|fatal|failed|denied|not found|no such|cannot|unexpected|unknown|invalid|refused|timed out|ambiguous|no matches|no module"
)

var (
	messageStart   = regexp.MustCompile(`^(?:(?:\(eval\)|zsh):(?:[\w.-]+:)?\d+|(?:\w+ )?[Ee]rror\b[^:"'=|]{0,40}|[A-Za-z/.][\w./@+-]{1,80}): \S|^[A-Z]+:  \S`)
	failureWord    = regexp.MustCompile(`\b(?:` + failureKeywords + `)\b`)
	assignmentLine = regexp.MustCompile(`^\S+(?:\s*:=| = )`)
	filledLine     = regexp.MustCompile(`(?m)^.*\S.*$`)
	hexRun         = regexp.MustCompile(`\b[0-9a-fA-F]{7,}\b`)
	digitRun       = regexp.MustCompile(`\d+`)
	quotedText     = regexp.MustCompile("(^|[^\\p{L}\\p{N}])(?:'[^']*'|\"[^\"]*\"|`[^`]*`|‘[^’]*’)")
	repeatedPaths  = regexp.MustCompile(`<path>(?: <path>)+`)
	unmatchedGlob  = regexp.MustCompile(`\bno matches found: .+`)
	pathToken      = regexp.MustCompile("(?:[^\\s:\"'`()\\[\\]<>,;=…]+/[^\\s:\"'`()\\[\\]<>,;=…]*|/[^\\s:\"'`()\\[\\]<>,;=…]+)")
)

type occurrence struct {
	pattern string
	line    string
	command string
	entry   int
	at      time.Time
}

func errorsIn(entries []sessionextract.Entry) []occurrence {
	var found []occurrence
	commands := map[int]string{}
	keywords := strings.Split(failureKeywords, "|")
	for i, entry := range entries {
		switch entry.Kind {
		case sessionextract.KindToolCall:
			if entry.Call != 0 {
				commands[entry.Call] = entry.Text
			}
		case sessionextract.KindToolOutput:
			found = append(found, outputErrors(i, entry, commands[entry.Call], keywords)...)
		case sessionextract.KindUser, sessionextract.KindAssistant:
		}
	}
	return found
}

func HasShellError(entry sessionextract.Entry) bool {
	return entry.Kind == sessionextract.KindToolOutput && entry.Tool == sessionextract.ToolShell &&
		len(outputErrors(0, entry, "", strings.Split(failureKeywords, "|"))) > 0
}

func outputErrors(position int, entry sessionextract.Entry, command string, keywords []string) []occurrence {
	text := entry.Text
	shell := entry.Tool == sessionextract.ToolShell
	if !shell {
		if !entry.Failed {
			return nil
		}
		text = filledLine.FindString(text)
	}

	var found []occurrence
	var seen map[string]bool
	var short string
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimRight(line, " \t\r")
		if !isFailureLine(line, shell, keywords) {
			continue
		}
		full := normalise(line)
		pattern := cutRunes(full, maxPatternRunes)
		if seen[pattern] || !hasFailureWord(strings.ToLower(full), keywords) {
			continue
		}
		if seen == nil {
			seen = map[string]bool{}
			short = strings.Clone(cutRunes(command, maxCommandRunes))
		}
		seen[pattern] = true
		found = append(found, occurrence{
			pattern: pattern,
			line:    strings.Clone(line),
			command: short,
			entry:   position,
			at:      entry.Time,
		})
	}
	return found
}

func isFailureLine(line string, needsPrefix bool, keywords []string) bool {
	if line == "" || line[0] == ' ' || line[0] == '\t' || tooLong(line) {
		return false
	}
	if needsPrefix && (!strings.Contains(line, ": ") || !messageStart.MatchString(line)) {
		return false
	}
	return hasFailureWord(strings.ToLower(line), keywords) && !isSourceLine(line)
}

func tooLong(line string) bool {
	return len(line) > maxLineRunes && utf8.RuneCountInString(line) > maxLineRunes
}

func isSourceLine(line string) bool {
	return strings.IndexByte("{};,", line[len(line)-1]) >= 0 || assignmentLine.MatchString(line)
}

func hasFailureWord(lower string, keywords []string) bool {
	for _, keyword := range keywords {
		if strings.Contains(lower, keyword) {
			return failureWord.MatchString(lower)
		}
	}
	return false
}

func normalise(line string) string {
	text := strings.ReplaceAll(line, githook.RedactedMarker, placeholder)
	text = hexRun.ReplaceAllLiteralString(text, placeholder)
	text = digitRun.ReplaceAllLiteralString(text, placeholder)
	text = quotedText.ReplaceAllString(text, `${1}"…"`)
	if strings.Contains(text, "no matches") {
		text = unmatchedGlob.ReplaceAllLiteralString(text, "no matches found: <glob>")
	}
	if strings.Contains(text, "/") {
		text = pathToken.ReplaceAllLiteralString(text, "<path>")
	}
	text = repeatedPaths.ReplaceAllLiteralString(strings.Join(strings.Fields(text), " "), "<path>")
	return text
}

func cutRunes(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	count := 0
	for i := range text {
		if count == limit {
			return text[:i]
		}
		count++
	}
	return text
}

func errorTallies(keys []logKey, logs map[logKey]*findings) map[string]*tally {
	tallies := map[string]*tally{}
	for _, key := range keys {
		sessionID := key.session.ID()
		for _, found := range logs[key].errors {
			current, ok := tallies[found.pattern]
			if !ok {
				current = &tally{}
				tallies[found.pattern] = current
			}
			if current.count == 0 || !found.at.Before(current.exampleAt) {
				current.example, current.exampleAt = found.line, found.at
			}
			current.add(key.session, Place{
				SessionID: sessionID,
				Machine:   key.session.Machine,
				Project:   key.session.Project,
				Log:       key.log,
				Entry:     found.entry,
				Time:      found.at,
				Text:      found.line,
				Command:   found.command,
			})
		}
	}
	return tallies
}
