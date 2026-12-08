package lift

import (
	"strconv"
	"strings"
	"testing"
)

func skillOp(name string, covers ...string) Op {
	return Op{Kind: KindSkill, Target: "global/skills/" + name + "/SKILL.md", Content: skillContent(name), Covers: covers}
}

func ruleOp(file, content string, covers ...string) Op {
	return Op{Kind: KindRule, Target: "global/rules/" + file, Content: []byte(content), Covers: covers}
}

func TestDecideNew(t *testing.T) {
	scoped := "---\npaths:\n  - \"**/*.go\"\n---\nuse go\n"
	tests := []struct {
		name   string
		op     Op
		want   Decision
		reason string
	}{
		{"new skill", skillOp("deploy-app", noteApp, noteLib), DecisionApply, "new skill"},
		{"new scoped rule", ruleOp("go-style.md", scoped, noteApp, noteLib), DecisionApply, "new rule"},
		{"new unconditional rule", ruleOp("go-style.md", "use go\n", noteApp, noteLib), DecisionReview, "rule would load in every session"},
		{"one project only", skillOp("deploy-app", noteApp, noteApp2), DecisionReject, "fewer than two projects"},
		{"bad skill name", skillOp("Deploy_App", noteApp, noteLib), DecisionReject, "invalid target"},
		{"bad rule name", ruleOp("Go_Style.md", scoped, noteApp, noteLib), DecisionReject, "invalid target"},
		{"rule without md", ruleOp("go-style", scoped, noteApp, noteLib), DecisionReject, "invalid target"},
		{"target outside", Op{Kind: KindRule, Target: "global/other/x.md", Content: []byte("x\n"), Covers: []string{noteApp, noteLib}}, DecisionReject, "invalid target"},
		{"target escapes", Op{Kind: KindRule, Target: "global/rules/../x.md", Content: []byte("x\n"), Covers: []string{noteApp, noteLib}}, DecisionReject, "invalid target"},
		{"skill wrong file", Op{Kind: KindSkill, Target: "global/skills/a/other.md", Content: skillContent("a"), Covers: []string{noteApp, noteLib}}, DecisionReject, "invalid target"},
		{"cover not in notes", skillOp("deploy-app", noteApp, "projects/HOME-dev-lib/memory/ghost.md"), DecisionReject, "invalid cover"},
		{"cover is index", skillOp("deploy-app", noteApp, "projects/HOME-dev-lib/memory/MEMORY.md"), DecisionReject, "invalid cover"},
		{"cover bad form", skillOp("deploy-app", noteApp, "global/rules/x.md"), DecisionReject, "invalid cover"},
		{"empty content", Op{Kind: KindRule, Target: "global/rules/x.md", Covers: []string{noteApp, noteLib}}, DecisionReject, "empty content"},
		{"secret", ruleOp("x.md", "key AKIAIOSFODNN7EXAMPLE here\n", noteApp, noteLib), DecisionReject, "secret detected"},
		{"hidden", ruleOp("x.md", "a"+string(rune(0x200b))+"b\n", noteApp, noteLib), DecisionReject, "hidden characters"},
		{"skill no frontmatter", Op{Kind: KindSkill, Target: "global/skills/a/SKILL.md", Content: []byte("body\n"), Covers: []string{noteApp, noteLib}}, DecisionReject, "invalid skill frontmatter"},
		{"skill wrong name", Op{Kind: KindSkill, Target: "global/skills/a/SKILL.md", Content: skillContent("b"), Covers: []string{noteApp, noteLib}}, DecisionReject, "invalid skill frontmatter"},
		{"skill no description", Op{Kind: KindSkill, Target: "global/skills/a/SKILL.md", Content: []byte("---\nname: a\n---\nx\n"), Covers: []string{noteApp, noteLib}}, DecisionReject, "invalid skill frontmatter"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Decide([]Op{tt.op}, facts(newWorkDir(t)))
			if len(got) != 1 || got[0].Decision != tt.want || got[0].Reason != tt.reason {
				t.Errorf("got %+v, want %s %q", got, tt.want, tt.reason)
			}
		})
	}
}

func TestDecideCoverNotRegular(t *testing.T) {
	dir := newWorkDir(t)
	f := facts(dir)
	f.Notes["projects/HOME-dev-lib/memory/ghost.md"] = true
	got := Decide([]Op{skillOp("deploy-app", noteApp, "projects/HOME-dev-lib/memory/ghost.md")}, f)
	if got[0].Decision != DecisionReject || got[0].Reason != "cover is not a file" {
		t.Errorf("got %+v", got[0])
	}
}

func TestDecideDuplicates(t *testing.T) {
	dir := newWorkDir(t)
	rejectedFirst := Op{Kind: KindRule, Target: "global/rules/Bad.md", Content: []byte("x\n"), Covers: []string{noteApp, noteLib}}
	got := Decide([]Op{
		skillOp("one", noteApp, noteLib),
		skillOp("two", noteApp, noteApp2),
		skillOp("one", noteApp2, noteLib),
		rejectedFirst,
		skillOp("three", noteApp2, noteLib),
	}, facts(dir))
	want := []struct {
		d Decision
		r string
	}{
		{DecisionApply, "new skill"},
		{DecisionReject, "cover already used"},
		{DecisionReject, "cover already used"},
		{DecisionReject, "invalid target"},
		{DecisionReject, "cover already used"},
	}
	for i, w := range want {
		if got[i].Decision != w.d || got[i].Reason != w.r {
			t.Errorf("op %d = %s %q, want %s %q", i, got[i].Decision, got[i].Reason, w.d, w.r)
		}
	}

	got = Decide([]Op{
		skillOp("one", noteApp, noteLib),
		skillOp("one", noteApp2),
	}, facts(dir))
	if got[1].Decision != DecisionReject || got[1].Reason != "target already used" {
		t.Errorf("duplicate target = %+v", got[1])
	}

	got = Decide([]Op{
		rejectedFirst,
		skillOp("one", noteApp, noteLib),
	}, facts(dir))
	if got[1].Decision != DecisionApply {
		t.Errorf("cover of rejected op must stay free: %+v", got[1])
	}
}

func TestDecideCovered(t *testing.T) {
	dir := newWorkDir(t)
	writeFile(t, dir, "global/rules/git.md", "rule\n")
	writeFile(t, dir, "global/skills/deploy/SKILL.md", "skill\n")
	tests := []struct {
		name   string
		target string
		want   Decision
		reason string
	}{
		{"existing rule", "global/rules/git.md", DecisionApply, "already covered"},
		{"existing skill", "global/skills/deploy/SKILL.md", DecisionApply, "already covered"},
		{"missing", "global/rules/none.md", DecisionReject, "covering file missing"},
		{"outside", "projects/HOME-dev-app/memory/deploy.md", DecisionReject, "invalid target"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			op := Op{Kind: KindCovered, Target: tt.target, Covers: []string{noteApp}}
			got := Decide([]Op{op}, facts(dir))
			if got[0].Decision != tt.want || got[0].Reason != tt.reason {
				t.Errorf("got %+v", got[0])
			}
		})
	}
}

func numberedLines(n int, prefix string) string {
	var b strings.Builder
	for i := range n {
		b.WriteString(prefix + strconv.Itoa(i) + "\n")
	}
	return b.String()
}

func TestDecideExisting(t *testing.T) {
	scoped := "---\npaths:\n  - \"**/*.go\"\n---\n"
	base := numberedLines(10, "line ")
	tests := []struct {
		name     string
		old, new string
		want     Decision
		reason   string
	}{
		{"unchanged", base, base, DecisionApply, "unchanged"},
		{"one line replaced is 20 percent", base, strings.Replace(base, "line 3\n", "changed\n", 1), DecisionApply, "small change (20%)"},
		{"threshold boundary", base, strings.Replace(strings.Replace(base, "line 3\n", "c3\n", 1), "line 4\n", "c4\n", 1), DecisionReview, "large change (40%)"},
		{"exactly at threshold", base, strings.Replace(base, "line 3\n", "", 1) + "extra\n" + "extra2\n", DecisionApply, "small change (30%)"},
		{"just above threshold", base, strings.Replace(base, "line 3\n", "", 1) + "e1\ne2\ne3\n", DecisionReview, "large change (40%)"},
		{"lost paths small change", scoped + base, scoped[:0] + "---\nname: x\n---\n" + base, DecisionReview, "rule lost its paths"},
		{"kept paths", scoped + base, scoped + base + "more\n", DecisionApply, "small change (7%)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := newWorkDir(t)
			writeFile(t, dir, "global/rules/go.md", tt.old)
			got := Decide([]Op{ruleOp("go.md", tt.new, noteApp)}, facts(dir))
			if got[0].Decision != tt.want || got[0].Reason != tt.reason {
				t.Errorf("got %s %q, want %s %q", got[0].Decision, got[0].Reason, tt.want, tt.reason)
			}
		})
	}
}

func TestDecideExistingSkill(t *testing.T) {
	dir := newWorkDir(t)
	writeFile(t, dir, "global/skills/deploy-app/SKILL.md", string(skillContent("deploy-app")))
	op := skillOp("deploy-app", noteApp)
	op.Content = append(op.Content, []byte("one more line\nand another\n")...)
	got := Decide([]Op{op}, facts(dir))
	if got[0].Decision != DecisionReview || !strings.HasPrefix(got[0].Reason, "large change") {
		t.Errorf("got %+v", got[0])
	}
	f := facts(dir)
	f.MaxChangePercent = 50
	got = Decide([]Op{op}, f)
	if got[0].Decision != DecisionApply || got[0].Reason != "small change (40%)" {
		t.Errorf("got %+v", got[0])
	}
}

func TestChangePercent(t *testing.T) {
	if got := changePercent("", "a\nb\n"); got != 200 {
		t.Errorf("empty old = %d", got)
	}
	if got := changePercent("a\nb\nc\n", "a\nc\n"); got != 33 {
		t.Errorf("removed line = %d", got)
	}
}

func TestDecideSources(t *testing.T) {
	tests := []struct {
		name    string
		sources []string
		covers  []string
		want    Decision
		reason  string
	}{
		{"sources from two projects, one cover", []string{noteApp, noteLib}, []string{noteLib}, DecisionApply, "new skill"},
		{"sources from two projects, no cover", []string{noteApp, noteLib}, nil, DecisionApply, "new skill"},
		{"sources and cover from one project", []string{noteApp}, []string{noteApp2}, DecisionReject, "fewer than two projects"},
		{"cover adds the second project", []string{noteApp}, []string{noteLib}, DecisionApply, "new skill"},
		{"source not in notes", []string{noteApp, "projects/HOME-dev-lib/memory/ghost.md"}, nil, DecisionReject, "invalid source"},
		{"source is index", []string{noteApp, "projects/HOME-dev-lib/memory/MEMORY.md"}, nil, DecisionReject, "invalid source"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			op := skillOp("deploy-app", tt.covers...)
			op.Sources = tt.sources
			got := Decide([]Op{op}, facts(newWorkDir(t)))
			if got[0].Decision != tt.want || got[0].Reason != tt.reason {
				t.Errorf("got %+v, want %s %q", got[0], tt.want, tt.reason)
			}
		})
	}
}

func TestDecideSourceNotRegular(t *testing.T) {
	f := facts(newWorkDir(t))
	f.Notes["projects/HOME-dev-lib/memory/ghost.md"] = true
	op := skillOp("deploy-app")
	op.Sources = []string{noteApp, "projects/HOME-dev-lib/memory/ghost.md"}
	got := Decide([]Op{op}, f)
	if got[0].Decision != DecisionReject || got[0].Reason != "source is not a file" {
		t.Errorf("got %+v", got[0])
	}
}

func TestDecideSourceShared(t *testing.T) {
	first := skillOp("one", noteLib)
	first.Sources = []string{noteApp, noteLib}
	second := skillOp("two", noteApp2)
	second.Sources = []string{noteApp, noteLib}
	got := Decide([]Op{first, second}, facts(newWorkDir(t)))
	if got[0].Decision != DecisionApply || got[1].Decision != DecisionApply {
		t.Errorf("a source may feed several ops: %+v", got)
	}
}
