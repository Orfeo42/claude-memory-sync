package flows

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/dream"
	"claude-memory-sync/internal/gitutil/gittest"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/notify"
	"claude-memory-sync/internal/pipeline"
	"claude-memory-sync/internal/runs"
	"claude-memory-sync/internal/usage"
)

var (
	skillAlpha = layout.Skill("alpha-tool")
	skillBeta  = layout.Skill("beta-guide")
)

const (
	alphaText  = "---\nname: alpha-tool\ndescription: \"Use when working with alpha\"\n---\nAlpha steps.\n"
	betaText   = "---\nname: beta-guide\ndescription: \"Use when working with beta\"\n---\nBeta steps.\n"
	mergedText = "---\nname: alpha-tool\ndescription: \"Use when working with alpha or beta\"\n---\nAlpha steps.\nBeta steps.\n"
	mergePlan  = "===MERGE: alpha-tool <= beta-guide===\nsame subject\n===END===\n"
	mergeBlock = "===SKILL: alpha-tool===\n" + mergedText + "===END===\n"
	retirePlan = "===RETIRE: beta-guide===\nnothing uses it\n===END===\n"
	brokenPlan = "===MERGE: alpha-tool <= beta-guide===\nno end marker\n"
)

type dreamSkillsFake struct {
	plans         []string
	rewrite       string
	verdict       string
	reviewInputs  []string
	rewriteInputs []string
	judgeInputs   []string
}

func (g *dreamSkillsFake) run(prompt string) (string, bool) {
	switch {
	case strings.HasPrefix(prompt, "PROMPT:dream-skills-review"):
		g.reviewInputs = append(g.reviewInputs, prompt)
		if len(g.plans) == 0 {
			return "NOTHING", true
		}
		answer := g.plans[0]
		if len(g.plans) > 1 {
			g.plans = g.plans[1:]
		}
		return answer, true
	case strings.HasPrefix(prompt, "PROMPT:dream-skills-rewrite"):
		g.rewriteInputs = append(g.rewriteInputs, prompt)
		return g.rewrite, true
	case strings.HasPrefix(prompt, "PROMPT:dream-skills-judge"):
		g.judgeInputs = append(g.judgeInputs, prompt)
		if g.verdict == "" {
			return dreamJudgeOK, true
		}
		return g.verdict, true
	}
	return "", false
}

func skillsSeed() map[string]string {
	seed := dreamSeed()
	seed[skillAlpha] = alphaText
	seed[skillBeta] = betaText
	return seed
}

func (f *dreamFixture) skillsStatePath() string {
	return filepath.Join(filepath.Dir(f.cfg.Lock), dream.SkillsReviewFile)
}

func (f *dreamFixture) addUsage(t *testing.T, counts map[string]map[string]int) {
	t.Helper()
	machineCounts := map[string]map[string]int{}
	for storePath, days := range counts {
		machinePath, ok := f.cfg.Converter.StorePathToMachinePath(storePath)
		require.True(t, ok)
		machineCounts[machinePath] = days
	}
	data, err := usage.File{Version: usage.FormatVersion, Since: "2020-01-01", Counts: machineCounts}.Marshal()
	require.NoError(t, err)
	bare := filepath.Join(f.cfg.ReposDir, "clients", "c1.git")
	gittest.InitBareRepo(t, bare)
	gittest.CommitFiles(t, bare, map[string]string{usage.FileName: string(data)}, "usage", time.Now())
}

func (f *dreamFixture) stepOutput(t *testing.T, name string) string {
	t.Helper()
	tail := f.rec.stepNamed(name).OutputTail
	require.NotNil(t, tail)
	return *tail
}

func TestRunnerDreamSkills(t *testing.T) {
	t.Run("a recent review is skipped", func(t *testing.T) {
		f := newDreamFixture(t, skillsSeed())
		last := time.Now().Add(-time.Hour)
		require.NoError(t, dream.SaveSkillsReview(f.skillsStatePath(), last))
		f.skills.plans = []string{mergePlan}

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		assert.Equal(t, runs.StepSkipped, f.rec.stepNamed("skills:review").Status)
		assert.Contains(t, f.stepOutput(t, "skills:review"), "last review "+last.UTC().Format(dreamDateLayout))
		assert.Empty(t, f.skills.reviewInputs)
		assert.Empty(t, f.rules.proposals)
		saved, err := dream.LoadSkillsReview(f.skillsStatePath())
		require.NoError(t, err)
		assert.WithinDuration(t, last, saved, time.Second)
	})

	t.Run("fewer than two skills is nothing to review and saves the state", func(t *testing.T) {
		f := newDreamFixture(t, dreamSeed())

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		assert.Equal(t, "nothing to review", f.stepOutput(t, "skills:review"))
		assert.Empty(t, f.skills.reviewInputs)
		saved, err := dream.LoadSkillsReview(f.skillsStatePath())
		require.NoError(t, err)
		assert.False(t, saved.IsZero())
	})

	t.Run("a merge becomes one proposal with the kept file first and a deletion", func(t *testing.T) {
		f := newDreamFixture(t, skillsSeed())
		f.skills.plans = []string{mergePlan}
		f.skills.rewrite = mergeBlock

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		assert.Equal(t, "merge alpha-tool, beta-guide: accepted", f.stepOutput(t, "skills:review"))
		require.Len(t, f.rules.proposals, 1)
		proposal := f.rules.proposals[0]
		assert.Equal(t, "dream", proposal.SourceFlow)
		assert.Equal(t, "run-1", proposal.SourceRun)
		assert.Equal(t, "Merge `beta-guide` into `alpha-tool`: same subject", proposal.Reason)
		require.Len(t, proposal.Files, 2)
		kept, deleted := proposal.Files[0], proposal.Files[1]
		assert.Equal(t, "now also covers `beta-guide`", kept.Note)
		assert.Equal(t, "merged into `alpha-tool`", deleted.Note)
		assert.Equal(t, skillAlpha, kept.TargetPath)
		assert.Equal(t, mergedText, kept.Content)
		assert.False(t, kept.Delete)
		require.NotNil(t, kept.BaseSHA256)
		assert.Equal(t, pipeline.ContentSHA256([]byte(alphaText)), *kept.BaseSHA256)
		assert.Equal(t, skillBeta, deleted.TargetPath)
		assert.True(t, deleted.Delete)
		assert.Empty(t, deleted.Content)
		require.NotNil(t, deleted.BaseSHA256)
		assert.Equal(t, pipeline.ContentSHA256([]byte(betaText)), *deleted.BaseSHA256)
		assert.Equal(t, "proposed: merge alpha-tool, beta-guide", f.stepOutput(t, "skills:merge:alpha-tool"))
		assert.Equal(t, 1, f.counts(t)["skills_proposed"])
		require.Len(t, f.skills.rewriteInputs, 1)
		assert.Contains(t, f.skills.rewriteInputs[0], "ACTION: merge\nREASON: same subject\nKEEP: alpha-tool\n--- "+skillAlpha+" ---")
		require.Len(t, f.skills.judgeInputs, 1)
		assert.Contains(t, f.skills.judgeInputs[0], "DELETED: "+skillBeta)
		assert.Equal(t, alphaText, f.read(t, skillAlpha))
		assert.True(t, f.exists(skillBeta))
		saved, err := dream.LoadSkillsReview(f.skillsStatePath())
		require.NoError(t, err)
		assert.False(t, saved.IsZero())
		assert.Equal(t, runs.StepSucceeded, f.rec.stepNamed("topics:rebuild").Status)
	})

	t.Run("a generalise with a rename proposes the new skill first and deletes the old one", func(t *testing.T) {
		renamed := "---\nname: release-checklist\ndescription: \"Use when releasing\"\n---\nAlpha steps, general.\n"
		f := newDreamFixture(t, skillsSeed())
		f.skills.plans = []string{"===GENERALISE: alpha-tool===\ntoo specific\n===END===\n"}
		f.skills.rewrite = "===SKILL: release-checklist===\n" + renamed + "===END===\n"

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		require.Len(t, f.rules.proposals, 1)
		proposal := f.rules.proposals[0]
		require.Len(t, proposal.Files, 2)
		created, deleted := proposal.Files[0], proposal.Files[1]
		assert.Equal(t, layout.Skill("release-checklist"), created.TargetPath)
		assert.Equal(t, renamed, created.Content)
		assert.Equal(t, "generalised from `alpha-tool`", created.Note)
		require.NotNil(t, created.BaseSHA256)
		assert.Equal(t, pipeline.BaseAbsent, *created.BaseSHA256)
		assert.Equal(t, skillAlpha, deleted.TargetPath)
		assert.True(t, deleted.Delete)
		assert.Equal(t, "renamed to `release-checklist`", deleted.Note)
		require.NotNil(t, deleted.BaseSHA256)
		assert.Equal(t, pipeline.ContentSHA256([]byte(alphaText)), *deleted.BaseSHA256)
		assert.Equal(t, "proposed: generalise alpha-tool as release-checklist", f.stepOutput(t, "skills:generalise:alpha-tool"))
	})

	t.Run("a judge block creates no proposal", func(t *testing.T) {
		f := newDreamFixture(t, skillsSeed())
		f.skills.plans = []string{mergePlan}
		f.skills.rewrite = mergeBlock
		f.skills.verdict = "BLOCK: drops a warning"

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		assert.Empty(t, f.rules.proposals)
		assert.Equal(t, "blocked: drops a warning", f.stepOutput(t, "skills:merge:alpha-tool"))
		assert.Equal(t, 1, f.counts(t)["skills_blocked"])
		assert.Zero(t, f.counts(t)["skills_proposed"])
	})

	t.Run("a judge answer that is neither OK nor BLOCK fails the step", func(t *testing.T) {
		f := newDreamFixture(t, skillsSeed())
		f.skills.plans = []string{mergePlan}
		f.skills.rewrite = mergeBlock
		f.skills.verdict = "looks fine"

		f.run(t)

		assert.Equal(t, runs.StatusPartial, f.rec.status)
		assert.Equal(t, runs.StepFailed, f.rec.stepNamed("skills:merge:alpha-tool").Status)
		assert.Empty(t, f.rules.proposals)
	})

	t.Run("a retire of a used skill is rejected by the check", func(t *testing.T) {
		f := newDreamFixture(t, skillsSeed())
		f.addUsage(t, map[string]map[string]int{skillBeta: {time.Now().UTC().Format(usage.DayLayout): 3}})
		f.skills.plans = []string{retirePlan}

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		assert.Equal(t, "retire beta-guide: rejected: beta-guide was used", f.stepOutput(t, "skills:review"))
		assert.Equal(t, 1, f.counts(t)["skills_rejected"])
		assert.Empty(t, f.rules.proposals)
		assert.Empty(t, f.skills.judgeInputs)
		assert.Equal(t, -1, f.rec.stepIndex("skills:retire:beta-guide"))
	})

	t.Run("a retire of an unused old skill is judged and proposed as a deletion only", func(t *testing.T) {
		f := newDreamFixture(t, skillsSeed())
		f.addUsage(t, map[string]map[string]int{skillAlpha: {time.Now().UTC().Format(usage.DayLayout): 3}})
		f.skills.plans = []string{retirePlan}

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		assert.Empty(t, f.skills.rewriteInputs)
		require.Len(t, f.skills.judgeInputs, 1)
		assert.Contains(t, f.skills.judgeInputs[0], "USES: 0\nAGE_DAYS: ")
		require.Len(t, f.rules.proposals, 1)
		require.Len(t, f.rules.proposals[0].Files, 1)
		assert.Equal(t, skillBeta, f.rules.proposals[0].Files[0].TargetPath)
		assert.True(t, f.rules.proposals[0].Files[0].Delete)
		assert.Equal(t, "Retire `beta-guide`: nothing uses it", f.rules.proposals[0].Reason)
		assert.Equal(t, "retired: no use in 90 days", f.rules.proposals[0].Files[0].Note)
	})

	t.Run("proposals created in the run are sent in the notify event", func(t *testing.T) {
		f := newDreamFixture(t, skillsSeed())
		f.skills.plans = []string{mergePlan}
		f.skills.rewrite = mergeBlock

		f.run(t)

		require.Len(t, f.notifier.SendCalls(), 1)
		assert.Equal(t, []notify.Proposal{{Kind: "rule", Name: "demo-proposal", Reason: "Merge `beta-guide` into `alpha-tool`: same subject"}}, f.notifier.SendCalls()[0].Ev.Proposals)
	})

	t.Run("a run without proposals sends none", func(t *testing.T) {
		f := newDreamFixture(t, skillsSeed())

		f.run(t)

		require.Len(t, f.notifier.SendCalls(), 1)
		assert.Empty(t, f.notifier.SendCalls()[0].Ev.Proposals)
	})

	t.Run("a target with a waiting proposal is rejected", func(t *testing.T) {
		f := newDreamFixture(t, skillsSeed())
		f.rules.waiting[pipeline.StatusPending] = []string{skillBeta}
		f.skills.plans = []string{mergePlan}

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		assert.Contains(t, f.stepOutput(t, "skills:review"), "rejected")
		assert.Empty(t, f.rules.proposals)
	})

	t.Run("an unparseable plan twice fails the step, keeps the state and the dream continues", func(t *testing.T) {
		f := newDreamFixture(t, skillsSeed())
		f.skills.plans = []string{brokenPlan}

		f.run(t)

		assert.Equal(t, runs.StatusPartial, f.rec.status)
		assert.Equal(t, runs.StepFailed, f.rec.stepNamed("skills:review").Status)
		assert.Len(t, f.skills.reviewInputs, 2)
		assert.Equal(t, 1, f.counts(t)["skills_plan_retries"])
		assert.NoFileExists(t, f.skillsStatePath())
		assert.Equal(t, runs.StepSucceeded, f.rec.stepNamed("topics:rebuild").Status)
		assert.Empty(t, f.rules.proposals)
	})

	t.Run("a proposal refused as a conflict is counted as rejected", func(t *testing.T) {
		f := newDreamFixture(t, skillsSeed())
		f.skills.plans = []string{mergePlan}
		f.skills.rewrite = mergeBlock
		f.rules.createErr = &domain.UpstreamError{API: "pipeline", StatusCode: http.StatusConflict, Body: "file is already in a proposal\nmore"}

		f.run(t)

		assert.Equal(t, runs.StatusSucceeded, f.rec.status)
		assert.Equal(t, "rejected: review refused: file is already in a proposal", f.stepOutput(t, "skills:merge:alpha-tool"))
		assert.Equal(t, 1, f.counts(t)["skills_rejected"])
	})
}
