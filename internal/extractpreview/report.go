package extractpreview

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"slices"
	"text/tabwriter"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/sessionextract"
)

const (
	bytesPerMB    = 1_000_000
	columnPadding = 2
	totalName     = "total"
	rowFormat     = "%s\t%d\t%d\t%d\t%d\t%d\t%d\t%.1f MB\t%.1f MB\t%.1f MB\n"
	tableHeader   = "project\tsessions\tsubagents\tentries\tredacted\tdropped sensitive\tdropped suspicious\tsource size\textract size\tcompressed size\n"
)

type ProjectReport struct {
	Project          string
	Sessions         int
	SubagentSessions int
	Failed           int
	Stats            sessionextract.Stats
	SourceBytes      int64
	ExtractBytes     int64
	CompressedBytes  int64
}

type Report struct {
	Projects     []ProjectReport
	Reasons      map[string]int
	KnownSecrets int
}

func (p *ProjectReport) add(other ProjectReport) {
	p.Sessions += other.Sessions
	p.SubagentSessions += other.SubagentSessions
	p.Failed += other.Failed
	p.Stats.Entries += other.Stats.Entries
	p.Stats.Redacted += other.Stats.Redacted
	p.Stats.DroppedSensitive += other.Stats.DroppedSensitive
	p.Stats.DroppedSuspicious += other.Stats.DroppedSuspicious
	p.Stats.SkippedOversize += other.Stats.SkippedOversize
	p.Stats.SkippedUnreadable += other.Stats.SkippedUnreadable
	p.Stats.SkippedHeadless += other.Stats.SkippedHeadless
	p.SourceBytes += other.SourceBytes
	p.ExtractBytes += other.ExtractBytes
	p.CompressedBytes += other.CompressedBytes
}

func (r Report) Total() ProjectReport {
	total := ProjectReport{Project: totalName}
	for _, project := range r.Projects {
		total.add(project)
	}
	return total
}

func (r Report) Write(w io.Writer) error {
	var table bytes.Buffer
	columns := tabwriter.NewWriter(&table, 0, 0, columnPadding, ' ', 0)
	total := r.Total()
	_, err := io.WriteString(columns, tableHeader)
	for _, p := range append(slices.Clone(r.Projects), total) {
		_, rowErr := fmt.Fprintf(columns, rowFormat,
			p.Project, p.Sessions, p.SubagentSessions, p.Stats.Entries, p.Stats.Redacted,
			p.Stats.DroppedSensitive, p.Stats.DroppedSuspicious,
			float64(p.SourceBytes)/bytesPerMB, float64(p.ExtractBytes)/bytesPerMB, float64(p.CompressedBytes)/bytesPerMB)
		err = errors.Join(err, rowErr)
	}
	err = errors.Join(err, columns.Flush())
	if total.Failed > 0 {
		fmt.Fprintf(&table, "failed: %d\n", total.Failed)
	}
	if total.Stats.SkippedOversize > 0 {
		fmt.Fprintf(&table, "skipped oversize lines: %d\n", total.Stats.SkippedOversize)
	}
	if total.Stats.SkippedUnreadable > 0 {
		fmt.Fprintf(&table, "skipped unreadable lines: %d\n", total.Stats.SkippedUnreadable)
	}
	if total.Stats.SkippedHeadless > 0 {
		fmt.Fprintf(&table, "skipped headless records: %d\n", total.Stats.SkippedHeadless)
	}
	if len(r.Reasons) > 0 {
		reasons := slices.SortedFunc(maps.Keys(r.Reasons), func(a, b string) int {
			return cmp.Or(cmp.Compare(r.Reasons[b], r.Reasons[a]), cmp.Compare(a, b))
		})
		_, headerErr := io.WriteString(columns, "\nreason\tcount\n")
		err = errors.Join(err, headerErr)
		for _, reason := range reasons {
			_, rowErr := fmt.Fprintf(columns, "%s\t%d\n", reason, r.Reasons[reason])
			err = errors.Join(err, rowErr)
		}
		err = errors.Join(err, columns.Flush())
	}
	if err == nil {
		_, err = w.Write(table.Bytes())
	}
	if err != nil {
		return domain.Error(domain.ErrInternal, "write extract report failed", slog.String("cause", err.Error()))
	}
	return nil
}
