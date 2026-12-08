package footprint_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"claude-memory-sync/internal/footprint"
	"claude-memory-sync/internal/usage"
)

func TestReportAddUsage(t *testing.T) {
	t.Run("sets figures for a project with usage", func(t *testing.T) {
		report := footprint.Report{Projects: []footprint.Project{{Key: "HOME-dev-app"}}}
		report.AddUsage(usage.Totals{Since: "2026-11-08", Projects: map[string]usage.Tokens{
			"HOME-dev-app": {Sessions: 4, StartContext: 40000, Input: 100, CacheWrite: 200, CacheRead: 700, Output: 1000},
		}})

		assert.Equal(t, 4, report.Projects[0].Sessions)
		assert.Equal(t, 10000, report.Projects[0].StartContextAvg)
		assert.Equal(t, 500, report.Projects[0].TokensPerSession)
	})

	t.Run("leaves zeros for a project without usage", func(t *testing.T) {
		report := footprint.Report{Projects: []footprint.Project{{Key: "HOME-dev-lib"}}}
		report.AddUsage(usage.Totals{Projects: map[string]usage.Tokens{"HOME-dev-app": {Sessions: 1}}})

		assert.Equal(t, footprint.Project{Key: "HOME-dev-lib"}, report.Projects[0])
	})

	t.Run("zero sessions give zeros", func(t *testing.T) {
		report := footprint.Report{Projects: []footprint.Project{{Key: "HOME-dev-app"}}}
		report.AddUsage(usage.Totals{Projects: map[string]usage.Tokens{"HOME-dev-app": {Input: 10, StartContext: 5}}})

		assert.Equal(t, footprint.Project{Key: "HOME-dev-app"}, report.Projects[0])
	})

	t.Run("sets window and since", func(t *testing.T) {
		report := footprint.Report{}
		report.AddUsage(usage.Totals{Since: "2026-11-08"})

		assert.Equal(t, footprint.UsageWindowDays, report.UsageWindowDays)
		assert.Equal(t, "2026-11-08", report.UsageSince)
	})
}
