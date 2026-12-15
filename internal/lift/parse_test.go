package lift

import (
	"errors"
	"strings"
	"testing"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/layout"
)

func TestParse(t *testing.T) {
	full := "===SKILL: deploy-app===\n---\nname: deploy-app\n---\nbody\n===END===\nsources: " + layout.Note("HOME-dev-app", "s.md") + ", " + layout.Note("HOME-dev-lib", "t.md") + "\ncovers: " + layout.Note("HOME-dev-app", "x.md") + ", " + layout.Note("HOME-dev-lib", "y.md") + "\n\n" +
		"===RULE: git.md===\nrule text\n===END===\n\nsources:" + layout.Note("HOME-dev-app", "z.md") + "\n\n" +
		"===COVERED: " + layout.Rule("git.md") + " <= " + layout.Note("HOME-dev-app", "q.md") + ", " + layout.Note("HOME-dev-lib", "r.md") + "===\n"
	tests := []struct {
		name string
		in   string
		want []Op
	}{
		{name: "empty", in: "", want: nil},
		{name: "blank", in: "\n \n", want: nil},
		{name: "nothing", in: "\nNOTHING\n", want: nil},
		{name: "fenced nothing", in: "```\nNOTHING\n```\n", want: nil},
		{name: "all forms", in: full, want: []Op{
			{Kind: KindSkill, Target: layout.Skill("deploy-app"), Content: []byte("---\nname: deploy-app\n---\nbody\n"), Sources: []string{layout.Note("HOME-dev-app", "s.md"), layout.Note("HOME-dev-lib", "t.md")}, Covers: []string{layout.Note("HOME-dev-app", "x.md"), layout.Note("HOME-dev-lib", "y.md")}},
			{Kind: KindRule, Target: layout.Rule("git.md"), Content: []byte("rule text\n"), Sources: []string{layout.Note("HOME-dev-app", "z.md")}},
			{Kind: KindCovered, Target: layout.Rule("git.md"), Covers: []string{layout.Note("HOME-dev-app", "q.md"), layout.Note("HOME-dev-lib", "r.md")}},
		}},
		{name: "fenced", in: "```markdown\n" + full + "```\n", want: []Op{
			{Kind: KindSkill, Target: layout.Skill("deploy-app"), Content: []byte("---\nname: deploy-app\n---\nbody\n"), Sources: []string{layout.Note("HOME-dev-app", "s.md"), layout.Note("HOME-dev-lib", "t.md")}, Covers: []string{layout.Note("HOME-dev-app", "x.md"), layout.Note("HOME-dev-lib", "y.md")}},
			{Kind: KindRule, Target: layout.Rule("git.md"), Content: []byte("rule text\n"), Sources: []string{layout.Note("HOME-dev-app", "z.md")}},
			{Kind: KindCovered, Target: layout.Rule("git.md"), Covers: []string{layout.Note("HOME-dev-app", "q.md"), layout.Note("HOME-dev-lib", "r.md")}},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(strings.NewReader(tt.in))
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			if len(got) != len(tt.want) {
				t.Fatalf("got %d ops, want %d", len(got), len(tt.want))
			}
			for i := range got {
				if got[i].Kind != tt.want[i].Kind || got[i].Target != tt.want[i].Target ||
					string(got[i].Content) != string(tt.want[i].Content) || strings.Join(got[i].Sources, "|") != strings.Join(tt.want[i].Sources, "|") || strings.Join(got[i].Covers, "|") != strings.Join(tt.want[i].Covers, "|") {
					t.Errorf("op %d = %+v, want %+v", i, got[i], tt.want[i])
				}
			}
		})
	}
}

func TestParseErrors(t *testing.T) {
	tests := []struct {
		name string
		in   string
		line string
	}{
		{name: "stray line", in: "hello\n", line: "line 1"},
		{name: "nothing with ops", in: "NOTHING\n===COVERED: a <= b===\nNOTHING\n", line: "line 1"},
		{name: "unterminated", in: "\n===SKILL: a===\ntext\n", line: "line 2"},
		{name: "missing sources", in: "===RULE: a.md===\nx\n===END===\n", line: "line 3"},
		{name: "covers without sources", in: "===RULE: a.md===\nx\n===END===\ncovers: a\n", line: "line 4"},
		{name: "covers before sources", in: "===RULE: a.md===\nx\n===END===\ncovers: a\nsources: b\n", line: "line 4"},
		{name: "wrong line after end", in: "===RULE: a.md===\nx\n===END===\nfoo\n", line: "line 4"},
		{name: "empty sources", in: "===RULE: a.md===\nx\n===END===\nsources:  , \n", line: "line 4"},
		{name: "empty covers", in: "===RULE: a.md===\nx\n===END===\nsources: a\ncovers:  , \n", line: "line 5"},
		{name: "empty name", in: "===SKILL: ===\nx\n===END===\nsources: a\n", line: "line 1"},
		{name: "malformed covered", in: "===COVERED: a===\n", line: "line 1"},
		{name: "covered without covers", in: "===COVERED: a <= ===\n", line: "line 1"},
		{name: "fenced line number", in: "```\nbad\n```\n", line: "line 2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse(strings.NewReader(tt.in))
			if !errors.Is(err, domain.ErrValidation) {
				t.Fatalf("err = %v, want ErrValidation", err)
			}
			if !strings.Contains(err.Error(), tt.line) {
				t.Errorf("err %q does not contain %q", err, tt.line)
			}
		})
	}
}
