package sessionextract

import (
	"path"
	"regexp"
	"strings"
	"unicode"
)

const (
	sameCommand = `[^|;&\n]*`
	shellQuotes = "'\"`"
)

var (
	secretCommandPattern = regexp.MustCompile(`(?m)` + strings.Join([]string{
		`\b(?:bao|vault)(?:\s+-\S+)*\s+(?:kv|read|token|login)\b`,
		`\bget-secret\b`,
		`\bsecret-tool\b`,
		`\bprintenv\b`,
		`(?:^|[\s(|;&` + shellQuotes + `]|/bin/)env(?:\s+(?:-0|--null))*\s*(?:$|[|;&)<>` + shellQuotes + `]|\d>)`,
		`\bsops\b` + sameCommand + `\s(?:-d|--decrypt|decrypt)\b`,
		`\bopenssl\s+(?:genrsa|genpkey|rand)\b`,
		`\bbase64\b` + sameCommand + `\s(?:-[a-zA-Z]*d[a-zA-Z]*|--decode)\b`,
		`\bage-keygen\b`,
		`\bgh\s+auth\s+token\b`,
		`\bdocker\s+inspect\b`,
		`\bdocker(?:\s+|-)compose\b` + sameCommand + `\sconfig\b`,
	}, "|"))

	kubectlSecretPattern = regexp.MustCompile(`\bget\b` + sameCommand + `[\s,]secrets?\b`)
	outputFlagPattern    = regexp.MustCompile(`(?:^|\s)(?:-o|--output)`)
	fileReaderPattern    = regexp.MustCompile(`\b(?:cat|bat|head|tail|less|more|sed|awk|grep|rg)\b`)
)

func printsSecrets(command string) bool {
	command = strings.ReplaceAll(command, "\\\n", " ")
	if secretCommandPattern.MatchString(command) {
		return true
	}
	if kubectlSecretPattern.MatchString(command) && outputFlagPattern.MatchString(command) {
		return true
	}
	if !fileReaderPattern.MatchString(command) {
		return false
	}
	words := strings.FieldsFunc(command, func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune(shellQuotes+"<>()=;|&", r)
	})
	for _, word := range words {
		if isEnvFile(path.Base(word)) {
			return true
		}
	}
	return false
}

func isEnvFile(base string) bool {
	switch path.Ext(base) {
	case ".example", ".sample", ".template":
		return false
	}
	return strings.HasSuffix(base, ".env") || strings.HasPrefix(base, ".env.")
}

func isSecretFile(filePath string) bool {
	base := path.Base(filePath)
	if isEnvFile(base) {
		return true
	}
	switch path.Ext(base) {
	case ".pem", ".key", ".p12", ".pfx":
		return true
	case ".pub":
		return false
	}
	switch base {
	case ".netrc", ".npmrc", ".pgpass", ".credentials.json", "credentials.json", "kubeconfig":
		return true
	}
	return strings.HasPrefix(base, "id_rsa") || strings.HasPrefix(base, "id_ed25519") || strings.HasPrefix(base, "id_ecdsa")
}
