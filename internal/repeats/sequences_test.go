package repeats

import (
	"io"
	"slices"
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
		got := stepNames("flux -n x get all && kubectl --context alpha -n beta get pods; gh --repo=a/b pr list")

		assert.Equal(t, []string{"flux get", "kubectl get", "gh pr"}, got)
	})

	t.Run("keeps the program when the argument is not a subcommand", func(t *testing.T) {
		assert.Equal(t, []string{"go", "make", "helm"}, stepNames("go ./x; make build", "helm --version | wc"))
	})

	t.Run("removes wrappers and assignments", func(t *testing.T) {
		got := stepNames("A=1 sudo -n systemctl restart x; timeout -s KILL 5 just test; env -u X B=2 nohup nice -n 5 make; ls | xargs -n 1 -I {} docker rm {}")

		assert.Equal(t, []string{"systemctl restart", "just test", "make", "docker rm"}, got)
	})

	t.Run("removes assignments after every wrapper", func(t *testing.T) {
		got := stepNames("sudo FOO=bar systemctl restart x; time A=1 just test; nice -n 5 B=2 make build; " +
			"sudo -u alice C=\"a b\" D=$HOME docker ps; command E=1 flux get all; nohup F=1 helm list; " +
			"xargs G=1 kubectl get; timeout 5 H=1 cargo test")

		assert.Equal(t, []string{"systemctl restart", "just test", "make", "docker ps", "flux get", "helm list", "kubectl get", "cargo test"}, got)
	})

	t.Run("skips the value of the kube context flag", func(t *testing.T) {
		assert.Equal(t, []string{"helm upgrade"}, stepNames("helm --kube-context a upgrade x"))
	})

	t.Run("ignores a command lookup", func(t *testing.T) {
		assert.Empty(t, stepNames("command -v docker"))
	})

	t.Run("ignores plumbing and variable programs", func(t *testing.T) {
		assert.Empty(t, stepNames("cd /tmp && echo x | grep y; [ -f a ]; [[ -d b ]]; $TOOL run; \"$TOOL\" y; command ls"))
	})

	t.Run("ignores every git command", func(t *testing.T) {
		assert.Empty(t, stepNames("git status; git -C /tmp/x push; /usr/bin/git --version"))
	})

	t.Run("ignores shells, interpreters and inspection commands", func(t *testing.T) {
		got := stepNames("break; continue; : ; seq 3; which a; type b; pgrep c; pushd d; popd; alias e; ps; du; df; tar x; ln a b",
			"python a.py; python3 b.py; bash c; sh d; zsh e; node f; curl g")

		assert.Empty(t, got)
	})

	t.Run("does not read a heredoc body as commands", func(t *testing.T) {
		got := stepNames("mysql - <<'EOF'\ngo build\nmake deploy\nEOF")

		assert.Equal(t, []string{"mysql"}, got)
	})

	t.Run("skips a command that does not parse", func(t *testing.T) {
		assert.Equal(t, []string{"make"}, stepNames("go test 'unterminated", "make"))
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

		got := sequenceTallies(keys, logs)

		assert.Equal(t, []string{"alpha + beta + gamma"}, patterns(got))
		assert.Len(t, got["alpha + beta + gamma"].places, 3)
		assert.Equal(t, "gamma → alpha → beta", frequentOrder(got["alpha + beta + gamma"].orders))
	})

	t.Run("lists a sequence run in every session", func(t *testing.T) {
		sessions := slices.Repeat([][]string{{"alpha; beta; gamma"}}, 80)
		keys, logs := logsOf(sessions...)

		got := sequenceTallies(keys, logs)

		require.Equal(t, []string{"alpha + beta + gamma"}, patterns(got))
		assert.Len(t, got["alpha + beta + gamma"].places, 80)
		assert.Equal(t, 80, got["alpha + beta + gamma"].count)
	})

	t.Run("counts overlapping windows of a pattern once", func(t *testing.T) {
		keys, logs := logsOf([]string{"a1; b1; c1; a1; b1; c1; a1; b1; c1"})

		got := sequenceTallies(keys, logs)

		require.Contains(t, got, "a1 + b1 + c1")
		assert.Equal(t, 3, got["a1 + b1 + c1"].count)
		assert.Equal(t, map[string]int{"a1 → b1 → c1": 3}, got["a1 + b1 + c1"].orders)
	})

	t.Run("counts the same pattern again in another log", func(t *testing.T) {
		keys, logs := logsOf([]string{"a1; b1; c1"}, []string{"a1; b1; c1"})

		got := sequenceTallies(keys, logs)

		assert.Equal(t, 2, got["a1 + b1 + c1"].count)
	})

	t.Run("keeps a contained sequence seen in a session without the longer one", func(t *testing.T) {
		keys, logs := logsOf([]string{"a1; b1; c1; d1"}, []string{"a1; b1; c1; d1"}, []string{"a1; c1; d1"})

		got := sequenceTallies(keys, logs)

		assert.ElementsMatch(t, []string{"a1 + c1 + d1", "a1 + b1 + c1 + d1"}, patterns(got))
	})

	t.Run("drops a contained sequence", func(t *testing.T) {
		keys, logs := logsOf([]string{"a1; b1; c1; d1"}, []string{"a1; b1; c1; d1"})

		got := sequenceTallies(keys, logs)

		assert.Equal(t, []string{"a1 + b1 + c1 + d1"}, patterns(got))
	})

	t.Run("keeps a contained sequence seen in more sessions", func(t *testing.T) {
		keys, logs := logsOf([]string{"a1; b1; c1; d1"}, []string{"a1; b1; c1"})

		got := sequenceTallies(keys, logs)

		assert.ElementsMatch(t, []string{"a1 + b1 + c1", "a1 + b1 + c1 + d1"}, patterns(got))
	})

	t.Run("needs distinct steps", func(t *testing.T) {
		keys, logs := logsOf([]string{"alpha; beta; alpha; beta"})

		assert.Empty(t, sequenceTallies(keys, logs))
	})
}

func TestFrequentOrder(t *testing.T) {
	t.Run("breaks ties alphabetically", func(t *testing.T) {
		assert.Equal(t, "a", frequentOrder(map[string]int{"b": 2, "a": 2, "c": 1}))
	})
}
