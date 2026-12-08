package lift

import (
	"reflect"
	"strings"
	"testing"
)

func TestFormatRoundTrip(t *testing.T) {
	tests := []struct {
		name string
		op   Op
	}{
		{"skill with covers", Op{Kind: KindSkill, Target: "global/skills/deploy-app/SKILL.md", Content: skillContent("deploy-app"), Sources: []string{noteApp, noteLib}, Covers: []string{noteLib}}},
		{"rule without covers", Op{Kind: KindRule, Target: "global/rules/go-style.md", Content: []byte("---\npaths:\n  - \"**/*.go\"\n---\nuse go\n"), Sources: []string{noteApp, noteLib}}},
		{"covered", Op{Kind: KindCovered, Target: "global/rules/git.md", Covers: []string{noteApp, noteLib}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(strings.NewReader(Format(tt.op)))
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			if len(got) != 1 || !reflect.DeepEqual(got[0], tt.op) {
				t.Errorf("got %+v, want %+v", got, tt.op)
			}
		})
	}
}

func TestFormatAddsFinalNewline(t *testing.T) {
	op := Op{Kind: KindRule, Target: "global/rules/x.md", Content: []byte("text"), Sources: []string{noteApp}}
	if !strings.Contains(Format(op), "text\n===END===\n") {
		t.Errorf("got %q", Format(op))
	}
}
