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

	referencePart    = `\$\{[^}]*\}|\$\([^)]*\)|\$[A-Za-z_][A-Za-z0-9_]*|\$[0-9@*#?]|` + "`[^`]*`" + `|<[^<>]*>|\{\{[^}]*\}\}|%[-+#0]*[0-9]*(?:\.[0-9]+)?[sdvqxfw]|%\([A-Za-z0-9_]+\)[sd]`
	referencePattern = `\A(?:(?:` + referencePart + `)+|[*xX.]+)\z`
	portPattern      = `\A[0-9.]+(?::[0-9]+)+(?:/(?:tcp|udp))?\z`

	strongNamePattern  = `(?i)password|passwd|pwd|passphrase|secret|token|api_key|api-key|apikey|access_key|private_key|credential`
	segmentNamePattern = `(?:\A|[_.-])(?:[Pp]ass|[Pp]w)(?:\z|[^a-z])|(?:\A|[_.-])(?:PASS|PW)(?:\z|[^A-Za-z])|[A-Za-z0-9](?:Pass|Pw)(?:\z|[^a-z])`
)

var (
	referenceRegexp   = regexp.MustCompile(referencePattern)
	portRegexp        = regexp.MustCompile(portPattern)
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

	if bytes.HasPrefix(value, []byte(RedactedMarker)) {
		return len(value) > len(RedactedMarker)
	}

	return len(value) > 0 && !referenceRegexp.Match(value) && isSecretOfKind(name, value, kind)
}

func isSecretOfKind(name, value []byte, kind valueKind) bool {
	switch kind {
	case argumentValue:
		return !portRegexp.Match(value)
	case dbLineValue:
		return len(value) >= minShortLength && len(bytes.Trim(value, digits)) > 0
	case quotedValue:
		return len(value) >= minShortLength
	case backQuotedValue:
		return len(value) >= minShortLength && !bytes.ContainsAny(value, " \t")
	default:
		return isUnquotedSecret(name, value, kind)
	}
}

func isUnquotedSecret(name, value []byte, kind valueKind) bool {
	if strings.IndexByte(codeStarts, value[0]) >= 0 || bytes.IndexByte(value, '(') >= 0 {
		return false
	}

	if kind == tightValue {
		return len(value) >= minShortLength && strings.IndexByte(operatorStarts, value[0]) < 0 &&
			!bytes.Equal(value, bytes.TrimLeft(name, "-"))
	}

	return len(value) >= minBareLength && bytes.ContainsAny(value, bareValueHints)
}
