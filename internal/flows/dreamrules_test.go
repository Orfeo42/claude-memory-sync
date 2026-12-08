package flows

import (
	"context"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/changes"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/dream"
	"claude-memory-sync/internal/gitutil/gittest"
	"claude-memory-sync/internal/pipeline"
	"claude-memory-sync/internal/pipeline/client"
	"claude-memory-sync/internal/runs"
)

const (
	skillTarget  = "global/skills/git-tips/SKILL.md"
	ruleTarget   = "global/rules/go-style.md"
	ruleExisting = "---\npaths:\n  - \"**/*.go\"\n---\n# Go style\nUse gofmt.\nKeep functions short.\nWrap errors.\n"
	skillOld     = "---\nname: git-tips\ndescription: Use when committing\n---\nCommit small.\n"
)

var dreamRulesSlugLine = regexp.MustCompile(`TOPIC: (\S+)`)

type dreamRulesFake struct {
	selectAnswer string
	plans        map[string][]string
	verdict      string
	selectInputs []string
	planInputs   []string
	planSlugs    []string
	judgeInputs  []string
	proposals    []client.CreateRequest
	createErr    error
}

func newDreamRulesFake() dreamRulesFake {
	return dreamRulesFake{selectAnswer: "NONE", plans: map[string][]string{}, verdict: dreamFactsOK}
}

func (g *dreamRulesFake) run(prompt string) (string, bool) {
	switch {
	case strings.HasPrefix(prompt, "PROMPT:dream-rules-select"):
		g.selectInputs = append(g.selectInputs, prompt)
		return g.selectAnswer, true
	case strings.HasPrefix(prompt, "PROMPT:dream-rules-judge"):
		g.judgeInputs = append(g.judgeInputs, prompt)
		return g.verdict, true
	case strings.HasPrefix(prompt, "PROMPT:dream-rules"):
		slug := dreamRulesSlugLine.FindStringSubmatch(prompt)[1]
		g.planSlugs = append(g.planSlugs, slug)
		g.planInputs = append(g.planInputs, prompt)
		plans := g.plans[slug]
		if len(plans) == 0 {
			return "NOTHING", true
		}
		g.plans[slug] = plans[1:]
		return plans[0], true
	}
	return "", false
}

func (g *dreamRulesFake) create(_ context.Context, req client.CreateRequest) (pipeline.Proposal, error) {
	if g.createErr != nil {
		return pipeline.Proposal{}, g.createErr
	}
	g.proposals = append(g.proposals, req)
	return pipeline.Proposal{ID: "p-1"}, nil
}

func (f *dreamFixture) rulesMarker(t *testing.T) string {
	t.Helper()
	sha, err := dream.RulesMarker(t.Context(), f.cfg.ReposDir)
	require.NoError(t, err)
	return sha
}

func (f *dreamFixture) liftedRecords() []client.CreateChangeRequest {
	var out []client.CreateChangeRequest
	for _, req := range f.created {
		if req.Kind == changes.KindLifted {
			out = append(out, req)
		}
	}
	return out
}

func (f *dreamFixture) stepOutput(t *testing.T, name string) string {
	t.Helper()
	tail := f.rec.stepNamed(name).OutputTail
	require.NotNil(t, tail)
	return *tail
}

func rulesSeed(t *testing.T, extra map[string]string) map[string]string {
	t.Helper()
	pages := map[string]string{"topics/tooling.md": topicSeedFacts("tooling", "", []string{noteA, noteL}, "")}
	for rel, content := range extra {
		pages[rel] = content
	}
	return factsSeed(t, pages)
}

const skillBody = "===SKILL: git-tips===\n---\nname: git-tips\ndescription: Use when committing\n---\nDo the thing.\n===END===\n"

func skillOp(covers ...string) string {
	list := strings.Join(covers, ", ")
	return skillBody + "sources: " + list + "\ncovers: " + list + "\n"
}

func skillSourcesOp(sources []string, covers ...string) string {
	plan := skillBody + "sources: " + strings.Join(sources, ", ") + "\n"
	if len(covers) == 0 {
		return plan
	}
	return plan + "covers: " + strings.Join(covers, ", ") + "\n"
}

func ruleOp(name, body string, covers ...string) string {
	return "===RULE: " + name + "===\n---\npaths:\n  - \"**/*.go\"\n---\n" + body + "===END===\nsources: " + strings.Join(covers, ", ") + "\ncovers: " + strings.Join(covers, ", ") + "\n"
}

func TestRunnerDreamRules(t *testing.T) {
	t.Run("a new skill from notes of two projects is written and the notes are archived", func(t *testing.T) {
		f := newDreamFixture(t, rulesSeed(t, nil))
		f.rules.plans["tooling"] = []string{skillOp(noteA, noteL)}

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		assert.Contains(t, f.read(t, skillTarget), "Do the thing.")
		assert.False(t, f.exists(noteA))
		assert.False(t, f.exists(noteL))
		assert.True(t, f.exists("archive/projects/HOME-dev-app/memory/a.md"))
		assert.True(t, f.exists("archive/projects/HOME-dev-lib/memory/l.md"))
		assert.Equal(t, 1, strings.Count(f.log(t), "dream: rule "+skillTarget))
		records := f.liftedRecords()
		require.Len(t, records, 1)
		assert.Equal(t, "new skill", records[0].Reason)
		assert.Equal(t, "wrote "+skillTarget+", archived 2 notes", records[0].Summary)
		assert.Equal(t, "dream", records[0].Flow)
		assert.Equal(t, "run-1", records[0].RunID)
		assert.Contains(t, records[0].Paths, skillTarget)
		assert.Empty(t, f.rules.selectInputs)
		require.Len(t, f.rules.judgeInputs, 1)
		assert.Contains(t, f.rules.judgeInputs[0], "OPERATION 1: skill "+skillTarget+"\nOLD:\nNEW:\n---\nname: git-tips")
		assert.Contains(t, f.rules.judgeInputs[0], "--- "+noteA+" ---")
		counts := f.counts(t)
		assert.Equal(t, 1, counts["rules_written"])
		assert.Equal(t, 2, counts["rules_notes_archived"])
		assert.Equal(t, f.seedHead, f.rulesMarker(t))
		assert.Equal(t, runs.StepSucceeded, f.rec.stepNamed("advance_rules_marker").Status)
	})

	t.Run("covered archives the notes without writing", func(t *testing.T) {
		f := newDreamFixture(t, rulesSeed(t, map[string]string{skillTarget: skillOld}))
		f.rules.selectAnswer = skillTarget
		f.rules.plans["tooling"] = []string{"===COVERED: " + skillTarget + " <= " + noteA + ", " + noteL + "===\n"}

		f.run(t)

		assert.Equal(t, skillOld, f.read(t, skillTarget))
		assert.False(t, f.exists(noteA))
		assert.True(t, f.exists("archive/projects/HOME-dev-app/memory/a.md"))
		assert.Contains(t, f.log(t), "dream: covered by "+skillTarget)
		records := f.liftedRecords()
		require.Len(t, records, 1)
		assert.Equal(t, "archived 2 notes covered by "+skillTarget, records[0].Summary)
		counts := f.counts(t)
		assert.Equal(t, 1, counts["rules_covered"])
		assert.Zero(t, counts["rules_written"])
		assert.Equal(t, 2, counts["rules_notes_archived"])
		require.Len(t, f.rules.judgeInputs, 1)
		assert.NotContains(t, f.rules.judgeInputs[0], "NEW:")
	})

	t.Run("a large change to an existing rule becomes a proposal and nothing is written", func(t *testing.T) {
		f := newDreamFixture(t, rulesSeed(t, map[string]string{ruleTarget: ruleExisting}))
		f.rules.plans["tooling"] = []string{ruleOp("go-style.md", "# Other\nA.\nB.\nC.\nD.\nE.\n", noteA, noteL)}

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		assert.Equal(t, ruleExisting, f.read(t, ruleTarget))
		assert.True(t, f.exists(noteA))
		assert.Empty(t, f.liftedRecords())
		require.Len(t, f.rules.proposals, 1)
		proposal := f.rules.proposals[0]
		assert.Equal(t, "dream", proposal.SourceFlow)
		assert.Equal(t, "run-1", proposal.SourceRun)
		require.Len(t, proposal.Files, 1)
		assert.Equal(t, ruleTarget, proposal.Files[0].TargetPath)
		assert.Contains(t, proposal.Files[0].Content, "# Other")
		assert.Equal(t, 1, f.counts(t)["rules_review"])
		assert.Zero(t, f.counts(t)["rules_notes_archived"])
		assert.NotContains(t, f.log(t), "dream: rule")
	})

	t.Run("a new skill with sources from two projects and one cover archives one note", func(t *testing.T) {
		f := newDreamFixture(t, rulesSeed(t, nil))
		f.rules.plans["tooling"] = []string{skillSourcesOp([]string{noteA, noteL}, noteL)}

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		assert.Contains(t, f.read(t, skillTarget), "Do the thing.")
		assert.True(t, f.exists(noteA))
		assert.False(t, f.exists(noteL))
		assert.True(t, f.exists("archive/projects/HOME-dev-lib/memory/l.md"))
		assert.Equal(t, 1, f.counts(t)["rules_notes_archived"])
		require.Len(t, f.rules.judgeInputs, 1)
		assert.Contains(t, f.rules.judgeInputs[0], "ARCHIVE: "+noteL+"\n")
		assert.Contains(t, f.rules.judgeInputs[0], noteA)
	})

	t.Run("a judge block prevents the write", func(t *testing.T) {
		f := newDreamFixture(t, rulesSeed(t, nil))
		f.rules.plans["tooling"] = []string{skillOp(noteA, noteL)}
		f.rules.verdict = "BLOCK 1: invents steps"

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		assert.False(t, f.exists(skillTarget))
		assert.True(t, f.exists(noteA))
		assert.Empty(t, f.liftedRecords())
		assert.Equal(t, 1, f.counts(t)["rules_blocked"])
		out := f.stepOutput(t, "rules:tooling")
		assert.Contains(t, out, skillTarget)
		assert.Contains(t, out, "BLOCK 1: invents steps")
	})

	t.Run("a lift rejection is reported and the judge is not asked", func(t *testing.T) {
		f := newDreamFixture(t, rulesSeed(t, nil))
		f.rules.plans["tooling"] = []string{skillOp(noteA)}

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		assert.False(t, f.exists(skillTarget))
		assert.Empty(t, f.rules.judgeInputs)
		assert.Equal(t, 1, f.counts(t)["rules_rejected"])
		out := f.stepOutput(t, "rules:tooling")
		assert.Contains(t, out, skillTarget)
		assert.Contains(t, out, "fewer than two projects")
	})

	t.Run("a refused proposal is rejected, not a failure", func(t *testing.T) {
		f := newDreamFixture(t, rulesSeed(t, map[string]string{ruleTarget: ruleExisting}))
		f.rules.plans["tooling"] = []string{ruleOp("go-style.md", "# Other\nA.\nB.\nC.\nD.\nE.\n", noteA, noteL)}
		f.rules.createErr = &domain.UpstreamError{API: "pipeline", StatusCode: 409, Body: "a pending proposal exists\nmore"}

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		assert.Equal(t, 1, f.counts(t)["rules_rejected"])
		assert.Zero(t, f.counts(t)["rules_review"])
		assert.Contains(t, f.stepOutput(t, "rules:tooling"), "review refused: a pending proposal exists")
		assert.Equal(t, f.seedHead, f.rulesMarker(t))
	})

	t.Run("another proposal error fails the step", func(t *testing.T) {
		f := newDreamFixture(t, rulesSeed(t, map[string]string{ruleTarget: ruleExisting}))
		f.rules.plans["tooling"] = []string{ruleOp("go-style.md", "# Other\nA.\nB.\nC.\nD.\nE.\n", noteA, noteL)}
		f.rules.createErr = domain.Error(domain.ErrUpstream, "pipeline down")

		f.run(t)

		assert.Equal(t, runs.StatusPartial, f.rec.status)
		assert.Equal(t, runs.StepFailed, f.rec.stepNamed("rules:tooling").Status)
	})

	t.Run("a parse error fails the step and holds back only the rules marker", func(t *testing.T) {
		f := newDreamFixture(t, rulesSeed(t, nil))
		f.rules.plans["tooling"] = []string{"===SKILL: git-tips\n"}

		f.run(t)

		assert.Equal(t, runs.StatusPartial, f.rec.status)
		assert.Equal(t, runs.StepFailed, f.rec.stepNamed("rules:tooling").Status)
		assert.Equal(t, runs.StepSucceeded, f.rec.stepNamed("advance_marker").Status)
		assert.Equal(t, runs.StepSucceeded, f.rec.stepNamed("advance_facts_marker").Status)
		assert.Equal(t, runs.StepSkipped, f.rec.stepNamed("advance_rules_marker").Status)
		assert.Equal(t, f.seedHead, f.marker(t))
		assert.Empty(t, f.rulesMarker(t))
	})

	t.Run("a second run without new notes asks the model nothing", func(t *testing.T) {
		f := newDreamFixture(t, rulesSeed(t, nil))

		f.run(t)
		require.Len(t, f.rules.planInputs, 1)

		f.run(t)

		assert.Len(t, f.rules.planInputs, 1)
		assert.Empty(t, f.rules.selectInputs)
		assert.Empty(t, f.rules.judgeInputs)
	})

	t.Run("select answers that are not catalogue paths are ignored", func(t *testing.T) {
		f := newDreamFixture(t, rulesSeed(t, map[string]string{skillTarget: skillOld, ruleTarget: ruleExisting}))
		f.rules.selectAnswer = "global/skills/nope/SKILL.md\n../../etc/passwd\nsure, " + ruleTarget + "\n" + skillTarget + "\n" + skillTarget + "\n"

		f.run(t)

		require.Len(t, f.rules.selectInputs, 1)
		assert.Contains(t, f.rules.selectInputs[0], skillTarget+" — Use when committing\n")
		assert.Contains(t, f.rules.selectInputs[0], ruleTarget+" — Go style [paths: **/*.go]\n")
		require.Len(t, f.rules.planInputs, 1)
		existing := strings.SplitN(strings.SplitN(f.rules.planInputs[0], "EXISTING:\n", 2)[1], "NOTES:\n", 2)[0]
		assert.Equal(t, "--- "+skillTarget+" ---\n"+strings.TrimRight(skillOld, "\n")+"\n", existing)
	})

	t.Run("at most five selected files are sent", func(t *testing.T) {
		extra := map[string]string{}
		answer := make([]string, 0, 6)
		for _, name := range []string{"a", "b", "c", "d", "e", "f"} {
			extra["global/rules/"+name+".md"] = "# Rule " + name + "\n"
			answer = append(answer, "global/rules/"+name+".md")
		}
		f := newDreamFixture(t, rulesSeed(t, extra))
		f.rules.selectAnswer = strings.Join(answer, "\n")

		f.run(t)

		require.Len(t, f.rules.planInputs, 1)
		assert.Equal(t, 5, strings.Count(f.rules.planInputs[0], "--- global/rules/"))
		assert.NotContains(t, f.rules.planInputs[0], "--- global/rules/f.md ---")
	})

	t.Run("a note in two topics is processed once, in the first topic", func(t *testing.T) {
		f := newDreamFixture(t, factsSeed(t, map[string]string{
			"topics/alpha.md": topicSeedFacts("alpha", "", []string{noteA, noteL}, ""),
			"topics/beta.md":  topicSeedFacts("beta", "", []string{noteA}, ""),
		}))

		f.run(t)

		assert.Equal(t, []string{"alpha"}, f.rules.planSlugs)
		assert.Equal(t, runs.StepSucceeded, f.rec.stepNamed("rules:alpha").Status)
		assert.Equal(t, -1, f.rec.stepIndex("rules:beta"))
	})

	t.Run("notes are sent in chunks of twenty", func(t *testing.T) {
		seed := dreamSeed()
		members := make([]string, 0, 25)
		for i := range 25 {
			name := "projects/HOME-dev-app/memory/n" + string(rune('a'+i)) + ".md"
			seed[name] = dreamEntry("n")
			members = append(members, name)
		}
		seed["topics/bulk.md"] = topicSeedFacts("bulk", "", members, "")
		f := newDreamFixture(t, convertedSeed(t, seed))

		f.run(t)

		assert.Equal(t, []string{"bulk", "bulk"}, f.rules.planSlugs)
		assert.Equal(t, 20, strings.Count(f.rules.planInputs[0], "--- projects/"))
		assert.Equal(t, 5, strings.Count(f.rules.planInputs[1], "--- projects/"))
	})

	t.Run("a failed change record reverts the commit and fails the step", func(t *testing.T) {
		f := newDreamFixture(t, rulesSeed(t, nil))
		f.rules.plans["tooling"] = []string{skillOp(noteA, noteL)}
		f.createErr = domain.Error(domain.ErrUpstream, "pipeline down")

		f.run(t)

		assert.Equal(t, runs.StepFailed, f.rec.stepNamed("rules:tooling").Status)
		assert.Contains(t, gittest.RunGit(t, f.cfg.WorkDir, nil, "log", "--format=%s", f.seedHead+"..HEAD"), "Revert")
	})
}

func TestDreamRulesDescribe(t *testing.T) {
	t.Run("frontmatter description wins", func(t *testing.T) {
		assert.Equal(t, "Use when committing", dreamRulesDescribe(skillOld, false))
	})

	t.Run("first heading when there is no description", func(t *testing.T) {
		assert.Equal(t, "Go style", dreamRulesDescribe("# Go style\n\nbody\n", false))
	})

	t.Run("rule paths are appended", func(t *testing.T) {
		assert.Equal(t, "Go style [paths: **/*.go]", dreamRulesDescribe(ruleExisting, true))
	})

	t.Run("paths are not shown for a skill", func(t *testing.T) {
		assert.Equal(t, "Go style", dreamRulesDescribe(ruleExisting, false))
	})

	t.Run("empty when nothing describes the file", func(t *testing.T) {
		assert.Empty(t, dreamRulesDescribe("just text\n", false))
	})

	t.Run("malformed frontmatter falls back to the heading", func(t *testing.T) {
		assert.Equal(t, "Title", dreamRulesDescribe("---\nname: [\n---\n# Title\n", false))
	})
}
