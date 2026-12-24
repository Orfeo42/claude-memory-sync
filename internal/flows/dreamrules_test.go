package flows

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/changes"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/dream"
	"claude-memory-sync/internal/gitutil/gittest"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/lift"
	"claude-memory-sync/internal/pipeline"
	"claude-memory-sync/internal/pipeline/client"
	"claude-memory-sync/internal/runs"
	"claude-memory-sync/internal/storelinks"
)

var (
	skillTarget = layout.Skill("git-tips")
	ruleTarget  = layout.Rule("go-style.md")
)

const (
	ruleExisting = "---\napplies_to:\n  - \"**/*.go\"\n---\n# Go style\nUse gofmt.\nKeep functions short.\nWrap errors.\n"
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
	fixInputs    []string
	verdicts     []string
	fixes        []string
	waiting      map[pipeline.Status][]string
	listed       []pipeline.Status
	proposals    []client.CreateRequest
	createErr    error
}

func newDreamRulesFake() dreamRulesFake {
	return dreamRulesFake{selectAnswer: "NONE", plans: map[string][]string{}, verdict: dreamJudgeOK, waiting: map[pipeline.Status][]string{}}
}

func (g *dreamRulesFake) run(prompt string) (string, bool) {
	switch {
	case strings.HasPrefix(prompt, "PROMPT:dream-rules-select"):
		g.selectInputs = append(g.selectInputs, prompt)
		return g.selectAnswer, true
	case strings.HasPrefix(prompt, "PROMPT:dream-rules-judge"):
		g.judgeInputs = append(g.judgeInputs, prompt)
		if len(g.verdicts) == 0 {
			return g.verdict, true
		}
		answer := g.verdicts[0]
		g.verdicts = g.verdicts[1:]
		return answer, true
	case strings.HasPrefix(prompt, "PROMPT:dream-rules-fix"):
		g.fixInputs = append(g.fixInputs, prompt)
		if len(g.fixes) == 0 {
			return "NOTHING", true
		}
		answer := g.fixes[0]
		g.fixes = g.fixes[1:]
		return answer, true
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

func (g *dreamRulesFake) list(_ context.Context, params client.ListParams) ([]pipeline.Proposal, error) {
	g.listed = append(g.listed, *params.Status)
	targets := g.waiting[*params.Status]
	found := make([]pipeline.Proposal, 0, len(targets))
	for _, target := range targets {
		found = append(found, pipeline.Proposal{Files: []pipeline.File{{TargetPath: target}}})
	}
	return found, nil
}

func (g *dreamRulesFake) create(_ context.Context, req client.CreateRequest) (pipeline.Proposal, error) {
	if g.createErr != nil {
		return pipeline.Proposal{}, g.createErr
	}
	g.proposals = append(g.proposals, req)
	return pipeline.Proposal{ID: "p-1", Kind: pipeline.KindRule, Name: "demo-proposal"}, nil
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

func (f *dreamFixture) toolingOutput(t *testing.T) string {
	t.Helper()
	tail := f.rec.stepNamed("rules:tooling").OutputTail
	require.NotNil(t, tail)
	return *tail
}

func rulesSeed(t *testing.T, extra map[string]string) map[string]string {
	t.Helper()
	pages := map[string]string{layout.Topic("tooling"): topicSeedMembers("tooling", "", []string{noteA, noteL})}
	for rel, content := range extra {
		pages[rel] = content
	}
	return pagesSeed(t, pages)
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

func unscopedRuleOp(name, body string, covers ...string) string {
	return "===RULE: " + name + "===\n" + body + "===END===\nsources: " + strings.Join(covers, ", ") + "\ncovers: " + strings.Join(covers, ", ") + "\n"
}

func (f *dreamFixture) retryPath() string {
	return filepath.Join(filepath.Dir(f.cfg.Lock), dream.RulesRetryFile)
}

func ruleOp(name, body string, covers ...string) string {
	return "===RULE: " + name + "===\n---\napplies_to:\n  - \"**/*.go\"\n---\n" + body + "===END===\nsources: " + strings.Join(covers, ", ") + "\ncovers: " + strings.Join(covers, ", ") + "\n"
}

func TestRunnerDreamRules(t *testing.T) {
	t.Run("a rule written by a later op follows a note covered earlier", func(t *testing.T) {
		f := newDreamFixture(t, rulesSeed(t, nil))
		rule := "===RULE: go.md===\n---\napplies_to:\n  - \"**/*.go\"\n---\nsee [[a]]\n===END===\nsources: " + noteA + ", " + noteL + "\ncovers: " + noteL + "\n"
		f.rules.plans["tooling"] = []string{skillSourcesOp([]string{noteA, noteL}, noteA) + rule}

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		assert.Contains(t, f.read(t, layout.Rule("go.md")), "see [[git-tips]]")
		records := f.liftedRecords()
		require.Len(t, records, 2)
		assert.Contains(t, gittest.RunGit(t, f.cfg.WorkDir, nil, "show", records[1].CommitSHA+":"+layout.Rule("go.md")), "see [[git-tips]]")
	})

	t.Run("a new skill from notes of two projects is written and the notes are archived", func(t *testing.T) {
		f := newDreamFixture(t, rulesSeed(t, nil))
		f.rules.plans["tooling"] = []string{skillOp(noteA, noteL)}

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		assert.Contains(t, f.read(t, skillTarget), "Do the thing.")
		assert.False(t, f.exists(noteA))
		assert.False(t, f.exists(noteL))
		assert.True(t, f.exists(layout.ArchivedNote("HOME-dev-app", "a.md")))
		assert.True(t, f.exists(layout.ArchivedNote("HOME-dev-lib", "l.md")))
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
		assert.True(t, f.exists(layout.ArchivedNote("HOME-dev-app", "a.md")))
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

	t.Run("one covered note is written in the singular", func(t *testing.T) {
		f := newDreamFixture(t, rulesSeed(t, map[string]string{skillTarget: skillOld}))
		f.rules.selectAnswer = skillTarget
		f.rules.plans["tooling"] = []string{"===COVERED: " + skillTarget + " <= " + noteA + "===\n"}

		f.run(t)

		records := f.liftedRecords()
		require.Len(t, records, 1)
		assert.Equal(t, "archived 1 note covered by "+skillTarget, records[0].Summary)
	})

	t.Run("a large change to an existing rule is applied without a proposal", func(t *testing.T) {
		f := newDreamFixture(t, rulesSeed(t, map[string]string{ruleTarget: ruleExisting}))
		f.rules.plans["tooling"] = []string{ruleOp("go-style.md", "# Other\nA.\nB.\nC.\nD.\nE.\n", noteA, noteL)}

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		assert.Contains(t, f.read(t, ruleTarget), "# Other")
		assert.False(t, f.exists(noteA))
		assert.Empty(t, f.rules.proposals)
		records := f.liftedRecords()
		require.Len(t, records, 1)
		assert.Equal(t, "changed", records[0].Reason)
		assert.Equal(t, 1, f.counts(t)["rules_written"])
		assert.Zero(t, f.counts(t)["rules_review"])
	})

	t.Run("a new rule without paths becomes a proposal based on an absent file", func(t *testing.T) {
		f := newDreamFixture(t, rulesSeed(t, nil))
		f.rules.plans["tooling"] = []string{unscopedRuleOp("loose.md", "# Loose\nUse it.\n", noteA, noteL)}

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		assert.False(t, f.exists(layout.Rule("loose.md")))
		assert.True(t, f.exists(noteA))
		assert.Empty(t, f.liftedRecords())
		require.Len(t, f.rules.proposals, 1)
		proposal := f.rules.proposals[0]
		assert.Equal(t, "dream", proposal.SourceFlow)
		assert.Equal(t, "run-1", proposal.SourceRun)
		require.Len(t, proposal.Files, 1)
		assert.Equal(t, layout.Rule("loose.md"), proposal.Files[0].TargetPath)
		assert.Contains(t, proposal.Files[0].Content, "# Loose")
		require.NotNil(t, proposal.Files[0].BaseSHA256)
		assert.Equal(t, pipeline.BaseAbsent, *proposal.Files[0].BaseSHA256)
		assert.Equal(t, "New rule without applies_to: it would load in every session.", proposal.Reason)
		assert.Empty(t, proposal.Files[0].Note)
		assert.Equal(t, 1, f.counts(t)["rules_review"])
		assert.Zero(t, f.counts(t)["rules_notes_archived"])
		assert.NotContains(t, f.log(t), "dream: rule")
	})

	t.Run("a rule that loses its paths becomes a proposal based on the current content", func(t *testing.T) {
		f := newDreamFixture(t, rulesSeed(t, map[string]string{ruleTarget: ruleExisting}))
		f.rules.plans["tooling"] = []string{unscopedRuleOp("go-style.md", "# Go style\nUse gofmt.\n", noteA, noteL)}

		f.run(t)

		assert.Equal(t, ruleExisting, f.read(t, ruleTarget))
		require.Len(t, f.rules.proposals, 1)
		require.NotNil(t, f.rules.proposals[0].Files[0].BaseSHA256)
		assert.Equal(t, pipeline.ContentSHA256([]byte(ruleExisting)), *f.rules.proposals[0].Files[0].BaseSHA256)
		assert.Equal(t, "This change removes the rule's applies_to: it would then load in every session.", f.rules.proposals[0].Reason)
	})

	for _, status := range []pipeline.Status{pipeline.StatusPending, pipeline.StatusApproved} {
		t.Run("a target with a "+string(status)+" proposal is reported as waiting and nothing is written", func(t *testing.T) {
			f := newDreamFixture(t, rulesSeed(t, map[string]string{ruleTarget: ruleExisting}))
			f.rules.waiting[status] = []string{ruleTarget}
			f.rules.plans["tooling"] = []string{ruleOp("go-style.md", "# Other\nA.\n", noteA, noteL)}

			f.run(t)

			assert.Equal(t, runs.StatusSucceeded, f.rec.status)
			assert.Equal(t, ruleExisting, f.read(t, ruleTarget))
			assert.True(t, f.exists(noteA))
			assert.Empty(t, f.rules.proposals)
			assert.Empty(t, f.rules.judgeInputs)
			assert.Empty(t, f.liftedRecords())
			assert.Equal(t, []pipeline.Status{pipeline.StatusPending, pipeline.StatusApproved, pipeline.StatusPending, pipeline.StatusApproved}, f.rules.listed)
			assert.Equal(t, 1, f.counts(t)["rules_waiting"])
			out := f.toolingOutput(t)
			assert.Contains(t, out, `"waiting":[{"target":"`+ruleTarget+`","reason":"a proposal for this file is waiting for a decision"}]`)
			retry, err := dream.LoadRulesRetry(f.retryPath())
			require.NoError(t, err)
			assert.Equal(t, []string{"tooling"}, retry)
			assert.Equal(t, f.seedHead, f.rulesMarker(t))
		})
	}

	t.Run("a new skill with sources from two projects and one cover archives one note", func(t *testing.T) {
		f := newDreamFixture(t, rulesSeed(t, nil))
		f.rules.plans["tooling"] = []string{skillSourcesOp([]string{noteA, noteL}, noteL)}

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		assert.Contains(t, f.read(t, skillTarget), "Do the thing.")
		assert.True(t, f.exists(noteA))
		assert.False(t, f.exists(noteL))
		assert.True(t, f.exists(layout.ArchivedNote("HOME-dev-lib", "l.md")))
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
		out := f.toolingOutput(t)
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
		out := f.toolingOutput(t)
		assert.Contains(t, out, skillTarget)
		assert.Contains(t, out, "fewer than two projects")
	})

	t.Run("a refused proposal is rejected, not a failure", func(t *testing.T) {
		f := newDreamFixture(t, rulesSeed(t, nil))
		f.rules.plans["tooling"] = []string{unscopedRuleOp("loose.md", "# Loose\n", noteA, noteL)}
		f.rules.createErr = &domain.UpstreamError{API: "pipeline", StatusCode: 409, Body: "a pending proposal exists\nmore"}

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		assert.Equal(t, 1, f.counts(t)["rules_rejected"])
		assert.Zero(t, f.counts(t)["rules_review"])
		assert.Contains(t, f.toolingOutput(t), "review refused: a pending proposal exists")
		assert.Equal(t, f.seedHead, f.rulesMarker(t))
	})

	t.Run("another proposal error fails the step", func(t *testing.T) {
		f := newDreamFixture(t, rulesSeed(t, map[string]string{ruleTarget: ruleExisting}))
		f.rules.plans["tooling"] = []string{unscopedRuleOp("loose.md", "# Loose\n", noteA, noteL)}
		f.rules.createErr = domain.Error(domain.ErrUpstream, "pipeline down")

		f.run(t)

		assert.Equal(t, runs.StatusPartial, f.rec.status)
		assert.Equal(t, runs.StepFailed, f.rec.stepNamed("rules:tooling").Status)
	})

	t.Run("an unparsable plan is asked again with the parse error", func(t *testing.T) {
		f := newDreamFixture(t, rulesSeed(t, nil))
		f.rules.plans["tooling"] = []string{"===SKILL: git-tips\n", skillOp(noteA, noteL)}

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		assert.Contains(t, f.read(t, skillTarget), "Do the thing.")
		assert.Equal(t, 1, f.counts(t)["rules_plan_retries"])
		require.Len(t, f.rules.planInputs, 2)
		assert.NotContains(t, f.rules.planInputs[0], "PREVIOUS ANSWER REJECTED")
		assert.Contains(t, f.rules.planInputs[1], "PREVIOUS ANSWER REJECTED:\nmalformed marker or empty name at line 1")
		assert.True(t, strings.HasSuffix(f.rules.planInputs[1], "\nOutput only operations in the required format, or NOTHING."))
		assert.True(t, strings.HasPrefix(f.rules.planInputs[1], f.rules.planInputs[0]))
		retry, err := dream.LoadRulesRetry(f.retryPath())
		require.NoError(t, err)
		assert.Empty(t, retry)
	})

	t.Run("two unparsable plans fail the step, the marker advances and the topic is retried with all its notes", func(t *testing.T) {
		f := newDreamFixture(t, pagesSeed(t, map[string]string{
			layout.Topic("other"):   topicSeedMembers("other", "", []string{layout.Note("HOME-dev-app", "b.md")}),
			layout.Topic("tooling"): topicSeedMembers("tooling", "", []string{noteA, noteL}),
		}))
		f.rules.plans["tooling"] = []string{"===SKILL: git-tips\n", "===SKILL: git-tips\n"}

		f.run(t)

		assert.Equal(t, runs.StatusPartial, f.rec.status)
		assert.Equal(t, runs.StepFailed, f.rec.stepNamed("rules:tooling").Status)
		assert.Equal(t, runs.StepSucceeded, f.rec.stepNamed("rules:other").Status)
		assert.Equal(t, runs.StepSucceeded, f.rec.stepNamed("advance_marker").Status)
		assert.Equal(t, runs.StepSucceeded, f.rec.stepNamed("advance_rules_marker").Status)
		assert.Equal(t, f.seedHead, f.rulesMarker(t))
		assert.Equal(t, 1, f.counts(t)["rules_plan_retries"])
		retry, err := dream.LoadRulesRetry(f.retryPath())
		require.NoError(t, err)
		assert.Equal(t, []string{"tooling"}, retry)

		f.rules.planSlugs = nil
		f.rules.planInputs = nil
		f.rules.plans["tooling"] = []string{skillOp(noteA, noteL)}
		f.run(t)

		assert.Equal(t, []string{"tooling"}, f.rules.planSlugs)
		assert.Contains(t, f.rules.planInputs[0], "--- "+noteA+" ---")
		assert.Contains(t, f.rules.planInputs[0], "--- "+noteL+" ---")
		assert.Contains(t, f.read(t, skillTarget), "Do the thing.")
		retry, err = dream.LoadRulesRetry(f.retryPath())
		require.NoError(t, err)
		assert.Empty(t, retry)
	})

	t.Run("a corrupt retry file fails the scan and holds back the rules marker", func(t *testing.T) {
		f := newDreamFixture(t, rulesSeed(t, nil))
		require.NoError(t, os.WriteFile(f.retryPath(), []byte("{nope"), 0o600))

		f.run(t)

		assert.Equal(t, runs.StatusPartial, f.rec.status)
		assert.Equal(t, runs.StepFailed, f.rec.stepNamed("rules:scan").Status)
		assert.Equal(t, runs.StepSkipped, f.rec.stepNamed("advance_rules_marker").Status)
		assert.Empty(t, f.rulesMarker(t))
		assert.Empty(t, f.rules.planInputs)
	})

	t.Run("a blocked operation is corrected, judged again and applied", func(t *testing.T) {
		f := newDreamFixture(t, rulesSeed(t, nil))
		f.rules.plans["tooling"] = []string{skillOp(noteA, noteL)}
		f.rules.verdicts = []string{"BLOCK 1: invents steps", dreamJudgeOK}
		f.rules.fixes = []string{strings.Replace(skillOp(noteA, noteL), "Do the thing.", "Do the other thing.", 1)}

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		assert.Contains(t, f.read(t, skillTarget), "Do the other thing.")
		assert.False(t, f.exists(noteA))
		counts := f.counts(t)
		assert.Equal(t, 1, counts["rules_fixed"])
		assert.Zero(t, counts["rules_blocked"])
		assert.Equal(t, 1, counts["rules_written"])
		require.Len(t, f.rules.fixInputs, 1)
		assert.Contains(t, f.rules.fixInputs[0], "OPERATION:\n===SKILL: git-tips===\n")
		assert.Contains(t, f.rules.fixInputs[0], "OBJECTION:\nBLOCK 1: invents steps\nOLD:\nNOTES:\n--- "+noteA+" ---")
		assert.Len(t, f.rules.judgeInputs, 2)
		assert.Contains(t, f.rules.judgeInputs[1], "Do the other thing.")
	})

	t.Run("a correction that is blocked again is dropped with the second objection", func(t *testing.T) {
		f := newDreamFixture(t, rulesSeed(t, nil))
		f.rules.plans["tooling"] = []string{skillOp(noteA, noteL)}
		f.rules.verdicts = []string{"BLOCK 1: invents steps", "BLOCK 1: still invents steps"}
		f.rules.fixes = []string{strings.Replace(skillOp(noteA, noteL), "Do the thing.", "Do the other thing.", 1)}

		f.run(t)

		assert.False(t, f.exists(skillTarget))
		assert.True(t, f.exists(noteA))
		counts := f.counts(t)
		assert.Equal(t, 1, counts["rules_blocked"])
		assert.Zero(t, counts["rules_fixed"])
		assert.Contains(t, f.toolingOutput(t), "BLOCK 1: still invents steps")
		assert.Len(t, f.rules.fixInputs, 1)
		assert.Len(t, f.rules.judgeInputs, 2)
	})

	t.Run("a fix that answers NOTHING leaves the operation blocked with the first objection", func(t *testing.T) {
		f := newDreamFixture(t, rulesSeed(t, nil))
		f.rules.plans["tooling"] = []string{skillOp(noteA, noteL)}
		f.rules.verdicts = []string{"BLOCK 1: invents steps"}
		f.rules.fixes = []string{"NOTHING"}

		f.run(t)

		assert.False(t, f.exists(skillTarget))
		assert.Equal(t, 1, f.counts(t)["rules_blocked"])
		assert.Contains(t, f.toolingOutput(t), "BLOCK 1: invents steps")
		assert.Len(t, f.rules.judgeInputs, 1)
	})

	t.Run("a fix for another target stays blocked", func(t *testing.T) {
		f := newDreamFixture(t, rulesSeed(t, nil))
		f.rules.plans["tooling"] = []string{skillOp(noteA, noteL)}
		f.rules.verdicts = []string{"BLOCK 1: invents steps"}
		f.rules.fixes = []string{strings.ReplaceAll(skillOp(noteA, noteL), "git-tips", "other-tips")}

		f.run(t)

		assert.False(t, f.exists(skillTarget))
		assert.False(t, f.exists(layout.Skill("other-tips")))
		assert.Equal(t, 1, f.counts(t)["rules_blocked"])
		assert.Len(t, f.rules.judgeInputs, 1)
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
		f.rules.selectAnswer = layout.Skill("nope") + "\n../../etc/passwd\nsure, " + ruleTarget + "\n" + skillTarget + "\n" + skillTarget + "\n"

		f.run(t)

		require.Len(t, f.rules.selectInputs, 1)
		assert.Contains(t, f.rules.selectInputs[0], skillTarget+" — Use when committing\n")
		assert.Contains(t, f.rules.selectInputs[0], ruleTarget+" — Go style [applies_to: **/*.go]\n")
		require.Len(t, f.rules.planInputs, 1)
		existing := strings.SplitN(strings.SplitN(f.rules.planInputs[0], "EXISTING:\n", 2)[1], "NOTES:\n", 2)[0]
		assert.Equal(t, "--- "+skillTarget+" ---\n"+strings.TrimRight(skillOld, "\n")+"\n", existing)
	})

	t.Run("at most five selected files are sent", func(t *testing.T) {
		extra := map[string]string{}
		answer := make([]string, 0, 6)
		for _, name := range []string{"a", "b", "c", "d", "e", "f"} {
			extra[layout.Rule(name+".md")] = "# Rule " + name + "\n"
			answer = append(answer, layout.Rule(name+".md"))
		}
		f := newDreamFixture(t, rulesSeed(t, extra))
		f.rules.selectAnswer = strings.Join(answer, "\n")

		f.run(t)

		require.Len(t, f.rules.planInputs, 1)
		assert.Equal(t, 5, strings.Count(f.rules.planInputs[0], "--- "+layout.RulesDir()+"/"))
		assert.NotContains(t, f.rules.planInputs[0], "--- "+layout.Rule("f.md")+" ---")
	})

	t.Run("a note in two topics is processed once, in the first topic", func(t *testing.T) {
		f := newDreamFixture(t, pagesSeed(t, map[string]string{
			layout.Topic("alpha"): topicSeedMembers("alpha", "", []string{noteA, noteL}),
			layout.Topic("beta"):  topicSeedMembers("beta", "", []string{noteA}),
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
			name := layout.Note("HOME-dev-app", "n"+string(rune('a'+i))+".md")
			seed[name] = dreamEntry("n")
			members = append(members, name)
		}
		seed[layout.Topic("bulk")] = topicSeedMembers("bulk", "", members)
		f := newDreamFixture(t, convertedSeed(t, seed))

		f.run(t)

		assert.Equal(t, []string{"bulk", "bulk"}, f.rules.planSlugs)
		assert.Equal(t, 20, strings.Count(f.rules.planInputs[0], "--- "+layout.ProjectsDir()+"/"))
		assert.Equal(t, 5, strings.Count(f.rules.planInputs[1], "--- "+layout.ProjectsDir()+"/"))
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
		assert.Equal(t, "Go style [applies_to: **/*.go]", dreamRulesDescribe(ruleExisting, true))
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

func TestRunnerDreamRulesApply(t *testing.T) {
	verdict := lift.Verdict{Op: lift.Op{Kind: lift.KindCovered, Target: layout.Rule("go.md"), Covers: []string{noteA}}}
	seed := func() map[string]string {
		files := dreamSeed()
		files[layout.Rule("go.md")] = "rule\n"
		return files
	}

	t.Run("a recorded change keeps its replacements for the run", func(t *testing.T) {
		f := newDreamFixture(t, seed())
		_, err := f.runner.dreamEnsureWork(t.Context())
		require.NoError(t, err)
		x := &run{runner: f.runner, flow: Dream, id: "run-1", summary: map[string]int{}}

		err = f.runner.dreamRulesApply(t.Context(), x, verdict, &dreamRulesOutcome{})

		require.NoError(t, err)
		assert.Equal(t, []storelinks.Replacement{{Project: dreamApp, Names: []string{"a"}, Target: layout.Rule("go.md")}}, x.replaced)
	})

	t.Run("a change whose record fails leaves no replacement", func(t *testing.T) {
		f := newDreamFixture(t, seed())
		f.createErr = domain.Error(domain.ErrUpstream, "pipeline down")
		_, err := f.runner.dreamEnsureWork(t.Context())
		require.NoError(t, err)
		x := &run{runner: f.runner, flow: Dream, id: "run-1", summary: map[string]int{}}

		err = f.runner.dreamRulesApply(t.Context(), x, verdict, &dreamRulesOutcome{})

		require.Error(t, err)
		assert.Empty(t, x.replaced)
		assert.True(t, f.exists(noteA))
	})
}
