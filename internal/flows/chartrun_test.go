package flows

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/gitutil/gittest"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/llm"
	"claude-memory-sync/internal/pipeline"
	"claude-memory-sync/internal/runs"
)

type tracedStep struct {
	name  string
	asked []string
}

func traceRunner(r *Runner) *[]tracedStep {
	steps := &[]tracedStep{}
	var asked []string
	settings, recorder := r.deps.Settings, r.deps.Recorder
	r.deps.Settings = &MockSettings{
		ParamFunc: settings.Param,
		PromptFunc: func(ctx context.Context, name string) (string, error) {
			asked = append(asked, name)
			return settings.Prompt(ctx, name)
		},
	}
	r.deps.Recorder = &MockRecorder{
		StartFunc:  recorder.Start,
		FinishFunc: recorder.Finish,
		StepFunc: func(ctx context.Context, runID string, step StepResult) error {
			*steps = append(*steps, tracedStep{name: step.Step, asked: asked})
			asked = nil
			return recorder.Step(ctx, runID, step)
		},
	}
	return steps
}

func chartRunKey(flow Name, step string) string {
	known := technicalSteps()
	for _, stage := range Chart(flow) {
		for _, chartStep := range stage.Steps {
			known = append(known, chartStep.Runs...)
		}
	}
	if slices.Contains(known, step) {
		return step
	}
	best := ""
	for _, entry := range known {
		if strings.HasSuffix(entry, ":") && strings.HasPrefix(step, entry) && len(entry) > len(best) {
			best = entry
		}
	}
	return best
}

func assertChartFollowed(t *testing.T, flow Name, traced []tracedStep) {
	t.Helper()
	keys := make([]string, len(traced))
	for i, step := range traced {
		keys[i] = chartRunKey(flow, step.name)
		assert.NotEmpty(t, keys[i], "recorded step %q is neither in the chart nor technical", step.name)
	}

	previous := 0
	placed := 0
	for _, stage := range Chart(flow) {
		var wantPrompts, gotPrompts, stageRuns []string
		for _, step := range stage.Steps {
			first := len(traced)
			for _, run := range step.Runs {
				at := slices.Index(keys, run)
				assert.GreaterOrEqual(t, at, 0, "chart step %q names %q, which was not recorded", step.ID, run)
				if at >= 0 {
					first = min(first, at)
				}
			}
			assert.GreaterOrEqual(t, first, previous, "chart step %q runs earlier than the step before it", step.ID)
			previous = first
			stageRuns = append(stageRuns, step.Runs...)
			if step.Prompt != "" {
				wantPrompts = append(wantPrompts, step.Prompt)
			}
		}
		for i, step := range traced {
			if !slices.Contains(stageRuns, keys[i]) {
				continue
			}
			for _, prompt := range step.asked {
				placed++
				if !slices.Contains(gotPrompts, prompt) {
					gotPrompts = append(gotPrompts, prompt)
				}
			}
		}
		assert.Equal(t, wantPrompts, gotPrompts, "prompts of stage %q", stage.ID)
	}

	asked := 0
	for _, step := range traced {
		asked += len(step.asked)
	}
	assert.Equal(t, asked, placed, "a prompt was asked in a step outside the chart")
}

func TestChartFollowsRuns(t *testing.T) {
	t.Run("intake", func(t *testing.T) {
		f := newIntakeFixture(t, "===FILE: foo.md===\n---\nname: foo\ndescription: d\ntype: fact\nmetadata:\n  a: b\n---\nbody\n===END===\n", nil)
		gittest.CommitFiles(t, f.client, map[string]string{"global/CLAUDE.md": "claude", "projects/proj1/memory/foo.md": intakeEntry}, "client change", time.Now())
		traced := traceRunner(f.runner)

		_, err := f.runner.Run(t.Context(), Intake, runs.TriggerManual)

		require.NoError(t, err)
		assertChartFollowed(t, Intake, *traced)
	})

	t.Run("dream", func(t *testing.T) {
		seed := pagesSeed(t, map[string]string{
			layout.Topic("software"): topicSeedMembers("software", "", nil),
			layout.Topic("go"):       topicSeedMembers("go", "software", []string{noteX, noteA}),
			layout.Topic("ops"):      topicSeedMembers("ops", "software", []string{noteL}),
		})
		seed[skillAlpha] = alphaText
		seed[skillBeta] = betaText
		seed[layout.Topic("build")] = topicSeedMembers("build", "", []string{noteX, noteL})
		f := newDreamFixture(t, seed)
		f.plans[dreamApp] = dreamMerge
		f.topicPlans[dreamApp] = "===LINK: old.md => go===\n"
		f.rules.plans["build"] = []string{ruleOp("new-rule.md", "# New\nA.\n", noteX, noteL)}
		f.rules.verdicts = []string{"BLOCK 1: weak"}
		f.rules.fixes = []string{ruleOp("new-rule.md", "# New\nB.\n", noteX, noteL)}
		f.skills.plans = []string{mergePlan}
		f.skills.rewrite = mergeBlock
		traced := traceRunner(f.runner)

		f.run(t)

		require.Equal(t, runs.StatusSucceeded, f.rec.status, string(f.rec.summary))
		assertChartFollowed(t, Dream, *traced)
	})

	t.Run("lessons", func(t *testing.T) {
		f := newLessonsFixture(t, map[string]string{})
		f.addSession(lessonsAlpha, "s1", lessonsQuote)
		f.extract = lessonsAnswer(lessonsQuote)
		traced := traceRunner(f.runner)

		f.run(t)

		require.Equal(t, runs.StatusSucceeded, f.rec.status, string(f.rec.summary))
		assertChartFollowed(t, Lessons, *traced)
	})

	t.Run("habits", func(t *testing.T) {
		f := newHabitsFixture(t)
		f.addSession("one", "start", "no, wrong")
		f.marks = []string{`{"corrections":[1]}`}
		f.sorts = []string{habitsPlaced}
		traced := traceRunner(f.runner)

		f.run(t)

		require.Equal(t, runs.StatusSucceeded, f.rec.status, string(f.rec.summary))
		assertChartFollowed(t, Habits, *traced)
	})

	t.Run("habits review", func(t *testing.T) {
		f := newReviewFixture(t)
		traced := traceRunner(f.runner)

		_, err := f.runner.Run(t.Context(), HabitsReview, runs.TriggerManual)

		require.NoError(t, err)
		require.Equal(t, runs.StatusSucceeded, f.rec.status, string(f.rec.summary))
		assertChartFollowed(t, HabitsReview, *traced)
	})

	t.Run("proposal apply", func(t *testing.T) {
		recorder, rec := newRecorder()
		cfg := newTestConfig(t, map[string]string{layout.Note("proj", "entry.md"): "---\nname: entry\ndescription: d\ntype: feedback\n---\nbody\n"})
		p := newIdlePipeline()
		claimQueue(p, pipeline.Proposal{ID: "s1", Kind: pipeline.KindSkill, Name: "foo", Files: []pipeline.File{{TargetPath: layout.Skill("foo"), Content: "# foo\n\n## Evidence\n- proj/entry.md\n"}}})
		llmMock := &MockLLM{RunFunc: func(context.Context, llm.Request) (string, error) { return "===DELETE: entry.md===\n", nil }}
		r := New(cfg, Deps{LLM: llmMock, Recorder: recorder, Settings: newApplySettings(), Pipeline: p})
		traced := traceRunner(r)

		_, err := r.Run(t.Context(), ProposalApply, runs.TriggerManual)

		require.NoError(t, err)
		summary := map[string]int{}
		require.NoError(t, json.Unmarshal(rec.summary, &summary))
		require.Equal(t, 1, summary["applied"])
		assertChartFollowed(t, ProposalApply, *traced)
	})
}
