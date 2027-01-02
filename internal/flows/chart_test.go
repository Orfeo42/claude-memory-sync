package flows

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/flows/prompts"
)

func TestChart(t *testing.T) {
	t.Run("stages run in order", func(t *testing.T) {
		ids := func(flow Name) []string {
			stages := Chart(flow)
			out := make([]string, 0, len(stages))
			for _, stage := range stages {
				out = append(out, stage.ID)
			}
			return out
		}
		assert.Equal(t, []string{"collect", "judge", "publish"}, ids(Intake))
		assert.Equal(t, []string{"prepare", "notes", "topics", "arrange", "rules", "skills", "skill_changes", "publish"}, ids(Dream))
		assert.Equal(t, []string{"prepare", "apply", "cleanup"}, ids(ProposalApply))
		assert.Equal(t, []string{"collect", "learn"}, ids(Lessons))
		assert.Equal(t, []string{"collect", "count"}, ids(Habits))
		assert.Equal(t, []string{"collect", "find", "improve", "save"}, ids(HabitsReview))
	})

	t.Run("stage and step ids are unique per flow", func(t *testing.T) {
		for _, flow := range Names() {
			stages := map[string]bool{}
			steps := map[string]bool{}
			for _, stage := range Chart(flow) {
				assert.False(t, stages[stage.ID], "%s stage %s", flow, stage.ID)
				stages[stage.ID] = true
				for _, step := range stage.Steps {
					assert.False(t, steps[step.ID], "%s step %s", flow, step.ID)
					steps[step.ID] = true
				}
			}
		}
	})

	t.Run("back to names an earlier step of the same stage", func(t *testing.T) {
		for _, flow := range Names() {
			for _, stage := range Chart(flow) {
				earlier := make([]string, 0, len(stage.Steps))
				for _, step := range stage.Steps {
					if step.BackTo != "" {
						assert.Contains(t, earlier, step.BackTo, "%s step %s", flow, step.ID)
					}
					earlier = append(earlier, step.ID)
				}
			}
		}
	})

	t.Run("stages have steps and texts", func(t *testing.T) {
		for _, flow := range Names() {
			require.NotEmpty(t, Chart(flow), flow)
			for _, stage := range Chart(flow) {
				assert.NotEmpty(t, stage.ID, flow)
				assert.NotEmpty(t, stage.Title, stage.ID)
				assert.NotEmpty(t, stage.Steps, stage.ID)
				for _, step := range stage.Steps {
					assert.NotEmpty(t, step.ID, stage.ID)
					assert.NotEmpty(t, step.Title, step.ID)
					assert.NotEmpty(t, step.Description, step.ID)
				}
			}
		}
	})

	t.Run("every prompt exists and belongs to one flow", func(t *testing.T) {
		owners := map[string]Name{}
		for _, flow := range Names() {
			for _, stage := range Chart(flow) {
				for _, step := range stage.Steps {
					if step.Prompt == "" {
						continue
					}
					assert.Contains(t, prompts.Names(), step.Prompt)
					if owner, ok := owners[step.Prompt]; ok {
						assert.Equal(t, owner, flow, step.Prompt)
					}
					owners[step.Prompt] = flow
				}
			}
		}
	})

	t.Run("a step with back to directly follows its target", func(t *testing.T) {
		for _, flow := range Names() {
			for _, stage := range Chart(flow) {
				previous := ""
				for _, step := range stage.Steps {
					if step.BackTo != "" {
						assert.Equal(t, step.BackTo, previous, "%s step %s", flow, step.ID)
					}
					previous = step.ID
				}
			}
		}
	})

	t.Run("unknown flow has an empty chart", func(t *testing.T) {
		assert.Equal(t, []ChartStage{}, Chart(Name("nope")))
	})
}

func TestPromptFlow(t *testing.T) {
	t.Run("known prompt names its flow", func(t *testing.T) {
		flow, ok := PromptFlow(intakeJudgePrompt)
		assert.True(t, ok)
		assert.Equal(t, Intake, flow)

		flow, ok = PromptFlow(lessonsCheckPrompt)
		assert.True(t, ok)
		assert.Equal(t, Lessons, flow)

		flow, ok = PromptFlow(applyCleanupPrompt)
		assert.True(t, ok)
		assert.Equal(t, ProposalApply, flow)
	})

	t.Run("the review prompts belong to the habit review", func(t *testing.T) {
		flow, ok := PromptFlow(habitsReviewPrompt)
		assert.True(t, ok)
		assert.Equal(t, HabitsReview, flow)

		flow, ok = PromptFlow(habitsDefinePrompt)
		assert.True(t, ok)
		assert.Equal(t, HabitsReview, flow)
	})

	t.Run("every intake, lessons, habits and dream prompt has a flow", func(t *testing.T) {
		for _, name := range prompts.Names() {
			info, err := prompts.Describe(name)
			require.NoError(t, err)
			if !slices.Contains([]string{"Intake", "Lessons", "Habits", "Dream"}, info.Section) {
				continue
			}
			_, ok := PromptFlow(name)
			assert.True(t, ok, name)
		}
	})

	t.Run("only the chat prompts have no flow", func(t *testing.T) {
		var without []string
		for _, name := range prompts.Names() {
			if _, ok := PromptFlow(name); !ok {
				without = append(without, name)
			}
		}
		assert.Equal(t, []string{"library-chat", "library-revise", "proposal-chat"}, without)
	})

	t.Run("unknown and empty prompt have no flow", func(t *testing.T) {
		_, ok := PromptFlow("nope")
		assert.False(t, ok)
		_, ok = PromptFlow("")
		assert.False(t, ok)
	})
}
