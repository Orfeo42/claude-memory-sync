package repeats

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/sessionextract"
)

var testTime = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

func call(command string) sessionextract.Entry {
	return sessionextract.Entry{Time: testTime, Kind: sessionextract.KindToolCall, Tool: sessionextract.ToolShell, Text: command}
}

func output(text string) sessionextract.Entry {
	return sessionextract.Entry{Time: testTime, Kind: sessionextract.KindToolOutput, Tool: sessionextract.ToolShell, Text: text}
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

	t.Run("pairs parallel calls with their outputs in order", func(t *testing.T) {
		found := errorsIn([]sessionextract.Entry{
			call("alpha one"), call("beta two"), output("alpha: failed"), output("beta: failed"), output("gamma: failed"),
		})

		require.Len(t, found, 3)
		assert.Equal(t, "alpha one", found[0].command)
		assert.Equal(t, 2, found[0].entry)
		assert.Equal(t, "beta two", found[1].command)
		assert.Empty(t, found[2].command)
		assert.Equal(t, testTime, found[0].at)
	})

	t.Run("cuts the command", func(t *testing.T) {
		found := errorsIn([]sessionextract.Entry{call(strings.Repeat("é", maxCommandRunes+1)), output("alpha: failed")})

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

	t.Run("cuts to the limit", func(t *testing.T) {
		assert.Len(t, []rune(normalise(strings.Repeat("é", maxPatternRunes+5))), maxPatternRunes)
	})
}
