package githook

import (
	"bytes"
	"regexp"
	"strings"
)

type valueKind int

const (
	anyValue valueKind = iota
	namedValue
	argumentValue
	dbLineValue
)

type valueSpan struct {
	start   int
	end     int
	closing int
}

const (
	minShortLength  = 4
	minBareLength   = 8
	bareValueHints  = `0123456789+/=_-!@#%^&`
	codeStarts      = `([{`
	digits          = `0123456789`
	shellDir        = "PWD"
	shellOldDir     = "OLDPWD"
	lonePass        = "pass"
	lonePw          = "pw"
	counterSuffix   = "tokens"
	flagStart       = "--"
	assignmentMarks = "=:"
	tightGap        = "="
	spaces          = " \t"
	lineSpaces      = " \t\r"
	quoteMarks      = `"'` + "`"
	openingMarks    = quoteMarks + `\`
	startMarks      = quoteMarks + `*`
	endMarks        = quoteMarks + `*,;)}]{ \\` + "\t\r\n"
	wordStops       = quoteMarks + `,;)]} ` + "\t\r\n"
	quoteFollowers  = `,;)}]|\ ` + "\t\r\n"

	referencePart    = `\$\{[A-Za-z_][A-Za-z0-9_]*(?::-|:\?[^}]*)?\}|\$\([^)]*\)|\$[A-Z_][A-Z0-9_]*|\$[a-z_]+|\$[0-9@*#?]|<[A-Za-z _-]+>|\{\{[^}"'` + "`" + `]*\}\}|%[-+#0]*[0-9]*(?:\.[0-9]+)?[sdvqxfw]|%\([A-Za-z0-9_]+\)[sd]`
	referencePattern = `\A(?:(?:` + referencePart + `)*|[*xX.]+)\z`
	harmlessWords    = `(?i:string|str|int|bool|boolean|bytes|byte|object|any|null|nil|none|true|false|undefined|number|optional|required|error|type|void|secret|password|passphrase|token|env|value|name)`
	keptPattern      = `\A(?:[^\pL\pN]*|(?:(?:` + referencePart + `)+|[*xX.]+|` + harmlessWords + `|\[REDACTED\])[` + "\"'`" + `*,;)}\]{ \t\r\n\\]*)\z`
	counterPattern   = `\A[0-9]+(?:\W|\z)`
	portPattern      = `\A[0-9.]+(?::[0-9]+)+(?:/(?:tcp|udp))?\z`
	openQuotePattern = `\A\\*["'` + "`" + `]`
	marksPattern     = `\A(?:(?:\\*["'` + "`" + `]|\*)*|[|>][+-]?)\z`
	ownKeyPattern    = `\A[ \t]*(?:(?:[-*+]|#{1,6}|[0-9]+\.)[ \t]+)*(?:\\*["'` + "`" + `])?[A-Za-z0-9_. /-]{1,60}(?:\\*["'` + "`" + `])?[ \t]*[:=]`

	strongNamePattern  = `(?i)` + strongNameWords + `|` + compoundKeys
	segmentNamePattern = `(?:\A|[_.-])(?:[Pp]ass|[Pp]w)(?:\z|[^a-z])|(?:\A|[_.-])(?:PASS|PW)(?:\z|[^A-Za-z])|[A-Za-z0-9](?:Pass|Pw)(?:\z|[^a-z])`
)

var (
	referenceRegexp   = regexp.MustCompile(referencePattern)
	keptRegexp        = regexp.MustCompile(keptPattern)
	counterRegexp     = regexp.MustCompile(counterPattern)
	portRegexp        = regexp.MustCompile(portPattern)
	openQuoteRegexp   = regexp.MustCompile(openQuotePattern)
	marksRegexp       = regexp.MustCompile(marksPattern)
	ownKeyRegexp      = regexp.MustCompile(ownKeyPattern)
	strongNameRegexp  = regexp.MustCompile(strongNamePattern)
	segmentNameRegexp = regexp.MustCompile(segmentNamePattern)
)

func isSensitiveName(name []byte) bool {
	if string(name) == shellDir || string(name) == shellOldDir {
		return false
	}

	return strongNameRegexp.Match(name) || segmentNameRegexp.Match(name)
}

func isSecretValue(name, value []byte, kind valueKind) bool {
	if kind == anyValue {
		return true
	}

	if kind == namedValue {
		return isNamedSecret(name, nil, value, true)
	}

	if bytes.HasPrefix(value, []byte(RedactedMarker)) {
		return len(value) > len(RedactedMarker)
	}

	if referenceRegexp.Match(value) {
		return false
	}

	if kind == dbLineValue {
		return len(value) >= minShortLength && len(bytes.Trim(value, digits)) > 0
	}

	return !portRegexp.Match(value)
}

func isNamedSecret(name, gap, value []byte, quoted bool) bool {
	if len(gap) > 0 && !bytes.ContainsAny(gap, assignmentMarks) && bytes.HasPrefix(value, []byte(flagStart)) {
		return false
	}

	lone := bytes.EqualFold(name, []byte(lonePass)) || bytes.EqualFold(name, []byte(lonePw))
	if lone && !isLonePassSecret(value, quoted, string(gap) == tightGap) {
		return false
	}

	trimmed := bytes.TrimLeft(value, startMarks)
	if keptRegexp.Match(trimmed) || bytes.Equal(bytes.TrimRight(trimmed, endMarks), bytes.TrimLeft(name, "-")) {
		return false
	}

	return !bytes.HasSuffix(bytes.ToLower(name), []byte(counterSuffix)) || !counterRegexp.Match(trimmed)
}

func isLonePassSecret(value []byte, quoted, tight bool) bool {
	if quoted {
		return len(value) >= minShortLength
	}

	word := bytes.TrimLeft(value, openingMarks)
	if end := bytes.IndexAny(word, wordStops); end >= 0 {
		word = word[:end]
	}

	if len(word) == 0 || strings.IndexByte(codeStarts, word[0]) >= 0 || bytes.IndexByte(word, '(') >= 0 {
		return false
	}

	if tight {
		return len(word) >= minShortLength
	}

	return len(word) >= minBareLength && bytes.ContainsAny(word, bareValueHints)
}

func findValue(data []byte, from, breakAt int) valueSpan {
	start := breakAt - len(bytes.TrimLeft(data[from:breakAt], spaces))
	line := bytes.TrimRight(data[start:breakAt], lineSpaces)
	quote := openQuoteRegexp.Find(line)
	closeAt := -1

	if quote != nil {
		closeAt = closingQuote(data[start+len(quote):], quote)
	}

	if closeAt <= 0 && marksRegexp.Match(line) {
		return nextLineValue(data, breakAt, valueSpan{start: start, end: start + len(line)})
	}

	if closeAt < 0 {
		return valueSpan{start: start, end: start + len(line)}
	}

	return valueSpan{start: start + len(quote), end: start + len(quote) + closeAt, closing: len(quote)}
}

func closingQuote(text, quote []byte) int {
	for from := 0; ; {
		found := bytes.Index(text[from:], quote)
		if found < 0 || bytes.IndexByte(text[from:from+found], '\n') >= 0 {
			return -1
		}

		at := from + found
		slashes := at - len(bytes.TrimRight(text[:at], `\`))

		if (string(quote) == `"` && slashes%2 == 1) || (quote[0] == '\\' && slashes > 0) {
			from = at + 1

			continue
		}

		after := text[at+len(quote):]
		if len(after) == 0 || strings.IndexByte(quoteFollowers, after[0]) >= 0 {
			return at
		}

		return -1
	}
}

func nextLineValue(data []byte, breakAt int, marks valueSpan) valueSpan {
	for at := breakAt; at < len(data); {
		lineStart := at + len(lineBreakRegexp.Find(data[at:]))
		at = len(data)

		if next := lineBreakRegexp.FindIndex(data[lineStart:]); next != nil {
			at = lineStart + next[0]
		}

		line := bytes.Trim(data[lineStart:at], lineSpaces)
		if len(line) == 0 {
			continue
		}

		if ownKeyRegexp.Match(data[lineStart:at]) {
			break
		}

		start := at - len(bytes.TrimLeft(data[lineStart:at], lineSpaces))

		return valueSpan{start: start, end: start + len(line)}
	}

	return marks
}
