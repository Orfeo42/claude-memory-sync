package githook

import (
	"bytes"
	"regexp"
	"slices"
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

	if containsAny(folded, "private key", "secret", "password", "token", "apikey", "api_key", "api-key", "ghp_", "sk-", "akia") {
		out = Redact(out)
	}

	out = applyRules(out, folded, tokenRules())

	if containsAny(folded, curlCommand) {
		out = logicalLineRegexp.ReplaceAllFunc(out, redactCurlLine)
	}

	return applyRules(out, folded, valueRules())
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

		for group := 1; group < groups; group++ {
			if match[2*group] >= 0 {
				nameEnd = offset + match[2*group+1]
				name = data[offset+match[2*group] : nameEnd]
			}
		}

		if name != nil && !isSensitiveName(name) {
			offset = nameEnd

			continue
		}

		start, end := offset+match[2*groups], offset+match[2*groups+1]
		if !isSecretValue(name, data[nameEnd:min(start+1, end)], data[start:end], kind) {
			offset = max(start, offset+1)

			continue
		}

		out = append(append(out, data[copied:start]...), RedactedMarker...)
		copied, offset = end, end
	}

	return append(out, data[copied:]...)
}
