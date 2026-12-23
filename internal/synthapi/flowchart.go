package synthapi

import (
	"context"
	"slices"

	"claude-memory-sync/internal/flows"
	"claude-memory-sync/internal/synthsettings"
)

type chartStepBody struct {
	ID          string  `json:"id"`
	Title       string  `json:"title"`
	Description string  `json:"description"`
	When        string  `json:"when"`
	Prompt      *string `json:"prompt"`
	Overridden  bool    `json:"overridden"`
	BackTo      *string `json:"back_to"`
}

type chartStageBody struct {
	ID    string          `json:"id"`
	Title string          `json:"title"`
	Note  string          `json:"note"`
	Off   bool            `json:"off"`
	Steps []chartStepBody `json:"steps"`
}

type flowChartOutput struct {
	Body struct {
		Flow   string           `json:"flow"`
		Stages []chartStageBody `json:"stages"`
	}
}

func (s *server) flowChart(ctx context.Context, in *flowNameInput) (*flowChartOutput, error) {
	flow, err := parseFlow(in.Name)
	if err != nil {
		return nil, toHumaError(ctx, err)
	}
	prompts, err := s.Settings.Prompts(ctx)
	if err != nil {
		return nil, toHumaError(ctx, err)
	}
	params, err := s.Settings.Params(ctx)
	if err != nil {
		return nil, toHumaError(ctx, err)
	}

	out := &flowChartOutput{}
	out.Body.Flow = string(flow)
	out.Body.Stages = []chartStageBody{}
	for _, stage := range flows.Chart(flow) {
		out.Body.Stages = append(out.Body.Stages, chartStage(stage, prompts, params))
	}
	return out, nil
}

func chartStage(stage flows.ChartStage, prompts []synthsettings.PromptInfo, params []synthsettings.Param) chartStageBody {
	on := stage.Param == "" || slices.ContainsFunc(params, func(p synthsettings.Param) bool {
		return p.Key == stage.Param && p.Value == "true"
	})
	body := chartStageBody{ID: stage.ID, Title: stage.Title, Note: stage.Note, Off: !on, Steps: []chartStepBody{}}
	for _, step := range stage.Steps {
		view := chartStepBody{ID: step.ID, Title: step.Title, Description: step.Description, When: step.When}
		view.Overridden = slices.ContainsFunc(prompts, func(p synthsettings.PromptInfo) bool {
			return p.Name == step.Prompt && p.Overridden
		})
		if step.Prompt != "" {
			view.Prompt = &step.Prompt
		}
		if step.BackTo != "" {
			view.BackTo = &step.BackTo
		}
		body.Steps = append(body.Steps, view)
	}
	return body
}
