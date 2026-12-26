package githook

import (
	"regexp"
)

const (
	curlCommand = "curl"

	strictKeyBegin = `-----BEGIN [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----`
	strictKeyEnd   = `-----END [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----`
	lineBreak      = `(?:\r?\n|(?:\\+r)?\\+n)`
	keyLinePrefix  = `[ \t]*(?:[0-9]+(?:\t|:|\\t|→)[ \t]*)?`
	keyHeaderLine  = `[A-Za-z][A-Za-z-]*:[^\r\n\\]*`
	keyChar        = `(?:[A-Za-z0-9+/=]|\\/)`
	realKeyLine    = `\r?\n` + keyLinePrefix + `(?:` + keyHeaderLine + `|` + keyChar + `{16,}|` + keyChar + `*[ \t]*(?:\r?$|["'` + "`" + `]))`
	escapedKeyLine = `(?:\\+r)?\\+n` + keyLinePrefix + `(?:` + keyHeaderLine + `|` + keyChar + `*)`
	keyLines       = `\A(?:` + realKeyLine + `|` + escapedKeyLine + `|[ \t]+[A-Za-z0-9+/=]{16,})*`

	base64KeyPattern = `(LS0tLS1CRUdJTi[A-Za-z0-9+/=]*(?:` + lineBreak + `[ \t]*[A-Za-z0-9+/=]{4,}[ \t]*)*)`
	jwtPattern       = `(eyJ[A-Za-z0-9_-]{10,}\.eyJ[A-Za-z0-9_-]{10,}(?:\.[A-Za-z0-9_-]*)*)`
	prefixPattern    = `((?:gh[opusr]_|github_pat_|glpat-|xox[abpr]-|hv[sb]\.|sk-|[sr]k_(?:live|test)_|whsec_|npm_|AGE-SECRET-KEY-)[A-Za-z0-9_-]{16,})`
	vaultPattern     = `(?:\\[nrt]|\b)(s\.[A-Za-z0-9]{24})\b`
	schemePattern    = `(?:bearer|basic|token)[ \t]+([^\s"'` + "`" + `\\,;]{16,})`

	urlStart            = `[a-z][a-z0-9+.-]*:(?:\\?/){2}[^\s/:@"'` + "`" + `]*:`
	urlPasswordPattern  = urlStart + `([^\s/"'` + "`" + `]{3,})@`
	urlSlashPassPattern = urlStart + `([^\s@"'` + "`" + `]*/[^\s@"'` + "`" + `]*)@`

	doubleBody        = `(?:\\.|[^"\\\n])+`
	singleBody        = `[^'\n]+`
	escapedForm       = `\\+"([^"\n]+?)\\+"`
	argumentReference = `\$\([^)\n]*\)|\$\{[^}\n]*\}|` + "`" + `[^` + "`" + `\n]*` + "`" + ``
	argumentQuoted    = `"[^"\n]*"|'[^'\n]*'`
	argumentEscape    = `\\[^"'nrt\n]`

	logicalLinePattern = `(?:[^\n]*\\\r?\n)*[^\n]*`
	curlFlag           = `(?:--user(?:[ \t]+|=)|-[A-Za-z]*u[ \t]*)`
	curlDoubleQuoted   = curlFlag + `"[^"\s:]*:(` + doubleBody + `)"`
	curlSingleQuoted   = curlFlag + `'[^'\s:]*:(` + singleBody + `)'`
	curlBare           = curlFlag + `(?:\\+["'])?[^\s"':\\]*:((?:` + argumentReference + `|` + argumentQuoted + `|` + argumentEscape + `|[^\s"'\\])+)`

	commandText = `(?:\\\r?\n|\\+"(?:[^"\\\n]|\\[^"\n])*\\+"|\\.|"(?:\\[\s\S]|[^"\\\n])*"|'[^'\n]*'|[^\n|;&"'\\])*?`
	flagGap     = `(?:[ \t]|\\\r?\n)`
	sqlTool     = `\b(?:mysql|mariadb)(?:-?dump|-?admin)?\b` + commandText + flagGap + `(?:-p|--password=)`
	sshTool     = `\bsshpass[ \t]+(?:-[a-oq-z]+[ \t]+)?-p[ \t]*`
	redisTool   = `\bredis-cli\b` + commandText + flagGap + `(?:-a|--pass)[ \t]+`
	loginTool   = `\b(?:docker|podman|helm|skopeo|crane|oras|buildah)\b` + commandText + `\blogin\b` + commandText + flagGap + `(?:-p[ \t]*|--password(?:[ \t]+|=))`
	toolStart   = `(?:` + sqlTool + `|` + sshTool + `|` + redisTool + `|` + loginTool + `)`
	bareStart   = argumentReference + `|` + argumentEscape + `|[^\s"'\\;|&` + "`" + `]`
	toolBare    = toolStart + `(?:\\+["'])?((?:` + bareStart + `)(?:` + argumentQuoted + `|` + bareStart + `)*)`

	sqlStart   = `(?:\bpassword|\bidentified[ \t]+by(?:[ \t]+password)?)[ \t]+`
	sqlDouble  = sqlStart + `"((?:""|\\.|[^"\\\n])+)"`
	sqlSingle  = sqlStart + `'((?:''|[^'\n])+)'`
	sqlEscaped = sqlStart + escapedForm

	netrcGap      = `(?:\s|\\+[nrt])+`
	netrcPattern  = `\bmachine` + netrcGap + `[^\s\\]+` + netrcGap + `login` + netrcGap + `[^\s\\]+` + netrcGap + `password` + netrcGap + `([^\s"'\\]+)`
	dbLineField   = `(?:\\[\\:]|[^:\s\\"])+`
	dbLinePattern = `(?:^|\\n)[ \t]*(?:[0-9]+\t)?` + dbLineField + `:(?:[0-9]+|\*):` + dbLineField + `:` + dbLineField + `:(` + dbLineField + `)[ \t]*(?:\r?$|\\|")`

	nameKeywords     = `(?:pass|pwd|pw|secret|token|api_key|api-key|apikey|access_key|private_key|credential)`
	sensitiveName    = `([A-Za-z0-9_.-]*` + nameKeywords + `[A-Za-z0-9_.-]*)`
	nameClose        = `(?:\\*["'])?\]?`
	assignmentPrefix = sensitiveName + nameClose + `[ \t]*(?:=>|:=|==|!=|:|=)[ \t]*`
	flagPrefix       = `(--[A-Za-z0-9-]*(?:password|passwd|passphrase|pass|pwd|pw|token|secret|api-key))[ \t]+(?:\\\r?\n[ \t]*)?`
	pairGap          = `(?:[ \t,]|\r?\n|\\+[nrt])+`
	pairPrefix       = `name` + nameClose + `[ \t]*:[ \t]*(?:\\*["'])?` + sensitiveName + `(?:\\*["'])?` + pairGap + `(?:\\*["'])?value(?:\\*["'])?[ \t]*:[ \t]*`
	valuePrefix      = `(?:` + flagPrefix + `|` + assignmentPrefix + `|` + pairPrefix + `)`
	afterQuote       = `(?:[^A-Za-z0-9_]|$)`

	escapedQuotedPattern = valuePrefix + escapedForm
	doubleQuotedPattern  = valuePrefix + `"(` + doubleBody + `)"` + afterQuote
	singleQuotedPattern  = valuePrefix + `'(` + singleBody + `)'` + afterQuote
	backQuotedPattern    = valuePrefix + "`([^`\n]+)`" + afterQuote
	bareStop             = `\s"'` + "`" + `,;)\]}`
	bareReference        = `\$\{[^}\n]*\}|\$\([^)\n]*\)|\{\{[^}\n]*\}\}|%\([A-Za-z0-9_]+\)[sd]|<[^<>\n]*>|\[REDACTED\]`
	bareBody             = `((?:` + bareReference + `)?(?:[^` + bareStop + `]*[^` + bareStop + `\\])?)`
	tightValuePattern    = sensitiveName + nameClose + `=` + bareBody
	bareValuePattern     = valuePrefix + `(?:\\*["'])?` + bareBody
	xmlPattern           = `<` + sensitiveName + `(?:[ \t][^<>\n]*)?>([^<\n]+)</`
	authorizationPattern = `authorization(?:\\*["'])?[ \t]*[:=][ \t]*(?:\\*["'])?(?:bearer|basic|token)[ \t]+` + bareBody
)

var (
	keyBeginRegexp      = regexp.MustCompile(caseInsensitive + strictKeyBegin)
	keyEndRegexp        = regexp.MustCompile(caseInsensitive + strictKeyEnd)
	keyLinesRegexp      = regexp.MustCompile(multiLine + keyLines)
	base64KeyRegexp     = regexp.MustCompile(base64KeyPattern)
	jwtRegexp           = regexp.MustCompile(jwtPattern)
	prefixRegexp        = regexp.MustCompile(prefixPattern)
	vaultRegexp         = regexp.MustCompile(vaultPattern)
	schemeRegexp        = regexp.MustCompile(caseInsensitive + schemePattern)
	urlPasswordRegexp   = regexp.MustCompile(caseInsensitive + urlPasswordPattern)
	urlSlashPassRegexp  = regexp.MustCompile(caseInsensitive + urlSlashPassPattern)
	logicalLineRegexp   = regexp.MustCompile(logicalLinePattern)
	curlDoubleRegexp    = regexp.MustCompile(curlDoubleQuoted)
	curlSingleRegexp    = regexp.MustCompile(curlSingleQuoted)
	curlBareRegexp      = regexp.MustCompile(curlBare)
	toolEscapedRegexp   = regexp.MustCompile(toolStart + escapedForm)
	toolDoubleRegexp    = regexp.MustCompile(toolStart + `"(` + doubleBody + `)"`)
	toolSingleRegexp    = regexp.MustCompile(toolStart + `'(` + singleBody + `)'`)
	toolBareRegexp      = regexp.MustCompile(toolBare)
	sqlEscapedRegexp    = regexp.MustCompile(caseInsensitive + sqlEscaped)
	sqlDoubleRegexp     = regexp.MustCompile(caseInsensitive + sqlDouble)
	sqlSingleRegexp     = regexp.MustCompile(caseInsensitive + sqlSingle)
	netrcRegexp         = regexp.MustCompile(netrcPattern)
	dbLineRegexp        = regexp.MustCompile(multiLine + dbLinePattern)
	escapedQuotedRegexp = regexp.MustCompile(caseInsensitive + escapedQuotedPattern)
	doubleQuotedRegexp  = regexp.MustCompile(caseInsensitive + doubleQuotedPattern)
	singleQuotedRegexp  = regexp.MustCompile(caseInsensitive + singleQuotedPattern)
	backQuotedRegexp    = regexp.MustCompile(caseInsensitive + backQuotedPattern)
	tightValueRegexp    = regexp.MustCompile(caseInsensitive + tightValuePattern)
	bareValueRegexp     = regexp.MustCompile(caseInsensitive + bareValuePattern)
	xmlRegexp           = regexp.MustCompile(caseInsensitive + xmlPattern)
	authorizationRegexp = regexp.MustCompile(caseInsensitive + authorizationPattern)
)

func tokenRules() []secretRule {
	urlWords := []string{":/", `:\/`}

	return []secretRule{
		{jwtRegexp, anyValue, []string{"eyj"}},
		{prefixRegexp, anyValue, []string{
			"gho_", "ghp_", "ghu_", "ghs_", "ghr_", "github_pat_", "glpat-", "xox", "hvs.", "hvb.",
			"sk-", "k_live_", "k_test_", "whsec_", "npm_", "age-secret-key-",
		}},
		{vaultRegexp, anyValue, []string{"s."}},
		{schemeRegexp, anyValue, []string{"bearer", "basic", "token"}},
		{urlPasswordRegexp, anyValue, urlWords},
		{urlSlashPassRegexp, anyValue, urlWords},
	}
}

func valueRules() []secretRule {
	sqlWords := []string{"password", "identified"}
	toolWords := []string{"mysql", "mariadb", "sshpass", "redis-cli", "login"}
	nameWords := []string{"pass", "pwd", "pw", "secret", "token", "api_key", "api-key", "apikey", "access_key", "private_key", "credential"}

	return []secretRule{
		{sqlEscapedRegexp, argumentValue, sqlWords},
		{sqlDoubleRegexp, argumentValue, sqlWords},
		{sqlSingleRegexp, argumentValue, sqlWords},
		{toolEscapedRegexp, argumentValue, toolWords},
		{toolDoubleRegexp, argumentValue, toolWords},
		{toolSingleRegexp, argumentValue, toolWords},
		{toolBareRegexp, argumentValue, toolWords},
		{netrcRegexp, argumentValue, []string{"machine"}},
		{dbLineRegexp, dbLineValue, []string{":"}},
		{escapedQuotedRegexp, quotedValue, nameWords},
		{doubleQuotedRegexp, quotedValue, nameWords},
		{singleQuotedRegexp, quotedValue, nameWords},
		{backQuotedRegexp, backQuotedValue, nameWords},
		{tightValueRegexp, tightValue, nameWords},
		{bareValueRegexp, bareValue, nameWords},
		{xmlRegexp, quotedValue, nameWords},
		{authorizationRegexp, bareValue, []string{"authorization"}},
	}
}
