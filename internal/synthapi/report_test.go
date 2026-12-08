package synthapi

import (
	"context"
	"net/http"
	"testing"
	"time"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/footprint"
	"claude-memory-sync/internal/knowgraph"
	"claude-memory-sync/internal/usage"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetFootprint(t *testing.T) {
	t.Run("passes work dir and returns report with empty lists", func(t *testing.T) {
		var gotDir string
		fn := func(workDir string, now time.Time) (footprint.Report, error) {
			gotDir = workDir
			return footprint.Report{GeneratedAt: now, Limits: footprint.Limits{MemoryLines: 200, MemoryBytes: 25600, WarnPct: 80}}, nil
		}
		rec := do(t, New(Deps{Footprint: fn, WorkDir: "/work"}), http.MethodGet, "/api/report/footprint", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "/work", gotDir)
		assert.Contains(t, rec.Body.String(), `"projects":[]`)
		assert.Contains(t, rec.Body.String(), `"rules_scoped":[]`)
		assert.Contains(t, rec.Body.String(), `"rules_unconditional":[]`)
		assert.Contains(t, rec.Body.String(), `"memory_lines":200`)
	})

	t.Run("upstream error is 502", func(t *testing.T) {
		fn := func(_ string, _ time.Time) (footprint.Report, error) {
			return footprint.Report{}, domain.Error(domain.ErrUpstream, "down")
		}
		rec := do(t, New(Deps{Footprint: fn}), http.MethodGet, "/api/report/footprint", "")
		assert.Equal(t, http.StatusBadGateway, rec.Code)
	})

	t.Run("own error is 500", func(t *testing.T) {
		fn := func(_ string, _ time.Time) (footprint.Report, error) { return footprint.Report{}, assert.AnError }
		rec := do(t, New(Deps{Footprint: fn}), http.MethodGet, "/api/report/footprint", "")
		assert.Equal(t, http.StatusInternalServerError, rec.Code)
	})

	t.Run("adds usage figures", func(t *testing.T) {
		fn := func(_ string, _ time.Time) (footprint.Report, error) {
			return footprint.Report{Projects: []footprint.Project{{Key: "HOME-dev-app"}, {Key: "HOME-dev-lib"}}}, nil
		}
		source := &knowgraph.MockUsageSource{LoadFunc: func(_ context.Context, _ time.Time, windowDays int) (usage.Totals, error) {
			assert.Equal(t, footprint.UsageWindowDays, windowDays)
			return usage.Totals{Since: "2026-11-08", Projects: map[string]usage.Tokens{"HOME-dev-app": {Sessions: 2, StartContext: 2000, Output: 600}}}, nil
		}}
		rec := do(t, New(Deps{Footprint: fn, Usage: source}), http.MethodGet, "/api/report/footprint", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"sessions":2`)
		assert.Contains(t, rec.Body.String(), `"start_context_avg":1000`)
		assert.Contains(t, rec.Body.String(), `"tokens_per_session":300`)
		assert.Contains(t, rec.Body.String(), `"usage_since":"2026-11-08"`)
		assert.Contains(t, rec.Body.String(), `"usage_window_days":30`)
	})

	t.Run("failing usage source still returns the report", func(t *testing.T) {
		fn := func(_ string, _ time.Time) (footprint.Report, error) {
			return footprint.Report{Projects: []footprint.Project{{Key: "HOME-dev-app"}}}, nil
		}
		source := &knowgraph.MockUsageSource{LoadFunc: func(context.Context, time.Time, int) (usage.Totals, error) {
			return usage.Totals{}, assert.AnError
		}}
		rec := do(t, New(Deps{Footprint: fn, Usage: source}), http.MethodGet, "/api/report/footprint", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"key":"HOME-dev-app"`)
		assert.Contains(t, rec.Body.String(), `"sessions":0`)
		assert.Contains(t, rec.Body.String(), `"usage_window_days":0`)
	})

	t.Run("nil usage source returns zeros", func(t *testing.T) {
		fn := func(_ string, _ time.Time) (footprint.Report, error) {
			return footprint.Report{Projects: []footprint.Project{{Key: "HOME-dev-app"}}}, nil
		}
		rec := do(t, New(Deps{Footprint: fn}), http.MethodGet, "/api/report/footprint", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"sessions":0`)
	})
}
