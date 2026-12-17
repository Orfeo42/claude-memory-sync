package githook

import (
	"regexp"
	"strings"
)

const (
	keyValuePattern   = `((?:api[_-]?key|secret|password|token)\s*[:=]\s*)[A-Za-z0-9_-]{16,}`
	githubPattern     = `\bghp_[A-Za-z0-9]{20,}`
	skPattern         = `\bsk-[A-Za-z0-9_-]{20,}`
	awsPattern        = `\bAKIA[A-Z0-9]{16}`
	privateKeyBegin   = `-----BEGIN [A-Z ]*PRIVATE KEY-----`
	privateKeyEnd     = `-----END [A-Z ]*PRIVATE KEY-----`
	caseInsensitive   = `(?i)`
	dotMatchesNewline = `(?s)`
	multiLine         = `(?m)`
	keyMaterialLines  = `(?:\r?\n[A-Za-z0-9+/=]+\r?$)*`
)

var (
	secretPattern = regexp.MustCompile(caseInsensitive + strings.Join([]string{keyValuePattern, githubPattern, skPattern, awsPattern, privateKeyBegin}, "|"))

	privateKeyBlockPattern = regexp.MustCompile(caseInsensitive + dotMatchesNewline + multiLine + privateKeyBegin + `(?:.*?` + privateKeyEnd + `|` + keyMaterialLines + `)`)
	keyValueRedactPattern  = regexp.MustCompile(caseInsensitive + keyValuePattern)
	tokenRedactPattern     = regexp.MustCompile(caseInsensitive + strings.Join([]string{githubPattern, skPattern, awsPattern}, "|"))
)

func ContainsSecret(data []byte) bool {
	return secretPattern.Match(data)
}
