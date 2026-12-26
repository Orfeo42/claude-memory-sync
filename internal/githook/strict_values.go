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
	backQuotedValue
	tightValue
	bareValue
	argumentValue
	dbLineValue
)

const (
	minShortLength = 4
	minBareLength  = 8
	bareValueHints = `0123456789+/=_-!@#%^&`
	codeStarts     = `([{`
	operatorStarts = `=>`
	digits         = `0123456789`
	shellDir       = "PWD"
	shellOldDir    = "OLDPWD"
	lonePass       = "pass"
	lonePw         = "pw"
	counterSuffix  = "tokens"
	wordTrim       = `*?[].|`

	referencePart    = `\$\{[^}]*\}|\$\([^)]*\)|\$[A-Z_][A-Z0-9_]*|\$[a-z_]+|\$[0-9@*#?]|` + "`[^`]*`" + `|<[A-Za-z _-]+>|\{\{[^}]*\}\}|%[-+#0]*[0-9]*(?:\.[0-9]+)?[sdvqxfw]|%\([A-Za-z0-9_]+\)[sd]`
	referencePattern = `\A(?:(?:` + referencePart + `)*|[*xX.]+)\z`
	dashFlagPattern  = `\A[^=:]*-\z`
	harmlessPattern  = `(?i)\A(?:[^\pL\pN]*|string|str|int|bool|boolean|bytes|byte|object|any|null|nil|none|true|false|undefined|number|optional|required|error|type|void|secret|password|passphrase|token|env|value|name)\z`
	portPattern      = `\A[0-9.]+(?::[0-9]+)+(?:/(?:tcp|udp))?\z`

	strongNamePattern  = `(?i)password|passwd|pwd|passphrase|secret|token|api_key|api-key|apikey|access_key|private_key|credential`
	segmentNamePattern = `(?:\A|[_.-])(?:[Pp]ass|[Pp]w)(?:\z|[^a-z])|(?:\A|[_.-])(?:PASS|PW)(?:\z|[^A-Za-z])|[A-Za-z0-9](?:Pass|Pw)(?:\z|[^a-z])`
)

var (
	referenceRegexp    = regexp.MustCompile(referencePattern)
	dashFlagRegexp     = regexp.MustCompile(dashFlagPattern)
	harmlessWordRegexp = regexp.MustCompile(harmlessPattern)
	portRegexp         = regexp.MustCompile(portPattern)
	strongNameRegexp   = regexp.MustCompile(strongNamePattern)
	segmentNameRegexp  = regexp.MustCompile(segmentNamePattern)
)

func isSensitiveName(name []byte) bool {
	if string(name) == shellDir || string(name) == shellOldDir {
		return false
	}

	return strongNameRegexp.Match(name) || segmentNameRegexp.Match(name)
}

func isSecretValue(name, lead, value []byte, kind valueKind) bool {
	if kind == anyValue {
		return true
	}

	if bytes.HasPrefix(value, []byte(RedactedMarker)) {
		return len(value) > len(RedactedMarker)
	}

	if referenceRegexp.Match(value) {
		return false
	}

	if name != nil && dashFlagRegexp.Match(lead) {
		return false
	}

	switch kind {
	case argumentValue:
		return !portRegexp.Match(value)
	case dbLineValue:
		return len(value) >= minShortLength && len(bytes.Trim(value, digits)) > 0
	default:
		return isNamedSecret(name, value, kind)
	}
}

func isNamedSecret(name, value []byte, kind valueKind) bool {
	spacedCommand := kind == backQuotedValue && bytes.ContainsAny(value, " \t")
	operator := kind == tightValue && strings.IndexByte(operatorStarts, value[0]) >= 0

	if spacedCommand || operator || bytes.Equal(value, bytes.TrimLeft(name, "-")) {
		return false
	}

	if bytes.EqualFold(name, []byte(lonePass)) || bytes.EqualFold(name, []byte(lonePw)) {
		return isLonePassSecret(value, kind)
	}

	counter := len(bytes.Trim(value, digits)) == 0 && bytes.HasSuffix(bytes.ToLower(name), []byte(counterSuffix))

	return !counter && !harmlessWordRegexp.Match(bytes.Trim(value, wordTrim))
}

func isLonePassSecret(value []byte, kind valueKind) bool {
	if kind == quotedValue || kind == backQuotedValue {
		return len(value) >= minShortLength
	}

	if strings.IndexByte(codeStarts, value[0]) >= 0 || bytes.IndexByte(value, '(') >= 0 {
		return false
	}

	if kind == tightValue {
		return len(value) >= minShortLength
	}

	return len(value) >= minBareLength && bytes.ContainsAny(value, bareValueHints)
}
