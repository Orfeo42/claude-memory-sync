package sessionextract

import (
	"regexp"
	"strings"
	"unicode"
)

const (
	reasonSecretFile  = "secret file"
	reasonSecretStore = "secret store"
	reasonEnvironment = "environment"
	reasonFollows     = "follows a dropped output"
	reasonUnknownCall = "unknown call"
)

const (
	sameCommand    = `[^|;&\n]*`
	shellQuotes    = "'\"`"
	wordSeparators = shellQuotes + "<>()=;|&:@,{}"

	programStart = `(?:^|[|;&(` + "`" + `]|\s--|\s-c|\b(?:sudo|command|exec|time|nohup)\b|\bssh(?:\s+-\S+)*\s+[^-\s]\S*|` +
		`\b(?:docker|podman)\s+(?:compose\s+)?(?:run|exec)\b` + sameCommand + `\s)` +
		`\s*["']?(?:[A-Za-z_][A-Za-z0-9_]*=\S*\s+)*(?:[^\s"']*/)?`
	commandEnd = `\s*(?:$|[|;&)<>` + shellQuotes + `]|\d>)`
)

var (
	secretStorePattern = regexp.MustCompile(`(?m)` + strings.Join([]string{
		programStart + `(?:vault|bao|keyring|sops|gopass)(?:\s|$|[);|&])`,
		`\b(?:bao|vault)(?:\s+-\S+)*\s+(?:kv|read|token|login)\b`,
		`\bget-secret\b`,
		`\bsecret-tool\b`,
		`\bage-keygen\b`,
		`\bop\s+read\b`,
		`\bpass\s+show\b`,
		`\bconfig\s+view\b` + sameCommand + `--raw\b`,
		`\b(?:terraform|tofu)(?:\s+-\S+)*\s+output\b`,
		`\bgh\s+auth\s+token\b`,
		`\bgcloud\s+auth\s+(?:application-default\s+)?print-`,
		`\bbase64\b` + sameCommand + `\s(?:-[a-zA-Z]*d[a-zA-Z]*|--decode)\b`,
		`\bopenssl\s+(?:rand\b|gen[a-z]*)`,
		`\b(?:docker|podman)(?:\s+(?:container|image))?\s+inspect\b`,
		`\b(?:docker|podman)(?:\s+|-)compose\b` + sameCommand + `\sconfig\b`,
	}, "|"))

	environmentPattern = regexp.MustCompile(`(?m)` + strings.Join([]string{
		`\bprintenv\b`,
		programStart + `env(?:\s+(?:-0|--null|-i|(?:-u|--unset)(?:\s+|=)?\w+))*` + commandEnd,
		programStart + `(?:set|export(?:\s+-p)?)` + commandEnd,
		`\bdeclare\s+-[a-zA-Z]*[xp]`,
		`\bshow-environment\b`,
	}, "|"))

	secretFilePattern = regexp.MustCompile(strings.Join([]string{
		`(?:^|/)\.aws/`,
		`(?:^|/)(?:\.kube/config|\.docker/config\.json)$`,
		`(?:^|/)(?:\.env(?:[.*][^/]*)?|[^/]*\.env)/?$`,
		`(?:^|/)[^/]+\.(?:pem|key|p12|pfx)$`,
		`(?:^|/)(?:\.envrc|\.netrc|\.npmrc|\.pgpass|\.git-credentials|\.?credentials\.json|kubeconfig)$`,
		`(?:^|/)id_(?:rsa|ed25519|ecdsa)[^/]*$`,
	}, "|"))
	harmlessFilePattern = regexp.MustCompile(`\.(?:example|sample|template|pub)$|^(?:[^/]*\.)?(?:process|meta)\.env$`)

	processEnvironPattern = regexp.MustCompile(`/proc/\S*/environ\b`)
	kubectlSecretPattern  = regexp.MustCompile(`\bget\b` + sameCommand + `[\s,]secrets?\b`)
	outputFlagPattern     = regexp.MustCompile(`(?:^|\s)(?:-o|--output|--template)`)
)

func secretReason(command string, paths []string) string {
	command = strings.ReplaceAll(command, "\\\n", " ")
	checked := strings.Join(append([]string{command}, paths...), "\n")
	switch {
	case namesSecretFile(checked):
		return reasonSecretFile
	case secretStorePattern.MatchString(command),
		kubectlSecretPattern.MatchString(command) && outputFlagPattern.MatchString(command):
		return reasonSecretStore
	case environmentPattern.MatchString(command), processEnvironPattern.MatchString(checked):
		return reasonEnvironment
	}
	return ""
}

func namesSecretFile(text string) bool {
	words := strings.FieldsFunc(text, func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune(wordSeparators, r)
	})
	for _, word := range words {
		if secretFilePattern.MatchString(word) && !harmlessFilePattern.MatchString(word) {
			return true
		}
	}
	return false
}
