package githook_test

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"claude-memory-sync/internal/githook"
)

func TestRedactStrict(t *testing.T) {
	dashes := strings.Repeat("-", 5)
	begin := func(kind string) string { return dashes + "BEGIN " + kind + dashes }
	end := func(kind string) string { return dashes + "END " + kind + dashes }
	body := "MIIEvQIBADANBgkqhkiG9w0B"
	long := strings.Repeat("a1B2", 8)
	value := "Zq9" + "-fake-value"
	password := "password"
	redact := func(in string) string { return string(githook.RedactStrict([]byte(in))) }

	t.Run("rsa private key block", func(t *testing.T) {
		in := "before\n" + begin("RSA PRIVATE KEY") + "\n" + body + "\n" + end("RSA PRIVATE KEY") + "\nafter"
		assert.Equal(t, "before\n[REDACTED]\nafter", redact(in))
	})

	t.Run("pgp private key block", func(t *testing.T) {
		in := begin("PGP PRIVATE KEY BLOCK") + "\nVersion: fake\n\n" + body + "\n" + end("PGP PRIVATE KEY BLOCK") + "\nafter"
		assert.Equal(t, "[REDACTED]\nafter", redact(in))
	})

	t.Run("unterminated openssh key", func(t *testing.T) {
		in := begin("OPENSSH PRIVATE KEY") + "\n" + body + "\n" + body + "\nthen some prose"
		assert.Equal(t, "[REDACTED]\nthen some prose", redact(in))
	})

	t.Run("unterminated pgp key with headers", func(t *testing.T) {
		in := begin("PGP PRIVATE KEY BLOCK") + "\nComment: fake\n\n" + body + "\n=abcd"
		assert.Equal(t, "[REDACTED]", redact(in))
	})

	t.Run("escaped newline key", func(t *testing.T) {
		in := `{"k":"` + begin("PRIVATE KEY") + `\n` + body + `\n` + end("PRIVATE KEY") + `\n"}`
		assert.JSONEq(t, `{"k":"[REDACTED]\n"}`, redact(in))
	})

	t.Run("unterminated escaped newline key", func(t *testing.T) {
		in := `"` + begin("EC PRIVATE KEY") + `\n` + body + `\n` + body + `"`
		assert.Equal(t, `"[REDACTED]"`, redact(in))
	})

	t.Run("base64 encoded key", func(t *testing.T) {
		encoded := base64.StdEncoding.EncodeToString([]byte(begin("PRIVATE KEY") + "\n" + body + "\n"))
		assert.Equal(t, "data: [REDACTED] end", redact("data: "+encoded+" end"))
	})

	t.Run("wrapped base64 encoded key", func(t *testing.T) {
		encoded := base64.StdEncoding.EncodeToString([]byte(begin("PRIVATE KEY") + "\n" + body + body + body))
		assert.Equal(t, "[REDACTED]", redact(encoded[:40]+"\n"+encoded[40:]))
	})

	t.Run("redact patterns still applied", func(t *testing.T) {
		assert.Equal(t, "key [REDACTED]", redact("key "+"AKIA"+strings.Repeat("C", 16)))
	})

	t.Run("jwt", func(t *testing.T) {
		jwt := "eyJ" + long + ".eyJ" + long + "." + long
		assert.Equal(t, "got [REDACTED] back", redact("got "+jwt+" back"))
	})

	t.Run("jwt without signature", func(t *testing.T) {
		assert.Equal(t, "[REDACTED]", redact("eyJ"+long+".eyJ"+long))
	})

	t.Run("github oauth token", func(t *testing.T) {
		assert.Equal(t, "use [REDACTED] now", redact("use "+"gho_"+long+" now"))
	})

	t.Run("gitlab token after escaped newline", func(t *testing.T) {
		assert.Equal(t, `a\n[REDACTED]`, redact(`a\n`+"glpat-"+long))
	})

	t.Run("slack token", func(t *testing.T) {
		assert.Equal(t, "[REDACTED]", redact("xoxb-"+long))
	})

	t.Run("stripe key", func(t *testing.T) {
		assert.Equal(t, "[REDACTED]", redact("sk_live_"+long))
	})

	t.Run("age key", func(t *testing.T) {
		assert.Equal(t, "[REDACTED]", redact("AGE-SECRET-KEY-"+long))
	})

	t.Run("vault legacy token", func(t *testing.T) {
		assert.Equal(t, "v [REDACTED].", redact("v s."+strings.Repeat("Ab3", 8)+"."))
	})

	t.Run("bearer keeps scheme", func(t *testing.T) {
		assert.Equal(t, "Authorization: Bearer [REDACTED]", redact("Authorization: Bearer "+long))
	})

	t.Run("basic case insensitive", func(t *testing.T) {
		assert.Equal(t, "basic [REDACTED]", redact("basic "+long))
	})

	t.Run("url password keeps user and host", func(t *testing.T) {
		in := "postgres://alice:" + "fk@pw" + "@db.example:5432/app"
		assert.Equal(t, "postgres://alice:[REDACTED]@db.example:5432/app", redact(in))
	})

	t.Run("url password without user", func(t *testing.T) {
		assert.Equal(t, "redis://:[REDACTED]@cache", redact("redis://:"+"fakepw"+"@cache"))
	})

	t.Run("url password with slash", func(t *testing.T) {
		assert.Equal(t, "amqp://bob:[REDACTED]@mq", redact("amqp://bob:"+"ab/cd"+"@mq"))
	})

	t.Run("curl short flag", func(t *testing.T) {
		assert.Equal(t, "curl -u admin:[REDACTED] http://x", redact("curl -u admin:"+"hunter"+" http://x"))
	})

	t.Run("curl attached flag", func(t *testing.T) {
		assert.Equal(t, "curl -uadmin:[REDACTED]", redact("curl -uadmin:"+"hunter"))
	})

	t.Run("curl quoted long flag", func(t *testing.T) {
		assert.Equal(t, `curl --user "admin:[REDACTED]"`, redact(`curl --user "admin:`+`two words"`))
	})

	t.Run("curl long flag with equals", func(t *testing.T) {
		assert.Equal(t, "curl --user=admin:[REDACTED]", redact("curl --user=admin:"+"hunter"))
	})

	t.Run("curl continued line", func(t *testing.T) {
		in := "curl http://x \\\n  -u 'admin:" + "hunter'"
		assert.Equal(t, "curl http://x \\\n  -u 'admin:[REDACTED]'", redact(in))
	})

	t.Run("login outside curl unchanged", func(t *testing.T) {
		in := "docker run -u 1000:1000 image"
		assert.Equal(t, in, redact(in))
	})

	t.Run("env assignment keeps name", func(t *testing.T) {
		assert.Equal(t, "DB_PASSWORD=[REDACTED]", redact("DB_PASSWORD="+value+" x"))
	})

	t.Run("json quoted value with spaces", func(t *testing.T) {
		in := `{"db-` + password + `": "two words here!", "a": 1}`
		assert.JSONEq(t, `{"db-password": "[REDACTED]", "a": 1}`, redact(in))
	})

	t.Run("escaped json value", func(t *testing.T) {
		in := `{\"clientSecret\": \"` + value + `\"}`
		assert.Equal(t, `{\"clientSecret\": \"[REDACTED]\"}`, redact(in))
	})

	t.Run("arrow separator single quoted", func(t *testing.T) {
		assert.Equal(t, "'apikey' => '[REDACTED]'", redact("'apikey' => '"+value+"'"))
	})

	t.Run("tail left by redact is removed", func(t *testing.T) {
		assert.Equal(t, "password: [REDACTED]", redact("password: "+strings.Repeat("x", 20)+"!tail"))
	})

	t.Run("quoted value after earlier quoted name", func(t *testing.T) {
		out := redact(`grep "token=" f; PASSWORD="` + `plainwordvalue"`)
		assert.NotContains(t, out, "plainwordvalue")
	})

	t.Run("password flag", func(t *testing.T) {
		assert.Equal(t, "login --password [REDACTED]", redact("login --password "+value+" now"))
	})

	t.Run("client secret flag quoted", func(t *testing.T) {
		assert.Equal(t, `x --client-secret "[REDACTED]"`, redact(`x --client-secret "`+value+`"`))
	})

	t.Run("variable reference unchanged", func(t *testing.T) {
		in := "password: $DB_PASSWORD"
		assert.Equal(t, in, redact(in))
	})

	t.Run("placeholder unchanged", func(t *testing.T) {
		in := "token: <your-token>"
		assert.Equal(t, in, redact(in))
	})

	t.Run("plain word unchanged", func(t *testing.T) {
		in := "token: string"
		assert.Equal(t, in, redact(in))
	})

	t.Run("flag help unchanged", func(t *testing.T) {
		assert.Equal(t, "--password [REDACTED]", redact("--password string   the login"))
	})

	t.Run("prose unchanged", func(t *testing.T) {
		in := "The server checks the password and then opens a session.\nSee https://example.com/docs for more.\n"
		assert.Equal(t, in, redact(in))
	})

	t.Run("go sum lines unchanged", func(t *testing.T) {
		in := "github.com/golang-jwt/jwt v1.2.3 h1:abcDEF123+/ghiJKL456mnoPQR789stuVWX012yzAbCd=\n" +
			"github.com/golang-jwt/jwt v1.2.3/go.mod h1:abcDEF123+/ghiJKL456mnoPQR789stuVWX012yzAbCd=\n"
		assert.Equal(t, in, redact(in))
	})

	t.Run("idempotent", func(t *testing.T) {
		in := "password: " + value + "\nBearer " + long + "\ncurl -u a:" + "hunter" + "\nredis://:" + "fakepw" + "@h\n" +
			`secret="` + value + `"` + "\n" + begin("PRIVATE KEY") + "\n" + body
		once := redact(in)
		assert.Equal(t, once, redact(once))
	})

	t.Run("redact unchanged for notes", func(t *testing.T) {
		in := []byte("Bearer " + long)
		assert.Equal(t, in, githook.Redact(in))
	})

	t.Run("sql role password", func(t *testing.T) {
		assert.Equal(t, "ALTER ROLE alice PASSWORD '[REDACTED]';", redact("ALTER ROLE alice PASSWORD '"+"short"+"1';"))
	})

	t.Run("sql identified by", func(t *testing.T) {
		assert.Equal(t, "CREATE USER alice IDENTIFIED BY '[REDACTED]'", redact("CREATE USER alice IDENTIFIED BY '"+"short"+"1'"))
	})

	t.Run("mysql password argument", func(t *testing.T) {
		assert.Equal(t, "mariadb -u alice -p[REDACTED] alpha", redact("mariadb -u alice -p"+"short"+"1 alpha"))
	})

	t.Run("mysql password argument given as a variable is kept", func(t *testing.T) {
		in := `mysql -u alice -p"$DB_PASSWORD" alpha`
		assert.Equal(t, in, redact(in))
	})

	t.Run("sshpass argument", func(t *testing.T) {
		assert.Equal(t, "sshpass -p '[REDACTED]' ssh alice@host", redact("sshpass -p '"+"short"+"1' ssh alice@host"))
	})

	t.Run("redis argument", func(t *testing.T) {
		assert.Equal(t, "redis-cli -h host -a [REDACTED] ping", redact("redis-cli -h host -a "+"short"+"1 ping"))
	})

	t.Run("registry login argument", func(t *testing.T) {
		assert.Equal(t, "docker login -u alice -p [REDACTED] host", redact("docker login -u alice -p "+"short"+"1 host"))
	})

	t.Run("paren start quoted is redacted", func(t *testing.T) {
		assert.Equal(t, "password='[REDACTED]'", redact("pass"+"word='"+"(abc123"+"'"))
	})

	t.Run("bracket start quoted is redacted", func(t *testing.T) {
		assert.Equal(t, `secret: "[REDACTED]"`, redact("sec"+"ret: \""+"[abc123"+"\""))
	})

	t.Run("star start is redacted", func(t *testing.T) {
		assert.Equal(t, "password=[REDACTED]", redact("pass"+"word="+"*abc123"))
	})

	t.Run("reference with suffix is redacted", func(t *testing.T) {
		assert.Equal(t, `password="[REDACTED]"`, redact("pass"+"word=\""+"$PREFIX-abc123"+"\""))
	})

	t.Run("braced reference kept", func(t *testing.T) {
		assert.Equal(t, "DB_PASSWORD=[REDACTED]", redact("DB_PASS"+"WORD=${DB_PASS} x"))
	})

	t.Run("command substitution kept", func(t *testing.T) {
		assert.Equal(t, "TOKEN=[REDACTED]", redact("TOK"+"EN=$(cat /run/x) y"))
	})

	t.Run("quoted substitution kept", func(t *testing.T) {
		in := "TOK" + "EN=\"$(cat /run/x)\""
		assert.Equal(t, in, redact(in))
	})

	t.Run("backtick substitution kept", func(t *testing.T) {
		assert.Equal(t, "TOKEN=`[REDACTED]`", redact("TOK"+"EN=`cat /run/x`"))
	})

	t.Run("template placeholder kept", func(t *testing.T) {
		in := "pass" + "word: \"{{ .Values.x }}\""
		assert.Equal(t, in, redact(in))
	})

	t.Run("format verb kept", func(t *testing.T) {
		assert.Equal(t, "password=[REDACTED]", redact("pass"+"word=%s host=%(name)s"))
	})

	t.Run("mask kept", func(t *testing.T) {
		in := "pass" + "word: \"********\""
		assert.Equal(t, in, redact(in))
	})

	t.Run("code call is redacted", func(t *testing.T) {
		assert.Equal(t, "token = [REDACTED]", redact("tok"+"en = getToken(request1)"))
	})

	t.Run("code list is redacted", func(t *testing.T) {
		assert.Equal(t, "tokens: [REDACTED]", redact("tok"+"ens: [first_1, second_2]"))
	})

	t.Run("pass segment name", func(t *testing.T) {
		assert.Equal(t, "DB_PASS=[REDACTED]", redact("DB_PASS="+"qwer"))
	})

	t.Run("camel pass name", func(t *testing.T) {
		assert.Equal(t, `dbPass: "[REDACTED]"`, redact("dbPass: \""+"qwer"+"\""))
	})

	t.Run("from literal pass", func(t *testing.T) {
		assert.Equal(t, "--from-literal=pass=[REDACTED]", redact("--from-literal=pass="+"qwerty"))
	})

	t.Run("passphrase name", func(t *testing.T) {
		assert.Equal(t, "passphrase='[REDACTED]'", redact("pass"+"phrase='"+"two words"+"'"))
	})

	t.Run("bypass passed compass kept", func(t *testing.T) {
		in := "bypass=abcd1234 passed=abcd1234 compass=abcd1234"
		assert.Equal(t, in, redact(in))
	})

	t.Run("shell directories kept", func(t *testing.T) {
		in := "PWD=/home/alice OLDPWD=/tmp/x1"
		assert.Equal(t, in, redact(in))
	})

	t.Run("short quoted value", func(t *testing.T) {
		assert.Equal(t, "password: '[REDACTED]'", redact("pass"+"word: '"+"abcd"+"'"))
	})

	t.Run("very short quoted value", func(t *testing.T) {
		assert.Equal(t, "password: '[REDACTED]'", redact("pass"+"word: '"+"abc"+"'"))
	})

	t.Run("short tight value", func(t *testing.T) {
		assert.Equal(t, "password=[REDACTED]", redact("pass"+"word="+"abcd"))
	})

	t.Run("name equal value kept", func(t *testing.T) {
		in := "connect(pass" + "word=password)"
		assert.Equal(t, in, redact(in))
	})

	t.Run("short spaced value", func(t *testing.T) {
		assert.Equal(t, "password = [REDACTED]", redact("pass"+"word = "+"abc123"))
	})

	t.Run("typed declaration kept", func(t *testing.T) {
		in := "pass" + "word string, sec" + "ret: bool"
		assert.Equal(t, in, redact(in))
	})

	t.Run("nil comparison kept", func(t *testing.T) {
		in := "if pwd==nil {"
		assert.Equal(t, in, redact(in))
	})

	t.Run("mysql quoted value with separators", func(t *testing.T) {
		assert.Equal(t, "mysql -u a -p'[REDACTED]' db", redact("mysql -u a -p'"+"a b;c|d"+"' db"))
	})

	t.Run("mysql separator in other argument", func(t *testing.T) {
		assert.Equal(t, "mysql -e 'select 1;' -p[REDACTED]", redact("mysql -e 'select 1;' -p"+"short1"))
	})

	t.Run("mysqldump long flag", func(t *testing.T) {
		assert.Equal(t, "mysqldump --password=[REDACTED]", redact("mysqldump --pass"+"word="+"abc"+" db"))
	})

	t.Run("mariadb continued line", func(t *testing.T) {
		assert.Equal(t, "mariadb-admin -u a \\\n  -p\"[REDACTED]\" ping", redact("mariadb-admin -u a \\\n  -p\""+"x y"+"\" ping"))
	})

	t.Run("escaped tool value", func(t *testing.T) {
		assert.Equal(t, `mysql -p\"[REDACTED]\"`, redact(`mysql -p\"`+"a b"+`\"`))
	})

	t.Run("port mapping kept", func(t *testing.T) {
		in := "docker run --name mysql -p3306:3306 img"
		assert.Equal(t, in, redact(in))
	})

	t.Run("ssh port kept", func(t *testing.T) {
		in := "ssh login -p 2222"
		assert.Equal(t, in, redact(in))
	})

	t.Run("mysql prompt flag kept", func(t *testing.T) {
		in := "mysql -p db"
		assert.Equal(t, in, redact(in))
	})

	t.Run("password stdin kept", func(t *testing.T) {
		assert.Equal(t, "docker login -u alice --password-stdin [REDACTED]", redact("docker login -u alice --password-stdin host"))
	})

	t.Run("helm registry login", func(t *testing.T) {
		assert.Equal(t, "helm registry login h -u a --password '[REDACTED]'", redact("helm registry login h -u a --pass"+"word '"+"a;b"+"'"))
	})

	t.Run("sql doubled quote", func(t *testing.T) {
		assert.Equal(t, "ALTER ROLE a PASSWORD '[REDACTED]'", redact("ALTER ROLE a PASS"+"WORD '"+"it''s"+"'"))
	})

	t.Run("sql identified by password", func(t *testing.T) {
		assert.Equal(t, "IDENTIFIED BY PASSWORD '[REDACTED]'", redact("IDENTIFIED BY PASS"+"WORD '"+"x1"+"'"))
	})

	t.Run("sql escaped quotes", func(t *testing.T) {
		assert.Equal(t, `ALTER ROLE a PASSWORD \"[REDACTED]\"`, redact(`ALTER ROLE a PASS`+`WORD \"`+"a b"+`\"`))
	})

	t.Run("netrc one line", func(t *testing.T) {
		assert.Equal(t, "machine h.example login bob password [REDACTED]", redact("machine h.example login bob pass"+"word "+"abc"))
	})

	t.Run("netrc several lines", func(t *testing.T) {
		assert.Equal(t, "machine h\n  login bob\n  password [REDACTED]\n", redact("machine h\n  login bob\n  pass"+"word "+"abc"+"\n"))
	})

	t.Run("pgpass line", func(t *testing.T) {
		assert.Equal(t, "db:5432:app:alice:[REDACTED]\n*:*:*:bob:[REDACTED]", redact("db:5432:app:alice:"+"qwer"+"\n*:*:*:bob:"+"zxcv"))
	})

	t.Run("compiler and grep output kept", func(t *testing.T) {
		in := "main.go:12:5: undefined: x\nfile.go:12:5:abcd\na:1:2:3:4567"
		assert.Equal(t, in, redact(in))
	})

	t.Run("named digit word", func(t *testing.T) {
		assert.Equal(t, "password: [REDACTED]", redact("pass"+"word: "+"hunter2"))
	})

	t.Run("named plain word", func(t *testing.T) {
		assert.Equal(t, "password: [REDACTED]", redact("pass"+"word: "+"bluehouse"))
	})

	t.Run("named plain word spaced", func(t *testing.T) {
		assert.Equal(t, "password = [REDACTED]", redact("pass"+"word = "+"bluehouse"))
	})

	t.Run("compound pass name", func(t *testing.T) {
		assert.Equal(t, "ansible_ssh_pass: [REDACTED]", redact("ansible_ssh_"+"pass: "+"bluehouse"))
	})

	t.Run("password flag short word", func(t *testing.T) {
		assert.Equal(t, "--password [REDACTED]", redact("--pass"+"word "+"hunter2"))
	})

	t.Run("value with a parenthesis", func(t *testing.T) {
		assert.Equal(t, "DB_PASSWORD=[REDACTED]", redact("DB_PASS"+"WORD="+"Xk9(mQ2vLp7"))
	})

	t.Run("quoted value starting with a dollar", func(t *testing.T) {
		assert.Equal(t, "password='[REDACTED]'", redact("pass"+"word='"+"$uperSecret99"+"'"))
	})

	t.Run("json value starting with a dollar", func(t *testing.T) {
		assert.Equal(t, `"password": "[REDACTED]"`, redact(`"pass`+`word": "`+"$uperSecret"+`"`))
	})

	t.Run("placeholder with digits", func(t *testing.T) {
		assert.Equal(t, `password="[REDACTED]"`, redact(`pass`+`word="<`+`hunter2hunter2>"`))
	})

	t.Run("yaml name and value pair", func(t *testing.T) {
		assert.Equal(t, "- name: DB_PASSWORD\n  value: [REDACTED]", redact("- name: DB_PASS"+"WORD\n  value: "+"bluehouse"))
	})

	t.Run("one line name and value pair", func(t *testing.T) {
		assert.Equal(t, "{name: API_TOKEN, value: '[REDACTED]'}", redact("{name: API_TOK"+"EN, value: '"+"blue house"+"'}"))
	})

	t.Run("json name and value pair", func(t *testing.T) {
		in := `{"name":"DB_PASS` + `WORD","value":"` + "bluehouse" + `"}`
		assert.JSONEq(t, `{"name":"DB_PASSWORD","value":"[REDACTED]"}`, redact(in))
	})

	t.Run("escaped json name and value pair", func(t *testing.T) {
		assert.Equal(t, `{\"name\":\"DB_PASSWORD\",\"value\":\"[REDACTED]\"}`, redact(`{\"name\":\"DB_PASS`+`WORD\",\"value\":\"`+"bluehouse"+`\"}`))
	})

	t.Run("escaped newline name and value pair", func(t *testing.T) {
		assert.Equal(t, `name: DB_PASSWORD\n  value: [REDACTED]`, redact(`name: DB_PASS`+`WORD\n  value: `+"bluehouse"))
	})

	t.Run("pair with a harmless name kept", func(t *testing.T) {
		in := "name: LOG_LEVEL\n  value: bluehouse"
		assert.Equal(t, in, redact(in))
	})

	t.Run("xml element", func(t *testing.T) {
		assert.Equal(t, "<password>[REDACTED]</password>", redact("<pass"+"word>"+"bluehouse"+"</password>"))
	})

	t.Run("authorization bearer word", func(t *testing.T) {
		assert.Equal(t, "Authorization: Bearer [REDACTED]", redact("Authorization: Bearer "+"bluehouse"))
	})

	t.Run("authorization variable kept", func(t *testing.T) {
		in := "Authorization: Bearer $TOKEN"
		assert.Equal(t, in, redact(in))
	})

	t.Run("test pass line kept", func(t *testing.T) {
		in := "--- PASS: TestFoo"
		assert.Equal(t, in, redact(in))
	})

	t.Run("token counter kept", func(t *testing.T) {
		in := "total_tok" + "ens: 1234"
		assert.Equal(t, in, redact(in))
	})

	t.Run("type name kept", func(t *testing.T) {
		in := "pass" + "word: string"
		assert.Equal(t, in, redact(in))
	})

	t.Run("environment reference kept", func(t *testing.T) {
		in := "pass" + "word: $DB_PASSWORD"
		assert.Equal(t, in, redact(in))
	})

	t.Run("null kept", func(t *testing.T) {
		in := "tok" + "en: null"
		assert.Equal(t, in, redact(in))
	})

	t.Run("braced environment reference kept", func(t *testing.T) {
		in := "pass" + "word: ${DB_PASSWORD}"
		assert.Equal(t, in, redact(in))
	})

	t.Run("flag placeholder kept", func(t *testing.T) {
		in := "--pass" + "word <password>"
		assert.Equal(t, in, redact(in))
	})

	t.Run("short variable reference kept", func(t *testing.T) {
		in := "pass" + "word=$pw"
		assert.Equal(t, in, redact(in))
	})

	t.Run("flag followed by a flag kept", func(t *testing.T) {
		in := "--pass" + "word --verbose-output"
		assert.Equal(t, in, redact(in))
	})

	t.Run("template reference in a bare value kept", func(t *testing.T) {
		in := "pass" + "word={{.Values.x}}"
		assert.Equal(t, in, redact(in))
	})

	t.Run("passphrase with spaces", func(t *testing.T) {
		assert.Equal(t, "passphrase: [REDACTED]", redact("pass"+"phrase: "+"correct horse battery"))
	})

	t.Run("comma value", func(t *testing.T) {
		assert.Equal(t, "password: [REDACTED]", redact("pass"+"word: "+"Summer,2024!x"))
	})

	t.Run("doubled single quote", func(t *testing.T) {
		assert.Equal(t, "password: [REDACTED]", redact("pass"+"word: "+"'it''s blue'"))
	})

	t.Run("f string", func(t *testing.T) {
		assert.Equal(t, "password: [REDACTED]", redact("pass"+"word: "+`f"blue {house}"`))
	})

	t.Run("triple quotes", func(t *testing.T) {
		assert.Equal(t, "password: [REDACTED]", redact("pass"+"word: "+`"""bluehouse"""`))
	})

	t.Run("list with one string", func(t *testing.T) {
		assert.Equal(t, "password: [REDACTED]", redact("pass"+"word: "+`["bluehouse"]`))
	})

	t.Run("dollar single quoted", func(t *testing.T) {
		assert.Equal(t, "password: [REDACTED]", redact("pass"+"word: "+"$'bluehouse'"))
	})

	t.Run("conditional assignment", func(t *testing.T) {
		assert.Equal(t, "DB_PASSWORD ?= [REDACTED]", redact("DB_PASS"+"WORD ?= "+"bluehouse"))
	})

	t.Run("markdown bold name", func(t *testing.T) {
		assert.Equal(t, "**Password:[REDACTED]", redact("**Pass"+"word:** "+"bluehouse"))
	})

	t.Run("name in back quotes", func(t *testing.T) {
		assert.Equal(t, "`password`: [REDACTED]", redact("`pass"+"word`: "+"bluehouse"))
	})

	t.Run("value on the next line", func(t *testing.T) {
		assert.Equal(t, "password:\n\n  [REDACTED]\nuser: alice", redact("pass"+"word:\n\n  "+"blue house"+"\nuser: alice"))
	})

	t.Run("yaml block value", func(t *testing.T) {
		assert.Equal(t, "password: |-\n  [REDACTED]\nuser: alice", redact("pass"+"word: |-\n  "+"bluehouse"+"\nuser: alice"))
	})

	t.Run("next line with its own key kept", func(t *testing.T) {
		in := "sec" + "ret:\n  - name: alpha-project"
		assert.Equal(t, in, redact(in))
	})

	t.Run("camel case private key", func(t *testing.T) {
		assert.Equal(t, "privateKey: [REDACTED]", redact("private"+"Key: "+"bluehouse"))
	})

	t.Run("dashed private key", func(t *testing.T) {
		assert.Equal(t, "PRIVATE-KEY: [REDACTED]", redact("PRIVATE"+"-KEY: "+"bluehouse"))
	})

	t.Run("camel case access key", func(t *testing.T) {
		assert.Equal(t, "accessKey=[REDACTED]", redact("access"+"Key="+"bluehouse"))
	})

	t.Run("api key with a space", func(t *testing.T) {
		assert.Equal(t, "API Key: [REDACTED]", redact("API K"+"ey: "+"bluehouse"))
	})

	t.Run("key and value pair", func(t *testing.T) {
		assert.Equal(t, "- key: DB_PASSWORD\n  value: [REDACTED]", redact("- key: DB_PASS"+"WORD\n  value: "+"bluehouse"))
	})

	t.Run("reference with a default", func(t *testing.T) {
		assert.Equal(t, "password: [REDACTED]", redact("pass"+"word: "+"${X:-blue}"))
	})

	t.Run("reference with an empty default", func(t *testing.T) {
		in := "pass" + "word: ${X:-}"
		assert.Equal(t, in, redact(in))
	})

	t.Run("flag value with one dash", func(t *testing.T) {
		assert.Equal(t, "--password [REDACTED]", redact("--pass"+"word "+"-bluehouse"))
	})

	t.Run("quoted json value keeps the rest of the line", func(t *testing.T) {
		in := `{"pass` + `word": "` + "blue house" + `", "user": "alice", "port": 1}`
		assert.JSONEq(t, `{"password": "[REDACTED]", "user": "alice", "port": 1}`, redact(in))
	})

	t.Run("harmless first word followed by text", func(t *testing.T) {
		assert.Equal(t, "password: [REDACTED]", redact("pass"+"word: "+"none of bluehouse"))
	})

	t.Run("idempotent over every named form", func(t *testing.T) {
		in := strings.Join([]string{
			"pass" + "phrase: correct horse battery", "pass" + "word: 'it''s blue'", "pass" + "word: f\"x\"", `pass` + `word: """x"""`,
			`pass` + `word: ["x"]`, "DB_PASS" + "WORD ?= x", "**Pass" + "word:** x", "`pass" + "word`: x", "pass" + "word:\n  blue house",
			"pass" + "word: |\n  x", "private" + "Key: x", "- key: DB_PASS" + "WORD\n  value: x", "pass" + "word: ${X:-blue}",
			"--pass" + "word -x", `{"pass` + `word": "x", "a": 1}`, `{\"pass` + `word\": \"x\"}\n` + "tok" + "en=y", "pass: bluehouse1",
		}, "\n")
		once := redact(in)
		assert.Equal(t, once, redact(once))
	})

	t.Run("lone pass with an unclosed escaped quote", func(t *testing.T) {
		assert.Equal(t, `pw\": [REDACTED]`, redact(`pw\": \"`+"bluehouse1"))
	})

	t.Run("quoted value with an escaped newline", func(t *testing.T) {
		assert.Equal(t, `DB_PASSWORD="`+githook.RedactedMarker+`" run`, redact(`DB_PASSWORD="blue\nhouse" run`))
	})

	t.Run("quote closed on a later line does not count", func(t *testing.T) {
		assert.Equal(t, "password: "+githook.RedactedMarker+"\nuser \"alice\"\n", redact("password: \"blue house\nuser \"alice\"\n"))
	})

	t.Run("unterminated headers finish quickly", func(t *testing.T) {
		line := begin("PRIVATE KEY") + "\n"
		in := []byte(strings.Repeat(line, 200_000/len(line)+1))
		started := time.Now()
		out := githook.RedactStrict(in)
		assert.Less(t, time.Since(started), 20*time.Second)
		assert.NotContains(t, string(out), "BEGIN")
	})

	t.Run("repeated harmless names finish quickly", func(t *testing.T) {
		unit := "bypass=1&"
		in := []byte(strings.Repeat(unit, 1<<20/len(unit)))
		started := time.Now()
		out := githook.RedactStrict(in)
		assert.Less(t, time.Since(started), 2*time.Minute)
		assert.Equal(t, string(in), string(out))
	})

	t.Run("repeated secret names on one line finish quickly", func(t *testing.T) {
		unit := "pass" + "word=x "
		in := []byte(strings.Repeat(unit, 1<<20/len(unit)))
		started := time.Now()
		out := githook.RedactStrict(in)
		assert.Less(t, time.Since(started), 20*time.Second)
		assert.Equal(t, "password=[REDACTED] ", string(out))
	})
}
