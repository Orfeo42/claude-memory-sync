package skillreview

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/layout"
)

const hiddenChar = "\u200b"

func skillText(name, description string) []byte {
	return []byte("---\nname: " + name + "\ndescription: " + description + "\n---\nBody\n")
}

func testFacts() Facts {
	return Facts{
		UsageCovered: true,
		Skills: map[string]Skill{
			"alpha-tool":  {Name: "alpha-tool", Content: skillText("alpha-tool", "Alpha"), AgeDays: 200},
			"beta-guide":  {Name: "beta-guide", Content: skillText("beta-guide", "Beta"), AgeDays: 200},
			"gamma-extra": {Name: "gamma-extra", Content: skillText("gamma-extra", "Gamma"), ExtraFiles: 2, AgeDays: 200},
			"delta-used":  {Name: "delta-used", Content: skillText("delta-used", "Delta"), Uses: 3, AgeDays: 200},
			"eps-new":     {Name: "eps-new", Content: skillText("eps-new", "Eps"), AgeDays: 10},
			"zeta-wait":   {Name: "zeta-wait", Content: skillText("zeta-wait", "Zeta"), Pending: true, AgeDays: 200},
		},
	}
}

func TestTarget(t *testing.T) {
	if got := Target("alpha-tool"); got != layout.Skill("alpha-tool") {
		t.Fatalf("got %q", got)
	}
}

func TestCatalogue(t *testing.T) {
	skills := []Skill{
		{Name: "beta-guide", Content: []byte("no frontmatter\n"), Uses: 2},
		{Name: "alpha-tool", Content: []byte("---\nname: alpha-tool\ndescription: |\n  first\n  second\n---\nx\n"), ExtraFiles: 1},
	}
	want := "alpha-tool | uses: 0 | lines: 7 | extra files: 1 | first second\n" +
		"beta-guide | uses: 2 | lines: 1 | extra files: 0 | (no description)\n"
	if got := Catalogue(skills); got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	if got := Catalogue(nil); got != "" {
		t.Fatalf("got %q", got)
	}
}

func TestParsePlan(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []Candidate
	}{
		{"empty", "", nil},
		{"nothing", "\nNOTHING\n", nil},
		{"fenced nothing", "```\nNOTHING\n```", nil},
		{"merge", "===MERGE: alpha-tool <= beta-guide, gamma-extra===\nsame job\nsecond line\n===END===\n", []Candidate{
			{Action: ActionMerge, Skills: []string{"alpha-tool", "beta-guide", "gamma-extra"}, Reason: "same job second line"},
		}},
		{"all kinds fenced", "```text\n===SPLIT: a1===\nbig\n===END===\n\n===GENERALISE: b1===\nnarrow\n===END===\n===RETIRE: c1===\nold\n===END===\n```", []Candidate{
			{Action: ActionSplit, Skills: []string{"a1"}, Reason: "big"},
			{Action: ActionGeneralise, Skills: []string{"b1"}, Reason: "narrow"},
			{Action: ActionRetire, Skills: []string{"c1"}, Reason: "old"},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParsePlan(strings.NewReader(tt.in))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %#v want %#v", got, tt.want)
			}
		})
	}
}

func TestParsePlanErrors(t *testing.T) {
	tests := []struct {
		name string
		in   string
		line string
	}{
		{"unknown header", "ok\n", "line 1"},
		{"other header", "===FOO: a===\nr\n===END===\n", "line 1"},
		{"missing end", "\n===RETIRE: a===\nr\n", "line 2"},
		{"empty name", "===RETIRE: ===\nr\n===END===\n", "line 1"},
		{"malformed marker", "===RETIRE: a\nr\n===END===\n", "line 1"},
		{"merge without arrow", "===MERGE: a===\nr\n===END===\n", "line 1"},
		{"merge without others", "===MERGE: a <= ===\nr\n===END===\n", "line 1"},
		{"empty reason", "===RETIRE: a===\n===END===\n", "line 1"},
		{"text outside", "===RETIRE: a===\nr\n===END===\nstray\n", "line 4"},
		{"fenced line offset", "```\n===RETIRE: a===\nr\n```", "line 2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParsePlan(strings.NewReader(tt.in))
			if !errors.Is(err, domain.ErrValidation) {
				t.Fatalf("got %v", err)
			}
			if !strings.Contains(err.Error(), tt.line) {
				t.Fatalf("error %q lacks %q", err, tt.line)
			}
		})
	}
}

func TestParseRewrite(t *testing.T) {
	got, err := ParseRewrite(strings.NewReader("```\n===SKILL: alpha-tool===\nline one\n\nline two\n===END===\n===SKILL: beta-guide===\nx\n===END===\n```"))
	if err != nil {
		t.Fatal(err)
	}
	want := []File{
		{Name: "alpha-tool", Content: []byte("line one\n\nline two\n")},
		{Name: "beta-guide", Content: []byte("x\n")},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v", got)
	}
	for _, in := range []string{"", "NOTHING"} {
		files, err := ParseRewrite(strings.NewReader(in))
		if err != nil || files != nil {
			t.Fatalf("got %v %v", files, err)
		}
	}
}

func TestParseRewriteErrors(t *testing.T) {
	tests := []struct {
		name string
		in   string
		line string
	}{
		{"duplicate", "===SKILL: a===\nx\n===END===\n===SKILL: a===\ny\n===END===\n", "line 4"},
		{"missing end", "===SKILL: a===\nx\n", "line 1"},
		{"empty body", "===SKILL: a===\n\n===END===\n", "line 1"},
		{"empty name", "===SKILL: ===\nx\n===END===\n", "line 1"},
		{"text outside", "hello\n", "line 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseRewrite(strings.NewReader(tt.in))
			if !errors.Is(err, domain.ErrValidation) {
				t.Fatalf("got %v", err)
			}
			if !strings.Contains(err.Error(), tt.line) {
				t.Fatalf("error %q lacks %q", err, tt.line)
			}
		})
	}
}

func TestCheck(t *testing.T) {
	merge := func(names ...string) Candidate { return Candidate{Action: ActionMerge, Skills: names} }
	retire := func(name string) Candidate { return Candidate{Action: ActionRetire, Skills: []string{name}} }
	tests := []struct {
		name  string
		cands []Candidate
		max   int
		cover bool
		want  []string
	}{
		{"unknown", []Candidate{retire("nope")}, 0, true, []string{"unknown skill nope"}},
		{"merge repeated", []Candidate{merge("alpha-tool", "alpha-tool")}, 0, true, []string{"merge needs two different skills"}},
		{"merge single", []Candidate{merge("alpha-tool")}, 0, true, []string{"merge needs two different skills"}},
		{
			"already used",
			[]Candidate{merge("alpha-tool", "beta-guide"), {Action: ActionGeneralise, Skills: []string{"beta-guide"}}},
			0, true,
			[]string{"", "skill already in another change: beta-guide"},
		},
		{"rejected does not take", []Candidate{retire("delta-used"), retire("alpha-tool")}, 0, true, []string{"delta-used was used", ""}},
		{"pending", []Candidate{{Action: ActionSplit, Skills: []string{"zeta-wait"}}}, 0, true, []string{"proposal waiting for zeta-wait"}},
		{"merge extra on merged away", []Candidate{merge("alpha-tool", "gamma-extra")}, 0, true, []string{"gamma-extra has files besides " + layout.SkillFileName()}},
		{"merge extra on kept ok", []Candidate{merge("gamma-extra", "alpha-tool")}, 0, true, []string{""}},
		{"retire extra", []Candidate{retire("gamma-extra")}, 0, true, []string{"gamma-extra has files besides " + layout.SkillFileName()}},
		{"retire no usage", []Candidate{retire("alpha-tool")}, 0, false, []string{"usage data does not cover the window"}},
		{"retire used", []Candidate{retire("delta-used")}, 0, true, []string{"delta-used was used"}},
		{"retire new", []Candidate{retire("eps-new")}, 0, true, []string{"eps-new is too new"}},
		{"retire ok", []Candidate{retire("alpha-tool")}, 0, true, []string{""}},
		{"limit", []Candidate{retire("alpha-tool"), retire("beta-guide")}, 1, true, []string{"", "over the limit for one run"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			facts := testFacts()
			facts.UsageCovered = tt.cover
			facts.MaxCandidates = tt.max
			got := Check(tt.cands, facts)
			if len(got) != len(tt.want) {
				t.Fatalf("got %d results", len(got))
			}
			for i, want := range tt.want {
				if got[i].Reason != want {
					t.Errorf("candidate %d: got %q want %q", i, got[i].Reason, want)
				}
			}
		})
	}
}

func TestResolve(t *testing.T) {
	good := func(name string) File { return File{Name: name, Content: skillText(name, "Changed")} }
	mergeC := Candidate{Action: ActionMerge, Skills: []string{"alpha-tool", "beta-guide"}}
	genC := Candidate{Action: ActionGeneralise, Skills: []string{"alpha-tool"}}
	splitC := Candidate{Action: ActionSplit, Skills: []string{"alpha-tool"}}
	retireC := Candidate{Action: ActionRetire, Skills: []string{"alpha-tool"}}
	tests := []struct {
		name   string
		c      Candidate
		files  []File
		change Change
		reason string
	}{
		{"retire", retireC, nil, Change{Delete: []string{"alpha-tool"}}, ""},
		{"retire with files", retireC, []File{good("alpha-tool")}, Change{}, "retire must not return files"},
		{"merge", mergeC, []File{good("alpha-tool")}, Change{Write: []File{good("alpha-tool")}, Delete: []string{"beta-guide"}}, ""},
		{"merge wrong name", mergeC, []File{good("beta-guide")}, Change{}, "merge must return exactly the kept skill"},
		{"merge two files", mergeC, []File{good("alpha-tool"), good("beta-guide")}, Change{}, "merge must return exactly the kept skill"},
		{"merge bad content", mergeC, []File{{Name: "alpha-tool", Content: []byte("plain\n")}}, Change{}, "alpha-tool: invalid skill frontmatter"},
		{"merge empty content", mergeC, []File{{Name: "alpha-tool"}}, Change{}, "alpha-tool: empty content"},
		{"merge wrong frontmatter name", mergeC, []File{{Name: "alpha-tool", Content: skillText("other-name", "d")}}, Change{}, "alpha-tool: invalid skill frontmatter"},
		{"merge secret", mergeC, []File{{Name: "alpha-tool", Content: []byte("---\nname: alpha-tool\ndescription: d\n---\nAKIAIOSFODNN7EXAMPLE\n")}}, Change{}, "alpha-tool: secret detected"},
		{"merge hidden", mergeC, []File{{Name: "alpha-tool", Content: []byte("---\nname: alpha-tool\ndescription: d\n---\nx" + hiddenChar + "y\n")}}, Change{}, "alpha-tool: hidden characters"},
		{"generalise", genC, []File{good("alpha-tool")}, Change{Write: []File{good("alpha-tool")}}, ""},
		{"generalise same", genC, []File{{Name: "alpha-tool", Content: skillText("alpha-tool", "Alpha")}}, Change{}, "no change"},
		{"generalise two files", genC, []File{good("alpha-tool"), good("acme-release")}, Change{}, "generalise must return exactly the skill"},
		{"generalise no files", genC, nil, Change{}, "generalise must return exactly the skill"},
		{"generalise rename", genC, []File{good("release-checklist")}, Change{Write: []File{good("release-checklist")}, Delete: []string{"alpha-tool"}}, ""},
		{"generalise rename invalid name", genC, []File{good("Bad_Name")}, Change{}, "Bad_Name is not a valid skill name"},
		{"generalise rename existing", genC, []File{good("beta-guide")}, Change{}, "beta-guide already exists"},
		{"generalise rename extra files", Candidate{Action: ActionGeneralise, Skills: []string{"gamma-extra"}}, []File{good("release-checklist")}, Change{}, "gamma-extra has files besides " + layout.SkillFileName()},
		{
			"split", splitC,
			[]File{good("zz-part"), good("alpha-tool"), good("aa-part")},
			Change{Write: []File{good("alpha-tool"), good("aa-part"), good("zz-part")}},
			"",
		},
		{"split one file", splitC, []File{good("alpha-tool")}, Change{}, "split must return at least two skills"},
		{"split no original", splitC, []File{good("aa-part"), good("bb-part")}, Change{}, "split must return exactly one file for alpha-tool"},
		{"split duplicate original", splitC, []File{good("alpha-tool"), good("alpha-tool")}, Change{}, "split must return exactly one file for alpha-tool"},
		{"split existing", splitC, []File{good("alpha-tool"), good("beta-guide")}, Change{}, "beta-guide already exists"},
		{"split bad name", splitC, []File{good("alpha-tool"), good("Bad_Name")}, Change{}, "Bad_Name is not a valid skill name"},
		{"split bad content", splitC, []File{good("alpha-tool"), {Name: "aa-part", Content: []byte("x\n")}}, Change{}, "aa-part: invalid skill frontmatter"},
		{"unknown action", Candidate{Action: "other", Skills: []string{"alpha-tool"}}, nil, Change{}, "unknown action"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			change, reason := Resolve(tt.c, tt.files, testFacts())
			if reason != tt.reason {
				t.Fatalf("reason got %q want %q", reason, tt.reason)
			}
			if !reflect.DeepEqual(change, tt.change) {
				t.Fatalf("got %#v want %#v", change, tt.change)
			}
		})
	}
}

func TestReason(t *testing.T) {
	t.Run("merge", func(t *testing.T) {
		got := Reason(Candidate{Action: ActionMerge, Skills: []string{"a", "b", "c"}, Reason: "same"})
		if got != "Merge `b`, `c` into `a`: same" {
			t.Fatal(got)
		}
	})

	t.Run("split", func(t *testing.T) {
		got := Reason(Candidate{Action: ActionSplit, Skills: []string{"a"}, Reason: "too big"})
		if got != "Split `a`: too big" {
			t.Fatal(got)
		}
	})

	t.Run("generalise", func(t *testing.T) {
		got := Reason(Candidate{Action: ActionGeneralise, Skills: []string{"a"}, Reason: "too narrow"})
		if got != "Generalise `a`: too narrow" {
			t.Fatal(got)
		}
	})

	t.Run("retire", func(t *testing.T) {
		got := Reason(Candidate{Action: ActionRetire, Skills: []string{"a"}, Reason: "unused"})
		if got != "Retire `a`: unused" {
			t.Fatal(got)
		}
	})
}

func TestNotes(t *testing.T) {
	t.Run("merge", func(t *testing.T) {
		c := Candidate{Action: ActionMerge, Skills: []string{"a", "b", "c"}}
		got := Notes(c, Change{Write: []File{{Name: "a"}}, Delete: []string{"b", "c"}})
		want := map[string]string{"a": "now also covers `b`, `c`", "b": "merged into `a`", "c": "merged into `a`"}
		if !reflect.DeepEqual(got, want) {
			t.Fatal(got)
		}
	})

	t.Run("split", func(t *testing.T) {
		c := Candidate{Action: ActionSplit, Skills: []string{"a"}}
		got := Notes(c, Change{Write: []File{{Name: "a"}, {Name: "x"}, {Name: "y"}}})
		want := map[string]string{"a": "narrowed; the rest moves to `x`, `y`", "x": "split out of `a`", "y": "split out of `a`"}
		if !reflect.DeepEqual(got, want) {
			t.Fatal(got)
		}
	})

	t.Run("generalise", func(t *testing.T) {
		c := Candidate{Action: ActionGeneralise, Skills: []string{"a"}}
		got := Notes(c, Change{Write: []File{{Name: "a"}}})
		if !reflect.DeepEqual(got, map[string]string{"a": "generalised"}) {
			t.Fatal(got)
		}
	})

	t.Run("generalise with rename", func(t *testing.T) {
		c := Candidate{Action: ActionGeneralise, Skills: []string{"acme-release-checklist"}}
		got := Notes(c, Change{Write: []File{{Name: "release-checklist"}}, Delete: []string{"acme-release-checklist"}})
		want := map[string]string{"release-checklist": "generalised from `acme-release-checklist`", "acme-release-checklist": "renamed to `release-checklist`"}
		if !reflect.DeepEqual(got, want) {
			t.Fatal(got)
		}
	})

	t.Run("retire", func(t *testing.T) {
		c := Candidate{Action: ActionRetire, Skills: []string{"a"}}
		got := Notes(c, Change{Delete: []string{"a"}})
		if !reflect.DeepEqual(got, map[string]string{"a": "retired: no use in 90 days"}) {
			t.Fatal(got)
		}
	})
}
