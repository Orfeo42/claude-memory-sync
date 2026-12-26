package githook

import (
	"bytes"
	"regexp"
	"slices"
	"strings"
)

type secretRule struct {
	pattern  *regexp.Regexp
	kind     valueKind
	required []string
}

func RedactStrict(data []byte) []byte {
	folded := bytes.ToLower(bytes.ToUpper(data))
	out := data

	if containsAny(folded, "private key") {
		out = replaceKeyBlocks(out)
	}

	out = applyRules(out, folded, []secretRule{{base64KeyRegexp, anyValue, []string{"ls0tls1crudjti"}}})

	nameHints := strings.Split(nameHintWords, "|")
	if containsAny(folded, append([]string{"ghp_", "sk-", "akia"}, nameHints...)...) {
		out = Redact(out)
	}

	out = applyRules(out, folded, tokenRules())

	if containsAny(folded, curlCommand) {
		out = logicalLineRegexp.ReplaceAllFunc(out, redactCurlLine)
	}

	out = applyRules(out, folded, valueRules())

	if containsAny(folded, nameHints...) {
		out = redactNamed(out)
	}

	return out
}

func redactNamed(data []byte) []byte {
	var out []byte

	copied, offset, breakAt := 0, 0, -1

	for offset < len(data) {
		match := nameGapRegexp.FindSubmatchIndex(data[offset:])
		if match == nil {
			break
		}

		group := 2
		for match[group] < 0 {
			group += 2
		}

		nameEnd, from := offset+match[group+1], offset+match[1]
		name := data[offset+match[group] : nameEnd]

		if !isSensitiveName(name) {
			offset = nameEnd

			continue
		}

		if from > breakAt {
			breakAt = len(data)

			if next := lineBreakRegexp.FindIndex(data[from:]); next != nil {
				breakAt = from + next[0]
			}
		}

		span := findValue(data, from, breakAt)
		if !isNamedSecret(name, data[nameEnd:span.start], data[span.start:span.end], span.closing > 0) {
			offset = nameEnd

			continue
		}

		out = append(append(out, data[copied:span.start]...), RedactedMarker...)
		copied, offset = span.end, span.end+span.closing
	}

	return append(out, data[copied:]...)
}

func applyRules(data, folded []byte, rules []secretRule) []byte {
	for _, rule := range rules {
		if containsAny(folded, rule.required...) {
			data = replaceSecrets(data, rule.pattern, rule.kind)
		}
	}

	return data
}

func containsAny(data []byte, words ...string) bool {
	return slices.ContainsFunc(words, func(word string) bool { return bytes.Contains(data, []byte(word)) })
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
	groups := pattern.NumSubexp()

	for offset < len(data) {
		match := pattern.FindSubmatchIndex(data[offset:])
		if match == nil {
			break
		}

		var name []byte

		nameEnd := 0

		if groups > 1 {
			nameEnd = offset + match[3]
			name = data[offset+match[2] : nameEnd]
		}

		if name != nil && !isSensitiveName(name) {
			offset = nameEnd

			continue
		}

		start, end := offset+match[2*groups], offset+match[2*groups+1]
		if !isSecretValue(name, data[start:end], kind) {
			offset = max(start, offset+1)

			continue
		}

		out = append(append(out, data[copied:start]...), RedactedMarker...)
		copied, offset = end, end
	}

	return append(out, data[copied:]...)
}
