package repeats

import (
	"io"
	"math/bits"
	"regexp"
	"slices"
	"strings"
	"time"

	"mvdan.cc/sh/v3/syntax"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/sessionextract"
)

const (
	minWindow         = 3
	maxWindow         = 5
	stepSeparator     = " + "
	orderSeparator    = " → "
	flagWithValue     = 2
	timeoutWrapper    = "timeout"
	envWrapper        = "env"
	commandWrapper    = "command"
	subcommandedNames = " gh docker kubectl helm go npm npx yarn pnpm uv just cargo systemctl terraform pacman paru flux "
	assigningWrappers = " env sudo time "
	leadingValueFlags = " -C -n --context -c --namespace -R --repo --kube-context "
	plumbingNames     = " . : [ [[ alias awk basename bash break cat cd continue cp curl cut date df diff dirname du echo eval" +
		" exit export false find git grep head jq kill ln local ls mkdir mv node pgrep popd printf ps pushd python python3 read" +
		" return rg rm sed seq set sh shift sleep sort source tail tar tee test touch tr trap true type uniq unset wait wc which" +
		" xargs zsh "
)

var subcommandPattern = regexp.MustCompile(`^[a-z][\w:-]*$`)

type commandParser interface {
	Parse(source io.Reader, name string) (*syntax.File, error)
}

type step struct {
	name    string
	command string
	entry   int
	at      time.Time
}

func stepsIn(entries []sessionextract.Entry) []step {
	var steps []step
	zsh := syntax.NewParser(syntax.Variant(syntax.LangZsh))
	bash := syntax.NewParser(syntax.Variant(syntax.LangBash))
	for i, entry := range entries {
		if entry.Kind != sessionextract.KindToolCall || entry.Tool != sessionextract.ToolShell {
			continue
		}
		file, err := parseCommand(zsh, bash, entry.Text)
		if err != nil {
			continue
		}
		short := ""
		for _, name := range commandSteps(file) {
			if len(steps) > 0 && steps[len(steps)-1].name == name {
				continue
			}
			if short == "" {
				short = strings.Clone(cutRunes(entry.Text, maxCommandRunes))
			}
			steps = append(steps, step{name: strings.Clone(name), command: short, entry: i, at: entry.Time})
		}
	}
	return steps
}

func parseCommand(zsh, bash commandParser, text string) (*syntax.File, error) {
	var file *syntax.File
	var err error
	func() {
		defer func() {
			if recover() != nil {
				file, err = nil, domain.Error(domain.ErrInternal, "parse shell command panicked")
			}
		}()
		file, err = zsh.Parse(strings.NewReader(text), "")
		if err != nil {
			file, err = bash.Parse(strings.NewReader(text), "")
		}
	}()
	return file, domain.WrapError(err)
}

func commandSteps(file *syntax.File) []string {
	defined := map[string]bool{}
	var calls []*syntax.CallExpr
	syntax.Walk(file, func(node syntax.Node) bool {
		switch typed := node.(type) {
		case *syntax.FuncDecl:
			if typed.Name != nil {
				defined[typed.Name.Value] = true
			}
			for _, name := range typed.Names {
				defined[name.Value] = true
			}
		case *syntax.CallExpr:
			calls = append(calls, typed)
		}
		return true
	})

	var names []string
	for _, call := range calls {
		args := unwrap(call.Args)
		if len(args) == 0 {
			continue
		}
		program := programName(args[0])
		if program == "" || defined[program] || listed(plumbingNames, program) {
			continue
		}
		names = append(names, stepName(program, args[1:]))
	}
	return names
}

func listed(list, name string) bool {
	return !strings.Contains(name, " ") && strings.Contains(list, " "+name+" ")
}

func programName(word *syntax.Word) string {
	literal := strings.TrimPrefix(word.Lit(), `\`)
	return literal[strings.LastIndexByte(literal, '/')+1:]
}

func unwrap(args []*syntax.Word) []*syntax.Word {
	for len(args) > 0 {
		wrapper := programName(args[0])
		valueFlags := ""
		switch wrapper {
		case commandWrapper, "time", "nohup":
		case "sudo":
			valueFlags = " -u -g "
		case "nice":
			valueFlags = " -n "
		case "xargs":
			valueFlags = " -I -n -P -L -d "
		case envWrapper:
			valueFlags = " -u "
		case timeoutWrapper:
			valueFlags = " -s -k "
		default:
			return args
		}
		args = skipOptions(wrapper, valueFlags, args[1:])
	}
	return args
}

func skipOptions(wrapper, valueFlags string, args []*syntax.Word) []*syntax.Word {
	for len(args) > 0 {
		literal := args[0].Lit()
		if wrapper == commandWrapper && (literal == "-v" || literal == "-V") {
			return nil
		}
		width := optionWidth(wrapper, valueFlags, args[0])
		if width == 0 {
			break
		}
		args = args[min(len(args), width):]
	}
	if wrapper == timeoutWrapper && len(args) > 0 {
		return args[1:]
	}
	return args
}

func optionWidth(wrapper, valueFlags string, word *syntax.Word) int {
	literal := word.Lit()
	head, plain := word.Parts[0].(*syntax.Lit)
	switch {
	case listed(valueFlags, literal):
		return flagWithValue
	case strings.HasPrefix(literal, "-"), plain && listed(assigningWrappers, wrapper) && strings.Contains(head.Value, "="):
		return 1
	default:
		return 0
	}
}

func stepName(program string, args []*syntax.Word) string {
	if !listed(subcommandedNames, program) {
		return program
	}
	for i := 0; i < len(args); i++ {
		literal := args[i].Lit()
		switch {
		case listed(leadingValueFlags, literal):
			i++
		case strings.HasPrefix(literal, "-"):
		case subcommandPattern.MatchString(literal):
			return program + " " + literal
		default:
			return program
		}
	}
	return program
}

func sequenceTallies(keys []logKey, logs map[logKey]*findings) map[string]*tally {
	tallies := map[string]*tally{}
	for _, key := range keys {
		addWindows(tallies, key, logs[key].steps)
	}
	dropContained(tallies)
	return tallies
}

func addWindows(tallies map[string]*tally, key logKey, steps []step) {
	sessionID := key.session.ID()
	names := make([]string, len(steps))
	for i, current := range steps {
		names[i] = current.name
	}
	counted := map[string]int{}
	for start := range names {
		for end := start + minWindow; end <= min(start+maxWindow, len(names)); end++ {
			set := slices.Compact(slices.Sorted(slices.Values(names[start:end])))
			if len(set) < end-start {
				break
			}
			pattern := strings.Join(set, stepSeparator)
			if start < counted[pattern] {
				continue
			}
			counted[pattern] = end
			current, ok := tallies[pattern]
			if !ok {
				current = &tally{steps: set, orders: map[string]int{}}
				tallies[pattern] = current
			}
			order := strings.Join(names[start:end], orderSeparator)
			current.orders[order]++
			first := steps[start]
			current.add(key.session, Place{
				SessionID: sessionID,
				Machine:   key.session.Machine,
				Project:   key.session.Project,
				Log:       key.log,
				Entry:     first.entry,
				Time:      first.at,
				Text:      order,
				Command:   first.command,
			})
		}
	}
}

func dropContained(tallies map[string]*tally) {
	var contained []string
	for _, longer := range tallies {
		size := len(longer.steps)
		sessions := make(map[string]bool, len(longer.places))
		for _, place := range longer.places {
			sessions[place.SessionID] = true
		}
		for mask := 1; mask < 1<<size; mask++ {
			chosen := bits.OnesCount(uint(mask))
			if chosen < minWindow || chosen >= size {
				continue
			}
			pattern := strings.Join(pick(longer.steps, mask), stepSeparator)
			shorter, ok := tallies[pattern]
			if ok && !slices.ContainsFunc(shorter.places, func(place Place) bool { return !sessions[place.SessionID] }) {
				contained = append(contained, pattern)
			}
		}
	}
	for _, pattern := range contained {
		delete(tallies, pattern)
	}
}

func pick(steps []string, mask int) []string {
	picked := make([]string, 0, len(steps))
	for i, name := range steps {
		if mask&(1<<i) != 0 {
			picked = append(picked, name)
		}
	}
	return picked
}

func frequentOrder(orders map[string]int) string {
	best := ""
	for order, count := range orders {
		if count > orders[best] || (count == orders[best] && order < best) {
			best = order
		}
	}
	return best
}
