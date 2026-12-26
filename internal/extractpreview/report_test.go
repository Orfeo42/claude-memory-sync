package extractpreview

import (
	"bytes"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/sessionextract"
)

func sampleReport() Report {
	return Report{Projects: []ProjectReport{
		{
			Project: "alpha-project", Sessions: 2, SubagentSessions: 3,
			Stats:       sessionextract.Stats{Entries: 40, Redacted: 4, DroppedSensitive: 2, DroppedSuspicious: 1},
			SourceBytes: 12_500_000, ExtractBytes: 1_200_000, CompressedBytes: 300_000,
		},
		{
			Project: "beta-project", Sessions: 1, Failed: 1,
			Stats:       sessionextract.Stats{Entries: 5, Redacted: 1, DroppedSensitive: 1, DroppedSuspicious: 1},
			SourceBytes: 500_000, ExtractBytes: 100_000, CompressedBytes: 100_000,
		},
	}}
}

func TestReportTotal(t *testing.T) {
	t.Run("sums every field", func(t *testing.T) {
		assert.Equal(t, ProjectReport{
			Project: "total", Sessions: 3, SubagentSessions: 3, Failed: 1,
			Stats:       sessionextract.Stats{Entries: 45, Redacted: 5, DroppedSensitive: 3, DroppedSuspicious: 2},
			SourceBytes: 13_000_000, ExtractBytes: 1_300_000, CompressedBytes: 400_000,
		}, sampleReport().Total())
	})

	t.Run("is empty for an empty report", func(t *testing.T) {
		assert.Equal(t, ProjectReport{Project: "total"}, Report{}.Total())
	})
}

func TestReportWrite(t *testing.T) {
	t.Run("adds the skipped lines summed over projects", func(t *testing.T) {
		report := Report{Projects: []ProjectReport{
			{Project: "alpha-project", Stats: sessionextract.Stats{SkippedOversize: 1, SkippedUnreadable: 2}},
			{Project: "beta-project", Stats: sessionextract.Stats{SkippedOversize: 3, SkippedUnreadable: 4}},
		}}
		var out bytes.Buffer

		require.NoError(t, report.Write(&out))

		assert.Contains(t, out.String(), "skipped oversize lines: 4\nskipped unreadable lines: 6\n")
	})

	t.Run("adds the headless records summed over projects", func(t *testing.T) {
		report := Report{Projects: []ProjectReport{
			{Project: "alpha-project", Stats: sessionextract.Stats{SkippedHeadless: 2}},
			{Project: "beta-project", Stats: sessionextract.Stats{SkippedHeadless: 3}},
		}}
		var out bytes.Buffer

		require.NoError(t, report.Write(&out))

		assert.Contains(t, out.String(), "skipped headless records: 5\n")
	})

	t.Run("omits the skipped lines when nothing was skipped", func(t *testing.T) {
		var out bytes.Buffer

		require.NoError(t, sampleReport().Write(&out))

		assert.NotContains(t, out.String(), "skipped")
	})

	t.Run("writes the aligned table with total and failed count", func(t *testing.T) {
		var out bytes.Buffer

		require.NoError(t, sampleReport().Write(&out))

		assert.Equal(t, ""+
			"project        sessions  subagents  entries  redacted  dropped sensitive  dropped suspicious  source size  extract size  compressed size\n"+
			"alpha-project  2         3          40       4         2                  1                   12.5 MB      1.2 MB        0.3 MB\n"+
			"beta-project   1         0          5        1         1                  1                   0.5 MB       0.1 MB        0.1 MB\n"+
			"total          3         3          45       5         3                  2                   13.0 MB      1.3 MB        0.4 MB\n"+
			"failed: 1\n", out.String())
	})

	t.Run("adds the reasons sorted by count then name", func(t *testing.T) {
		report := sampleReport()
		report.Reasons = map[string]int{"rare": 1, "often": 7, "also rare": 1}
		var out bytes.Buffer

		require.NoError(t, report.Write(&out))

		assert.Contains(t, out.String(), "failed: 1\n\n"+
			"reason     count\n"+
			"often      7\n"+
			"also rare  1\n"+
			"rare       1\n")
	})

	t.Run("omits the failed line when nothing failed", func(t *testing.T) {
		var out bytes.Buffer

		require.NoError(t, Report{}.Write(&out))

		assert.NotContains(t, out.String(), "failed")
		assert.NotContains(t, out.String(), "reason")
	})

	t.Run("returns an error when the writer fails", func(t *testing.T) {
		closed, err := os.CreateTemp(t.TempDir(), "closed")
		require.NoError(t, err)
		require.NoError(t, closed.Close())

		require.ErrorIs(t, sampleReport().Write(closed), domain.ErrInternal)
	})
}
