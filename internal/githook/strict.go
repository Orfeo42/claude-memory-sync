package githook

import (
	"bytes"
	"regexp"
	"strings"
)

type valueKind int

const (
	anyValue valueKind = iota
	quotedValue
	bareValue
	argumentValue
)

const (
	minValueLength  = 8
	referenceStarts = `$<{([*`
	bareValueHints  = `0123456789+/=_-!@#%^&`
	curlCommand     = "curl"

	strictKeyBegin = `-----BEGIN [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----`
	strictKeyEnd   = `-----END [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----`
	lineBreak      = `(?:\r?\n|(?:\\+r)?\\+n)`
	keyLinePrefix  = `[ \t]*(?:[0-9]+(?:\t|:|\\t|→)[ \t]*)?`
	keyHeaderLine  = `[A-Za-z][A-Za-z-]*:[^\r\n\\]*`
	keyChar        = `(?:[A-Za-z0-9+/=]|\\/)`
	realKeyLine    = `\r?\n` + keyLinePrefix + `(?:` + keyHeaderLine + `|` + keyChar + `{16,}|` + keyChar + `*[ \t]*(?:\r?$|["'` + "`" + `]))`
	escapedKeyLine = `(?:\\+r)?\\+n` + keyLinePrefix + `(?:` + keyHeaderLine + `|` + keyChar + `*)`
	keyLines       = `(?:` + realKeyLine + `|` + escapedKeyLine + `|[ \t]+[A-Za-z0-9+/=]{16,})*`

	base64KeyPattern = `(LS0tLS1CRUdJTi[A-Za-z0-9+/=]*(?:` + lineBreak + `[ \t]*[A-Za-z0-9+/=]{4,}[ \t]*)*)`
	jwtPattern       = `(eyJ[A-Za-z0-9_-]{10,}\.eyJ[A-Za-z0-9_-]{10,}(?:\.[A-Za-z0-9_-]*)*)`
	prefixPattern    = `((?:gh[opusr]_|github_pat_|glpat-|xox[abpr]-|hv[sb]\.|sk-|[sr]k_(?:live|test)_|whsec_|npm_|AGE-SECRET-KEY-)[A-Za-z0-9_-]{16,})`
	vaultPattern     = `(?:\\[nrt]|\b)(s\.[A-Za-z0-9]{24})\b`
	schemePattern    = `(?:bearer|basic|token)[ \t]+([^\s"'` + "`" + `\\,;]{16,})`

	urlStart             = `[a-z][a-z0-9+.-]*:(?:\\?/){2}[^\s/:@"'` + "`" + `]*:`
	urlPasswordPattern   = urlStart + `([^\s/"'` + "`" + `]{3,})@`
	urlSlashPassPattern  = urlStart + `([^\s@"'` + "`" + `]*/[^\s@"'` + "`" + `]*)@`
	logicalLinePattern   = `(?:[^\n]*\\\r?\n)*[^\n]*`
	curlFlag             = `(?:--user(?:[ \t]+|=)|-[A-Za-z]*u[ \t]*)`
	curlDoubleQuoted     = curlFlag + `"[^"\s:]*:((?:\\.|[^"\\\n])+)"`
	curlSingleQuoted     = curlFlag + `'[^'\s:]*:([^'\n]+)'`
	curlBare             = curlFlag + `(?:\\+["'])?[^\s"':\\]*:((?:"[^"\n]*"|'[^'\n]*'|\\[^"'nrt\n]|[^\s"'\\])+)`
	sensitiveName        = `[A-Za-z0-9_.-]*(?:password|passwd|pwd|secret|token|api_key|api-key|apikey|access_key|private_key|credential)[A-Za-z0-9_.-]*`
	assignmentPrefix     = sensitiveName + `(?:\\*["'])?\]?[ \t]*(?:=>|:=|==|!=|:|=)[ \t]*`
	flagPrefix           = `--[A-Za-z0-9-]*(?:password|token|secret|api-key)[ \t]+(?:\\\r?\n[ \t]*)?`
	valuePrefix          = `(?:` + flagPrefix + `|` + assignmentPrefix + `)`
	afterQuote           = `(?:[^A-Za-z0-9_]|$)`
	escapedQuotedPattern = valuePrefix + `\\+"([^"\n]+?)\\+"`
	doubleQuotedPattern  = valuePrefix + `"((?:\\.|[^"\\\n])+)"` + afterQuote
	singleQuotedPattern  = valuePrefix + `'([^'\n]+)'` + afterQuote
	backQuotedPattern    = valuePrefix + "`([^`\n]+)`" + afterQuote
	bareStop             = `\s"'` + "`" + `,;)\]}`
	toolArgument         = `(?:\bpassword|\bidentified[ \t]+by)[ \t]+(?:password[ \t]+)?`
	sqlPasswordPattern   = toolArgument + `'([^'\n]+)'`
	argumentStart        = `(?:\b(?:mysql|mariadb)(?:dump|admin|-dump|-admin)?\b[^\n|;]*?[ \t]-p|\bsshpass[ \t]+-p[ \t]*|\bredis-cli\b[^\n|;]*?[ \t](?:-a|--pass)[ \t]+|\blogin\b[^\n|;]*?[ \t]-p[ \t]*)`
	toolPasswordPattern  = argumentStart + `["']?([^\s"'|;]+)`
	bareValuePattern     = valuePrefix + `(?:\\*["'` + "`" + `])?((?:\[REDACTED\])?(?:[^` + bareStop + `]*[^` + bareStop + `\\])?)`
)

var (
	strictKeyBlockPattern = regexp.MustCompile(caseInsensitive + dotMatchesNewline + multiLine + `(` + strictKeyBegin + `(?:.*?` + strictKeyEnd + `|` + keyLines + `))`)
	base64KeyRegexp       = regexp.MustCompile(base64KeyPattern)
	jwtRegexp             = regexp.MustCompile(jwtPattern)
	prefixRegexp          = regexp.MustCompile(prefixPattern)
	vaultRegexp           = regexp.MustCompile(vaultPattern)
	schemeRegexp          = regexp.MustCompile(caseInsensitive + schemePattern)
	urlPasswordRegexp     = regexp.MustCompile(caseInsensitive + urlPasswordPattern)
	urlSlashPassRegexp    = regexp.MustCompile(caseInsensitive + urlSlashPassPattern)
	logicalLineRegexp     = regexp.MustCompile(logicalLinePattern)
	curlDoubleRegexp      = regexp.MustCompile(curlDoubleQuoted)
	curlSingleRegexp      = regexp.MustCompile(curlSingleQuoted)
	curlBareRegexp        = regexp.MustCompile(curlBare)
	escapedQuotedRegexp   = regexp.MustCompile(caseInsensitive + escapedQuotedPattern)
	doubleQuotedRegexp    = regexp.MustCompile(caseInsensitive + doubleQuotedPattern)
	singleQuotedRegexp    = regexp.MustCompile(caseInsensitive + singleQuotedPattern)
	backQuotedRegexp      = regexp.MustCompile(caseInsensitive + backQuotedPattern)
	sqlPasswordRegexp     = regexp.MustCompile(caseInsensitive + sqlPasswordPattern)
	toolPasswordRegexp    = regexp.MustCompile(toolPasswordPattern)
	bareValueRegexp       = regexp.MustCompile(caseInsensitive + bareValuePattern)
)

func RedactStrict(data []byte) []byte {
	out := replaceSecrets(data, strictKeyBlockPattern, anyValue)
	out = replaceSecrets(out, base64KeyRegexp, anyValue)
	out = Redact(out)

	for _, pattern := range []*regexp.Regexp{jwtRegexp, prefixRegexp, vaultRegexp, schemeRegexp, urlPasswordRegexp, urlSlashPassRegexp} {
		out = replaceSecrets(out, pattern, anyValue)
	}

	out = logicalLineRegexp.ReplaceAllFunc(out, redactCurlLine)

	for _, pattern := range []*regexp.Regexp{escapedQuotedRegexp, doubleQuotedRegexp, singleQuotedRegexp, backQuotedRegexp} {
		out = replaceSecrets(out, pattern, quotedValue)
	}

	for _, pattern := range []*regexp.Regexp{sqlPasswordRegexp, toolPasswordRegexp} {
		out = replaceSecrets(out, pattern, argumentValue)
	}

	return replaceSecrets(out, bareValueRegexp, bareValue)
}

func redactCurlLine(line []byte) []byte {
	if !bytes.Contains(line, []byte(curlCommand)) {
		return line
	}

	for _, pattern := range []*regexp.Regexp{curlDoubleRegexp, curlSingleRegexp, curlBareRegexp} {
		line = replaceSecrets(line, pattern, anyValue)
	}

	return line
}

func replaceSecrets(data []byte, pattern *regexp.Regexp, kind valueKind) []byte {
	var out []byte

	copied, offset := 0, 0

	for offset < len(data) {
		match := pattern.FindSubmatchIndex(data[offset:])
		if match == nil {
			break
		}

		start, end := offset+match[2], offset+match[3]
		if !isSecretValue(data[start:end], kind) {
			offset = max(start, offset+1)

			continue
		}

		out = append(append(out, data[copied:start]...), RedactedMarker...)
		copied, offset = end, end
	}

	return append(out, data[copied:]...)
}

func isSecretValue(value []byte, kind valueKind) bool {
	if kind == anyValue {
		return true
	}

	if len(value) == 0 {
		return false
	}

	if bytes.HasPrefix(value, []byte(RedactedMarker)) {
		return len(value) > len(RedactedMarker)
	}

	if strings.IndexByte(referenceStarts, value[0]) >= 0 {
		return false
	}

	if kind == argumentValue {
		return true
	}

	if len(value) < minValueLength {
		return false
	}

	return kind == quotedValue || bytes.ContainsAny(value, bareValueHints)
}
