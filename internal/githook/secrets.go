package githook

import "regexp"

var secretPattern = regexp.MustCompile(`(?i)(api[_-]?key|secret|password|token)\s*[:=]\s*[A-Za-z0-9_-]{16,}|\bghp_[A-Za-z0-9]{20,}|\bsk-[A-Za-z0-9_-]{20,}|\bAKIA[A-Z0-9]{16}|-----BEGIN [A-Z ]*PRIVATE KEY-----`)

func ContainsSecret(data []byte) bool {
	return secretPattern.Match(data)
}
