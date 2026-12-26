package githook

import (
	"bytes"
	"cmp"
	"regexp"
	"slices"
)

type strictPass struct {
	found [][]byte
	seen  map[string]bool
}

func RedactStrict(data []byte) []byte {
	pass := strictPass{seen: map[string]bool{}}

	return pass.redact(data)
}

func StrictSecrets(data []byte) [][]byte {
	pass := strictPass{seen: map[string]bool{}}
	pass.redact(data)

	slices.SortStableFunc(pass.found, func(a, b []byte) int {
		return cmp.Compare(bytes.Index(data, a), bytes.Index(data, b))
	})

	return pass.found
}

func (p *strictPass) redact(data []byte) []byte {
	out := p.replaceKeyBlocks(data)
	out = p.replaceSecrets(out, base64KeyRegexp, anyValue)
	out = p.redactNotes(out)

	for _, pattern := range []*regexp.Regexp{jwtRegexp, prefixRegexp, vaultRegexp, schemeRegexp, urlPasswordRegexp, urlSlashPassRegexp} {
		out = p.replaceSecrets(out, pattern, anyValue)
	}

	out = logicalLineRegexp.ReplaceAllFunc(out, p.redactCurlLine)

	for _, pattern := range []*regexp.Regexp{
		sqlEscapedRegexp, sqlDoubleRegexp, sqlSingleRegexp,
		toolEscapedRegexp, toolDoubleRegexp, toolSingleRegexp, toolBareRegexp,
		netrcRegexp,
	} {
		out = p.replaceSecrets(out, pattern, argumentValue)
	}

	out = p.replaceSecrets(out, dbLineRegexp, dbLineValue)

	for _, pattern := range []*regexp.Regexp{escapedQuotedRegexp, doubleQuotedRegexp, singleQuotedRegexp} {
		out = p.replaceSecrets(out, pattern, quotedValue)
	}

	out = p.replaceSecrets(out, backQuotedRegexp, backQuotedValue)
	out = p.replaceSecrets(out, tightValueRegexp, tightValue)

	return p.replaceSecrets(out, bareValueRegexp, bareValue)
}

func (p *strictPass) redactNotes(data []byte) []byte {
	for _, match := range keyValueRedactPattern.FindAllSubmatch(data, -1) {
		p.keep(match[0][len(match[1]):])
	}

	for _, match := range tokenRedactPattern.FindAll(data, -1) {
		p.keep(match)
	}

	return Redact(data)
}

func (p *strictPass) redactCurlLine(line []byte) []byte {
	if !bytes.Contains(line, []byte(curlCommand)) {
		return line
	}

	for _, pattern := range []*regexp.Regexp{curlDoubleRegexp, curlSingleRegexp, curlBareRegexp} {
		line = p.replaceSecrets(line, pattern, anyValue)
	}

	return line
}

func (p *strictPass) replaceSecrets(data []byte, pattern *regexp.Regexp, kind valueKind) []byte {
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
		if !isSecretValue(name, data[start:end], kind) {
			offset = max(start, offset+1)

			continue
		}

		p.keep(data[start:end])
		out = append(append(out, data[copied:start]...), RedactedMarker...)
		copied, offset = end, end
	}

	return append(out, data[copied:]...)
}

func (p *strictPass) keep(value []byte) {
	if bytes.Contains(value, []byte(RedactedMarker)) || p.seen[string(value)] {
		return
	}

	p.seen[string(value)] = true
	p.found = append(p.found, bytes.Clone(value))
}
