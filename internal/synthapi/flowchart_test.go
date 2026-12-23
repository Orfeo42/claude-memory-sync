package synthapi

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/flows"
	"claude-memory-sync/internal/synthsettings"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func chartSettings(pages string) *MockSettings {
	return &MockSettings{
		PromptsFunc: func(_ context.Context) ([]synthsettings.PromptInfo, error) {
			return []synthsettings.PromptInfo{{Name: "dream-plan", Overridden: true}, {Name: "dream-rules"}}, nil
		},
		ParamsFunc: func(_ context.Context) ([]synthsettings.Param, error) {
			return []synthsettings.Param{{Key: flows.ParamKnowledgePages, Value: pages}}, nil
		},
	}
}

func TestFlowChart(t *testing.T) {
	get := func(t *testing.T, st *MockSettings) flowChartOutput {
		t.Helper()
		rec := do(t, New(Deps{Settings: st}), http.MethodGet, "/api/flows/dream/chart", "")
		require.Equal(t, http.StatusOK, rec.Code)
		var out flowChartOutput
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out.Body))
		return out
	}

	t.Run("dream chart marks the overridden prompt", func(t *testing.T) {
		st := chartSettings("true")
		out := get(t, st)

		assert.Equal(t, "dream", out.Body.Flow)
		require.Len(t, out.Body.Stages, len(flows.Chart(flows.Dream)))
		var overridden []string
		for _, stage := range out.Body.Stages {
			for _, step := range stage.Steps {
				if step.Overridden {
					overridden = append(overridden, *step.Prompt)
				}
			}
		}
		assert.Equal(t, []string{"dream-plan"}, overridden)
		assert.Len(t, st.PromptsCalls(), 1)
		assert.Len(t, st.ParamsCalls(), 1)
	})

	t.Run("empty prompt and back to are null", func(t *testing.T) {
		rec := do(t, New(Deps{Settings: chartSettings("true")}), http.MethodGet, "/api/flows/dream/chart", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"when":"","prompt":null,"overridden":false,"back_to":null`)
		assert.Contains(t, rec.Body.String(), `"prompt":"dream-rules-fix","overridden":false,"back_to":"review"`)
	})

	t.Run("facts stages are off without knowledge pages", func(t *testing.T) {
		out := get(t, chartSettings("false"))

		assert.Equal(t, "facts", out.Body.Stages[4].ID)
		assert.True(t, out.Body.Stages[4].Off)
		assert.Equal(t, "shared_facts", out.Body.Stages[5].ID)
		assert.True(t, out.Body.Stages[5].Off)
		assert.False(t, out.Body.Stages[6].Off)
	})

	t.Run("facts stages are on with knowledge pages", func(t *testing.T) {
		out := get(t, chartSettings("true"))

		assert.Equal(t, "facts", out.Body.Stages[4].ID)
		assert.False(t, out.Body.Stages[4].Off)
		assert.Equal(t, "shared_facts", out.Body.Stages[5].ID)
		assert.False(t, out.Body.Stages[5].Off)
	})

	t.Run("unknown flow is 404", func(t *testing.T) {
		rec := do(t, New(Deps{Settings: &MockSettings{}}), http.MethodGet, "/api/flows/nope/chart", "")
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})

	t.Run("prompts error is mapped", func(t *testing.T) {
		st := chartSettings("true")
		st.PromptsFunc = func(_ context.Context) ([]synthsettings.PromptInfo, error) {
			return nil, domain.Error(domain.ErrUpstream, "down")
		}
		rec := do(t, New(Deps{Settings: st}), http.MethodGet, "/api/flows/dream/chart", "")
		assert.Equal(t, http.StatusBadGateway, rec.Code)
	})

	t.Run("params error is mapped", func(t *testing.T) {
		st := chartSettings("true")
		st.ParamsFunc = func(_ context.Context) ([]synthsettings.Param, error) {
			return nil, domain.Error(domain.ErrUpstream, "down")
		}
		rec := do(t, New(Deps{Settings: st}), http.MethodGet, "/api/flows/dream/chart", "")
		assert.Equal(t, http.StatusBadGateway, rec.Code)
	})
}
