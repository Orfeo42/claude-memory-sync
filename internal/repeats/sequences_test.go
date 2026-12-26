package repeats

import (
	"io"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"mvdan.cc/sh/v3/syntax"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/extractstore"
	"claude-memory-sync/internal/sessionextract"
)

func stepNames(commands ...string) []string {
	entries := make([]sessionextract.Entry, 0, len(commands))
	for _, command := range commands {
		entries = append(entries, call(command))
	}
	names := make([]string, 0, len(commands))
	for _, current := range stepsIn(entries) {
		names = append(names, current.name)
	}
	return names
}

func logsOf(sessions ...[]string) ([]logKey, map[logKey]*findings) {
	keys := make([]logKey, 0, len(sessions))
	logs := map[logKey]*findings{}
	for i, commands := range sessions {
		key := logKey{session: extractstore.Key{Machine: "alpha-pc", Project: "HOME-alpha", Session: strconv.Itoa(i + 10)}, log: extractstore.MainLog}
		entries := make([]sessionextract.Entry, 0, len(commands))
		for _, command := range commands {
			entries = append(entries, call(command))
		}
		keys = append(keys, key)
		logs[key] = &findings{steps: stepsIn(entries)}
	}
	return keys, logs
}

func patterns(tallies map[string]*tally) []string {
	result := make([]string, 0, len(tallies))
	for pattern := range tallies {
		result = append(result, pattern)
	}
	return result
}

func TestStepsIn(t *testing.T) {
	t.Run("adds subcommands and skips value flags", func(t *testing.T) {
		got := stepNames("git -C /tmp/x status && kubectl --context alpha -n beta get pods; gh --repo=a/b pr list")

		assert.Equal(t, []string{"git status", "kubectl get", "gh pr"}, got)
	})

	t.Run("keeps the program when the argument is not a subcommand", func(t *testing.T) {
		assert.Equal(t, []string{"go", "make", "git"}, stepNames("go ./x; make build", "git --version | wc"))
	})

	t.Run("removes wrappers and assignments", func(t *testing.T) {
		got := stepNames("A=1 sudo -n systemctl restart x; timeout -s KILL 5 just test; env -u X B=2 nohup nice -n 5 make; ls | xargs -n 1 -I {} docker rm {}")

		assert.Equal(t, []string{"systemctl restart", "just test", "make", "docker rm"}, got)
	})

	t.Run("ignores a command lookup", func(t *testing.T) {
		assert.Empty(t, stepNames("command -v docker"))
	})

	t.Run("ignores plumbing and variable programs", func(t *testing.T) {
		assert.Empty(t, stepNames("cd /tmp && echo x | grep y; [ -f a ]; [[ -d b ]]; $TOOL run; \"$TOOL\" y; command ls"))
	})

	t.Run("does not read a heredoc body as commands", func(t *testing.T) {
		got := stepNames("python3 - <<'EOF'\ngit push\nmake deploy\nEOF")

		assert.Equal(t, []string{"python3"}, got)
	})

	t.Run("skips a command that does not parse", func(t *testing.T) {
		assert.Equal(t, []string{"make"}, stepNames("git status 'unterminated", "make"))
	})

	t.Run("skips a function defined in the command", func(t *testing.T) {
		assert.Equal(t, []string{"make"}, stepNames("deploy() { make; }\ndeploy"))
	})

	t.Run("collapses direct repeats over calls", func(t *testing.T) {
		assert.Equal(t, []string{"make", "go test", "make"}, stepNames("make; make", "make; go test", "make"))
	})

	t.Run("ignores other tools", func(t *testing.T) {
		assert.Empty(t, stepsIn([]sessionextract.Entry{{Kind: sessionextract.KindToolCall, Tool: "reader", Text: "make"}}))
	})
}

type panickingParser struct{}

func (panickingParser) Parse(io.Reader, string) (*syntax.File, error) {
	panic("fake parser panic")
}

func TestParseCommand(t *testing.T) {
	zsh := syntax.NewParser(syntax.Variant(syntax.LangZsh))

	t.Run("parses a command", func(t *testing.T) {
		file, err := parseCommand(zsh, panickingParser{}, "make")

		require.NoError(t, err)
		assert.Equal(t, []string{"make"}, commandSteps(file))
	})

	t.Run("treats a panic of the first parser as unparsable", func(t *testing.T) {
		file, err := parseCommand(panickingParser{}, zsh, "make")

		require.ErrorIs(t, err, domain.ErrInternal)
		assert.Nil(t, file)
	})

	t.Run("treats a panic of the fallback parser as unparsable", func(t *testing.T) {
		file, err := parseCommand(zsh, panickingParser{}, "make 'unterminated")

		require.ErrorIs(t, err, domain.ErrInternal)
		assert.Nil(t, file)
	})
}

func TestSequenceTallies(t *testing.T) {
	t.Run("treats any order as one candidate", func(t *testing.T) {
		keys, logs := logsOf([]string{"alpha; beta; gamma"}, []string{"gamma; alpha; beta"}, []string{"gamma; alpha; beta"})

		got := sequenceTallies(keys, logs, 3)

		assert.Equal(t, []string{"alpha + beta + gamma"}, patterns(got))
		assert.Len(t, got["alpha + beta + gamma"].places, 3)
		assert.Equal(t, "gamma → alpha → beta", frequentOrder(got["alpha + beta + gamma"].orders))
	})

	t.Run("removes an everyday step", func(t *testing.T) {
		sessions := make([][]string, 0, everydayFloor+1)
		for range everydayFloor + 1 {
			sessions = append(sessions, []string{"alpha; daily; beta; gamma"})
		}
		keys, logs := logsOf(sessions...)

		got := sequenceTallies(keys, logs, len(sessions))

		assert.Empty(t, got)
	})

	t.Run("keeps a step used in few of many sessions", func(t *testing.T) {
		sessions := make([][]string, 0, everydayFloor+1)
		for range everydayFloor + 1 {
			sessions = append(sessions, []string{"alpha; beta; gamma"})
		}
		keys, logs := logsOf(sessions...)

		got := sequenceTallies(keys, logs, (everydayFloor+1)*everydayFraction)

		assert.Len(t, got, 1)
	})

	t.Run("drops a contained sequence", func(t *testing.T) {
		keys, logs := logsOf([]string{"a1; b1; c1; d1"}, []string{"a1; b1; c1; d1"})

		got := sequenceTallies(keys, logs, 2)

		assert.Equal(t, []string{"a1 + b1 + c1 + d1"}, patterns(got))
	})

	t.Run("keeps a contained sequence seen in more sessions", func(t *testing.T) {
		keys, logs := logsOf([]string{"a1; b1; c1; d1"}, []string{"a1; b1; c1"})

		got := sequenceTallies(keys, logs, 2)

		assert.ElementsMatch(t, []string{"a1 + b1 + c1", "a1 + b1 + c1 + d1"}, patterns(got))
	})

	t.Run("needs distinct steps", func(t *testing.T) {
		keys, logs := logsOf([]string{"alpha; beta; alpha; beta"})

		assert.Empty(t, sequenceTallies(keys, logs, 1))
	})
}

func TestFrequentOrder(t *testing.T) {
	t.Run("breaks ties alphabetically", func(t *testing.T) {
		assert.Equal(t, "a", frequentOrder(map[string]int{"b": 2, "a": 2, "c": 1}))
	})
}
