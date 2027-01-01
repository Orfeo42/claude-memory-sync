package repeats

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/sessionextract"
	"claude-memory-sync/internal/sessionextract/claudelog"
)

var testTime = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

func call(command string) sessionextract.Entry {
	return sessionextract.Entry{Time: testTime, Kind: sessionextract.KindToolCall, Tool: sessionextract.ToolShell, Text: command}
}

func output(text string) sessionextract.Entry {
	return sessionextract.Entry{Time: testTime, Kind: sessionextract.KindToolOutput, Tool: sessionextract.ToolShell, Text: text}
}

func numbered(number int, entry sessionextract.Entry) sessionextract.Entry {
	entry.Call = number
	return entry
}

func lines(found []occurrence) []string {
	result := make([]string, 0, len(found))
	for _, item := range found {
		result = append(result, item.line)
	}
	return result
}

func errorsOf(text string) []string {
	return lines(errorsIn([]sessionextract.Entry{output(text)}))
}

func failedOf(text string) []string {
	entry := sessionextract.Entry{Kind: sessionextract.KindToolOutput, Tool: "editor", Text: text, Failed: true}
	return lines(errorsIn([]sessionextract.Entry{entry}))
}

func TestErrorsIn(t *testing.T) {
	t.Run("accepts an eval prefix", func(t *testing.T) {
		assert.Len(t, errorsOf("(eval):12: command not found: alpha"), 1)
	})

	t.Run("accepts a fatal prefix", func(t *testing.T) {
		assert.Len(t, errorsOf("fatal: not a git repository"), 1)
	})

	t.Run("accepts a lower case error prefix", func(t *testing.T) {
		assert.Len(t, errorsOf("error: unknown switch"), 1)
	})

	t.Run("accepts an upper case error prefix", func(t *testing.T) {
		assert.Len(t, errorsOf("Error: connection refused"), 1)
	})

	t.Run("accepts a bash prefix", func(t *testing.T) {
		assert.Len(t, errorsOf("bash: alpha: command not found"), 1)
	})

	t.Run("accepts zsh prefixes", func(t *testing.T) {
		assert.Len(t, errorsOf("zsh: command not found: alpha\nzsh:12: permission denied"), 2)
	})

	t.Run("accepts a program name prefix", func(t *testing.T) {
		assert.Len(t, errorsOf("golangci-lint: FAILED"), 1)
	})

	t.Run("counts a glob that matched nothing", func(t *testing.T) {
		assert.Equal(t, []string{`(eval):1: no matches found: --include=*.go`}, errorsOf(`(eval):1: no matches found: --include=*.go`))
	})

	t.Run("counts a kubectl server error", func(t *testing.T) {
		assert.Equal(t, []string{`Error from server (NotFound): pods "alpha" not found`}, errorsOf(`Error from server (NotFound): pods "alpha" not found`))
	})

	t.Run("counts a docker daemon error", func(t *testing.T) {
		assert.Equal(t, []string{`Error response from daemon: No such container: alpha`}, errorsOf(`Error response from daemon: No such container: alpha`))
	})

	t.Run("accepts a program path prefix", func(t *testing.T) {
		assert.Equal(t, []string{`/bin/sh: 1: foo: not found`}, errorsOf(`/bin/sh: 1: foo: not found`))
	})

	t.Run("accepts an all capitals prefix", func(t *testing.T) {
		assert.Equal(t, []string{`ERROR: something failed`}, errorsOf(`ERROR: something failed`))
	})

	t.Run("accepts a compiler error code", func(t *testing.T) {
		assert.Equal(t, []string{`error[E0425]: cannot find value`}, errorsOf(`error[E0425]: cannot find value`))
	})

	t.Run("accepts an exception name", func(t *testing.T) {
		assert.Equal(t, []string{`TypeError: cannot read properties of undefined`}, errorsOf(`TypeError: cannot read properties of undefined`))
	})

	t.Run("counts a missing module", func(t *testing.T) {
		assert.Equal(t, []string{`ModuleNotFoundError: No module named 'x'`}, errorsOf(`ModuleNotFoundError: No module named 'x'`))
	})

	t.Run("accepts an error word after a program name", func(t *testing.T) {
		assert.Equal(t, []string{`npm error code ENOENT: failed`}, errorsOf(`npm error code ENOENT: failed`))
	})

	t.Run("ignores a commit subject", func(t *testing.T) {
		assert.Empty(t, errorsOf(`0a1b2c3 fix(openapi): document error responses`))
	})

	t.Run("ignores a function signature", func(t *testing.T) {
		assert.Empty(t, errorsOf(`def is_missing(error: Exception) -> bool:`))
	})

	t.Run("ignores an indented source match behind a path", func(t *testing.T) {
		assert.Empty(t, errorsOf("src/app.py:    # raise if the token is invalid\napi.ts:  // an unexpected error is shown"))
	})

	t.Run("counts an error of a shell builtin", func(t *testing.T) {
		assert.Len(t, errorsOf("(eval):cd:1: no such file or directory: /nope\nzsh:source:1: no such file or directory: ./env"), 2)
	})

	t.Run("counts a database error with two spaces", func(t *testing.T) {
		assert.Len(t, errorsOf("ERROR:  unknown relation \"alpha\"\nFATAL:  password authentication failed for user \"alice\""), 2)
	})

	t.Run("ignores a numbered source match", func(t *testing.T) {
		assert.Empty(t, errorsOf("123:\treturn error or invalid"))
	})

	t.Run("ignores a line without a failure word", func(t *testing.T) {
		assert.Empty(t, errorsOf("alpha: all good\nalpha: errorless run"))
	})

	t.Run("ignores a line without a message start", func(t *testing.T) {
		assert.Empty(t, errorsOf("the build failed"))
	})

	t.Run("ignores an indented line", func(t *testing.T) {
		assert.Empty(t, errorsOf("  fatal: bad revision\n\tfatal: bad revision"))
	})

	t.Run("ignores source lines", func(t *testing.T) {
		source := "case: invalid {\nreturn: failed;\nerror: \"not found\",\n}\nfoo: = x\nalpha: error;\n" +
			"err := errors.New(\"error: failed\")\nmessage = \"error: failed\""

		assert.Empty(t, errorsOf(source))
	})

	t.Run("ignores a too long line", func(t *testing.T) {
		assert.Empty(t, errorsOf("error: "+strings.Repeat("a", maxLineRunes)))
	})

	t.Run("ignores a failure word that is only in quoted text", func(t *testing.T) {
		assert.Empty(t, errorsOf("remote: Create a new pull request for 'fix-invalid-token':"))
	})

	t.Run("ignores a failure word that is only in a path", func(t *testing.T) {
		assert.Empty(t, errorsOf("remote: https://host/x/error"))
	})

	t.Run("finds a failure word beyond the cut of the pattern", func(t *testing.T) {
		found := errorsIn([]sessionextract.Entry{output("alpha: " + strings.Repeat("é", maxPatternRunes) + " failed")})

		require.Len(t, found, 1)
		assert.Len(t, []rune(found[0].pattern), maxPatternRunes)
	})

	t.Run("counts a pattern once per output", func(t *testing.T) {
		assert.Equal(t, []string{"error: invalid 1"}, errorsOf("error: invalid 1\nerror: invalid 2"))
	})

	t.Run("reads a failed output of any tool without a prefix", func(t *testing.T) {
		assert.Equal(t, []string{"String to replace not found in file."}, failedOf("String to replace not found in file."))
	})

	t.Run("reads only the first non-empty line of a failed output", func(t *testing.T) {
		assert.Equal(t, []string{"patch failed"}, failedOf("\n  \r\npatch failed\nerror: not found"))
	})

	t.Run("ignores a failed output whose first line has no failure word", func(t *testing.T) {
		assert.Empty(t, failedOf("see below\nerror: not found"))
	})

	t.Run("ignores a failed output whose first line is indented", func(t *testing.T) {
		assert.Empty(t, failedOf("  patch failed"))
	})

	t.Run("ignores a failed output whose first line is source", func(t *testing.T) {
		assert.Empty(t, failedOf("return failed;"))
	})

	t.Run("ignores a failed output with a too long first line", func(t *testing.T) {
		assert.Empty(t, failedOf("failed "+strings.Repeat("a", maxLineRunes)))
	})

	t.Run("ignores plain output of other tools", func(t *testing.T) {
		entry := sessionextract.Entry{Kind: sessionextract.KindToolOutput, Tool: "reader", Text: "error: not found"}

		assert.Empty(t, errorsIn([]sessionextract.Entry{entry}))
	})

	t.Run("needs a prefix for a failed shell output", func(t *testing.T) {
		entry := output("the build failed\nalpha: failed")
		entry.Failed = true

		assert.Equal(t, []string{"alpha: failed"}, lines(errorsIn([]sessionextract.Entry{entry})))
	})

	t.Run("pairs outputs with their calls by number", func(t *testing.T) {
		found := errorsIn([]sessionextract.Entry{
			numbered(1, call("alpha one")), numbered(2, call("beta two")),
			numbered(2, output("beta: failed")), numbered(1, output("alpha: failed")),
		})

		require.Len(t, found, 2)
		assert.Equal(t, "beta two", found[0].command)
		assert.Equal(t, 2, found[0].entry)
		assert.Equal(t, testTime, found[0].at)
		assert.Equal(t, "alpha one", found[1].command)
	})

	t.Run("leaves the command empty without a call number", func(t *testing.T) {
		found := errorsIn([]sessionextract.Entry{call("alpha one"), output("alpha: failed")})

		require.Len(t, found, 1)
		assert.Empty(t, found[0].command)
	})

	t.Run("leaves the command empty when the call is not there", func(t *testing.T) {
		found := errorsIn([]sessionextract.Entry{numbered(1, call("alpha one")), numbered(2, output("alpha: failed"))})

		require.Len(t, found, 1)
		assert.Empty(t, found[0].command)
	})

	t.Run("keeps the command after outputs that were withheld or empty", func(t *testing.T) {
		log := strings.Join([]string{
			`{"type":"assistant","uuid":"u1","timestamp":"2026-12-01T10:00:00Z","message":{"content":[{"type":"tool_use","id":"1","name":"Bash","input":{"command":"printenv"}}]}}`,
			`{"type":"user","uuid":"u2","timestamp":"2026-12-01T10:00:00Z","message":{"content":[{"type":"tool_result","tool_use_id":"1","content":"A=1"}]}}`,
			`{"type":"assistant","uuid":"u3","timestamp":"2026-12-01T10:00:00Z","message":{"content":[{"type":"tool_use","id":"2","name":"Bash","input":{"command":"true"}}]}}`,
			`{"type":"user","uuid":"u4","timestamp":"2026-12-01T10:00:00Z","message":{"content":[{"type":"tool_result","tool_use_id":"2","content":""}]}}`,
			`{"type":"assistant","uuid":"u5","timestamp":"2026-12-01T10:00:00Z","message":{"content":[{"type":"tool_use","id":"3","name":"Bash","input":{"command":"make alpha"}}]}}`,
			`{"type":"user","uuid":"u6","timestamp":"2026-12-01T10:00:00Z","message":{"content":[{"type":"tool_result","tool_use_id":"3","content":"alpha: failed","is_error":true}]}}`,
		}, "\n") + "\n"
		extractor, err := sessionextract.New(nil)
		require.NoError(t, err)
		extract, err := extractor.Read(claudelog.New("-home-alice"), strings.NewReader(log))
		require.NoError(t, err)
		require.Equal(t, 1, extract.Stats.DroppedSensitive)

		found := errorsIn(extract.Entries)

		require.Len(t, found, 1)
		assert.Equal(t, "make alpha", found[0].command)
	})

	t.Run("cuts the command", func(t *testing.T) {
		found := errorsIn([]sessionextract.Entry{
			numbered(1, call(strings.Repeat("é", maxCommandRunes+1))), numbered(1, output("alpha: failed")),
		})

		require.Len(t, found, 1)
		assert.Equal(t, strings.Repeat("é", maxCommandRunes), found[0].command)
	})
}

func TestNormalise(t *testing.T) {
	t.Run("makes different numbers and paths one pattern", func(t *testing.T) {
		first := normalise("cat: /tmp/alpha/1: error 12")
		second := normalise("cat: ./beta/two.txt: error 7")

		assert.Equal(t, "cat: <path>: error #", first)
		assert.Equal(t, first, second)
	})

	t.Run("replaces hashes and redactions", func(t *testing.T) {
		assert.Equal(t, "fatal: bad # and #", normalise("fatal: bad 0a1b2c3d and [REDACTED]"))
	})

	t.Run("replaces quoted text", func(t *testing.T) {
		assert.Equal(t, `a: "…" "…" "…" "…"`, normalise("a: 'b' \"c\" `d` ‘e’"))
	})

	t.Run("keeps apostrophes inside words", func(t *testing.T) {
		assert.Equal(t, "a: can't read what's there", normalise("a: can't  read what's there"))
	})

	t.Run("makes directly repeated paths one placeholder", func(t *testing.T) {
		assert.Equal(t, "rm: <path> failed <path>", normalise("rm: /a/1 ./b/2\t /c/3 failed /d/4"))
	})

	t.Run("makes different globs one pattern", func(t *testing.T) {
		first := normalise("(eval):1: no matches found: --include=*.go")
		second := normalise("(eval):22: no matches found: Dockerfile*")

		assert.Equal(t, "(eval):#: no matches found: <glob>", first)
		assert.Equal(t, first, second)
	})

	t.Run("keeps a star that is no glob", func(t *testing.T) {
		assert.Equal(t, "error: cannot use p (type *Foo) as *Bar", normalise("error: cannot use p (type *Foo) as *Bar"))
	})

	t.Run("takes everything that matched nothing as the glob", func(t *testing.T) {
		assert.Equal(t, "(eval):#: no matches found: <glob>", normalise("(eval):1: no matches found: https://alpha.test/x?y=1"))
	})
}

func TestHasShellError(t *testing.T) {
	t.Run("shell output with an error line", func(t *testing.T) {
		assert.True(t, HasShellError(output("ok\nalpha: failed")))
	})

	t.Run("shell output without an error line", func(t *testing.T) {
		assert.False(t, HasShellError(output("ok")))
	})

	t.Run("shell call is not an output", func(t *testing.T) {
		assert.False(t, HasShellError(call("alpha: failed")))
	})

	t.Run("failed output of another tool", func(t *testing.T) {
		entry := sessionextract.Entry{Kind: sessionextract.KindToolOutput, Tool: "editor", Text: "alpha: failed", Failed: true}
		assert.False(t, HasShellError(entry))
	})
}
