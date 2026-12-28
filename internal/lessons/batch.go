package lessons

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/extractstore"
	"claude-memory-sync/internal/sessionextract"
)

const (
	maxBatchChars  = 150_000
	blockSeparator = "\n\n"
)

type plannedSession struct {
	id       string
	project  string
	first    time.Time
	last     time.Time
	passages []timedPassage
}

type packer struct {
	batches []Batch
	open    map[string]int
}

func Plan(ctx context.Context, source Source, read map[string]time.Time) (Planned, error) {
	refs, err := source.Logs(ctx)
	if err != nil {
		return Planned{}, domain.WrapError(err)
	}
	planned := Planned{Empty: map[string]time.Time{}}
	var sessions []plannedSession
	for _, ref := range refs {
		if err := ctx.Err(); err != nil {
			return Planned{}, domain.WrapError(err)
		}
		session, err := readSession(ctx, source, ref, read)
		if ctx.Err() != nil {
			return Planned{}, domain.WrapError(ctx.Err())
		}
		if err != nil {
			domain.LogWarn(ctx, "read session log for lessons failed", err,
				slog.String("project", ref.Key.Project),
				slog.String("session", ref.Key.Session),
				slog.String("log", ref.Log))
			planned.Unreadable++
			continue
		}
		switch {
		case len(session.passages) > 0:
			sessions = append(sessions, session)
		case !session.first.IsZero():
			planned.Empty[session.id] = session.last
		}
	}
	slices.SortFunc(sessions, func(a, b plannedSession) int {
		return cmp.Or(a.first.Compare(b.first), cmp.Compare(a.id, b.id))
	})
	packed := packer{open: map[string]int{}}
	for _, session := range sessions {
		packed.add(session)
	}
	planned.Batches = packed.batches
	return planned, nil
}

func readSession(ctx context.Context, source Source, ref extractstore.LogRef, read map[string]time.Time) (plannedSession, error) {
	session := plannedSession{
		id:      ref.Key.Machine + "/" + ref.Key.Project + "/" + ref.Key.Session,
		project: ref.Key.Project,
	}
	readAt, seen := read[session.id]
	if ref.Log != extractstore.MainLog {
		return session, nil
	}
	entries, err := source.ReadLog(ctx, ref)
	if errors.Is(err, domain.ErrNotFound) {
		return session, nil
	}
	if err != nil {
		return plannedSession{}, domain.WrapError(err)
	}
	isRead := func(at time.Time) bool { return seen && !at.After(readAt) }
	fresh := slices.DeleteFunc(slices.Clone(entries), func(entry sessionextract.Entry) bool { return isRead(entry.Time) })
	if len(fresh) == 0 {
		return session, nil
	}
	byTime := func(a, b sessionextract.Entry) int { return a.Time.Compare(b.Time) }
	session.first = slices.MinFunc(fresh, byTime).Time
	session.last = slices.MaxFunc(entries, byTime).Time
	session.passages = slices.DeleteFunc(selectTimed(entries), func(timed timedPassage) bool { return isRead(timed.at) })
	return session, nil
}

func (p *packer) add(session plannedSession) {
	header := "=== session " + session.first.UTC().Format(time.DateOnly) + " ==="
	pieces := make([]PlacedPassage, 0, len(session.passages))
	for _, timed := range session.passages {
		pieces = append(pieces, PlacedPassage{At: timed.at, Text: "[" + string(timed.passage.Category) + "] " + timed.passage.Text})
	}
	placed := 0
	for placed < len(pieces) {
		batch := p.batchWithRoom(session.project, len(header)+len(blockSeparator)+len(pieces[placed].Text))
		var block strings.Builder
		if batch.Text != "" {
			block.WriteString(blockSeparator)
		}
		block.WriteString(header)
		for first := true; placed < len(pieces) && (first || len(batch.Text)+block.Len()+len(blockSeparator)+len(pieces[placed].Text) <= maxBatchChars); first = false {
			block.WriteString(blockSeparator)
			block.WriteString(pieces[placed].Text)
			batch.Passages = append(batch.Passages, pieces[placed])
			placed++
		}
		batch.Text += block.String()
		if placed == len(pieces) {
			batch.Sessions++
		}
		if at, ok := coveredUntil(pieces, placed, session.last); ok {
			batch.Read[session.id] = at
		}
	}
}

func (p *packer) batchWithRoom(project string, size int) *Batch {
	index, open := p.open[project]
	if !open || len(p.batches[index].Text)+len(blockSeparator)+size > maxBatchChars {
		index = len(p.batches)
		p.open[project] = index
		p.batches = append(p.batches, Batch{Project: project, Read: map[string]time.Time{}})
	}
	return &p.batches[index]
}

func coveredUntil(pieces []PlacedPassage, placed int, last time.Time) (time.Time, bool) {
	if placed == len(pieces) {
		return last, true
	}
	byTime := func(a, b PlacedPassage) int { return a.At.Compare(b.At) }
	uncovered := slices.MinFunc(pieces[placed:], byTime).At
	var covered time.Time
	found := false
	for _, done := range pieces[:placed] {
		if done.At.Before(uncovered) && (!found || done.At.After(covered)) {
			covered, found = done.At, true
		}
	}
	return covered, found
}
