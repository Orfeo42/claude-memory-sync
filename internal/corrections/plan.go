package corrections

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/extractstore"
	"claude-memory-sync/internal/habits"
	"claude-memory-sync/internal/lessons"
	"claude-memory-sync/internal/repeats"
	"claude-memory-sync/internal/sessionextract"
)

const (
	interruptionMarker = "[Request interrupted by user"
	maxCallRunes       = 80
	maxCalls           = 4
	callSeparator      = "; "
)

type storedSession struct {
	key       extractstore.Key
	id        string
	main      []sessionextract.Entry
	subagents [][]sessionextract.Entry
	first     time.Time
	lastByLog map[string]time.Time
}

type exchange struct {
	asked string
	said  string
	calls []string
}

func Plan(ctx context.Context, source lessons.Source, read map[string]time.Time) (Planned, error) {
	refs, err := source.Logs(ctx)
	if err != nil {
		return Planned{}, domain.WrapError(err)
	}
	grouped := map[extractstore.Key][]extractstore.LogRef{}
	for _, ref := range refs {
		grouped[ref.Key] = append(grouped[ref.Key], ref)
	}

	planned := Planned{Read: map[string]time.Time{}}
	var sessions []storedSession
	for _, sessionRefs := range grouped {
		session, unreadable := readSession(ctx, source, sessionRefs)
		if err := ctx.Err(); err != nil {
			return Planned{}, domain.WrapError(err)
		}
		planned.Unreadable += unreadable
		if unreadable == 0 && session.hasNew(read) {
			sessions = append(sessions, session)
		}
	}

	slices.SortFunc(sessions, func(a, b storedSession) int {
		return cmp.Or(a.first.Compare(b.first), cmp.Compare(a.id, b.id))
	})
	for _, session := range sessions {
		for log, last := range session.lastByLog {
			planned.Read[session.id+"/"+log] = last
		}
		planned.Days = append(planned.Days, session.days()...)
		planned.Moments = append(planned.Moments, session.moments(read)...)
	}
	return planned, nil
}

func readSession(ctx context.Context, source lessons.Source, refs []extractstore.LogRef) (storedSession, int) {
	key := refs[0].Key
	session := storedSession{key: key, id: sessionID(key.Machine, key.Project, key.Session), lastByLog: map[string]time.Time{}}
	unreadable := 0
	for _, ref := range refs {
		entries, err := source.ReadLog(ctx, ref)
		if ctx.Err() != nil {
			break
		}
		if errors.Is(err, domain.ErrNotFound) {
			continue
		}
		if err != nil {
			domain.LogWarn(ctx, "read session log for corrections failed", err,
				slog.String("project", ref.Key.Project),
				slog.String("session", ref.Key.Session),
				slog.String("log", ref.Log))
			unreadable++
			continue
		}
		session.add(ref.Log, entries)
	}
	return session, unreadable
}

func (s *storedSession) add(log string, entries []sessionextract.Entry) {
	for _, entry := range entries {
		if len(s.lastByLog) == 0 || entry.Time.Before(s.first) {
			s.first = entry.Time
		}
		if last, ok := s.lastByLog[log]; !ok || entry.Time.After(last) {
			s.lastByLog[log] = entry.Time
		}
	}
	if log == extractstore.MainLog {
		s.main = entries
		return
	}
	s.subagents = append(s.subagents, entries)
}

func sessionID(machine, project, session string) string {
	return machine + "/" + project + "/" + session
}

func (s *storedSession) hasNew(read map[string]time.Time) bool {
	for log, last := range s.lastByLog {
		readAt, seen := read[s.id+"/"+log]
		if !seen || last.After(readAt) {
			return true
		}
	}
	return false
}

func (s *storedSession) days() []habits.SessionDay {
	counted := map[string]habits.SessionDay{}
	for _, entry := range s.main {
		if !isMessage(entry) {
			continue
		}
		day := s.day(counted, entry.Time)
		day.Messages++
		counted[day.Day] = day
	}
	for _, entries := range append([][]sessionextract.Entry{s.main}, s.subagents...) {
		s.countCommands(counted, entries)
	}

	days := make([]habits.SessionDay, 0, len(counted))
	for _, name := range slices.Sorted(maps.Keys(counted)) {
		days = append(days, counted[name])
	}
	return days
}

func (s *storedSession) countCommands(counted map[string]habits.SessionDay, entries []sessionextract.Entry) {
	failed := map[int]bool{}
	for _, entry := range entries {
		if entry.Call != 0 && repeats.HasShellError(entry) {
			failed[entry.Call] = true
		}
	}
	for _, entry := range entries {
		if entry.Kind != sessionextract.KindToolCall || entry.Tool != sessionextract.ToolShell {
			continue
		}
		day := s.day(counted, entry.Time)
		day.Commands++
		if failed[entry.Call] {
			day.FailedCommands++
		}
		counted[day.Day] = day
	}
}

func (s *storedSession) day(counted map[string]habits.SessionDay, at time.Time) habits.SessionDay {
	name := at.UTC().Format(time.DateOnly)
	if day, ok := counted[name]; ok {
		return day
	}
	return habits.SessionDay{Machine: s.key.Machine, Project: s.key.Project, Session: s.key.Session, Day: name}
}

func (s *storedSession) moments(read map[string]time.Time) []habits.Moment {
	readAt, seen := read[s.id+"/"+extractstore.MainLog]
	var moments []habits.Moment
	var current exchange
	messages := 0
	waiting := false
	for _, entry := range s.main {
		switch {
		case entry.Kind == sessionextract.KindToolCall:
			current.addCall(entry)
		case entry.Kind == sessionextract.KindAssistant && strings.TrimSpace(entry.Text) != "":
			current.said = strings.TrimSpace(entry.Text)
			if waiting {
				moments[len(moments)-1].Afterward = current.said
				waiting = false
			}
		case isMessage(entry):
			waiting = messages > 0 && (!seen || entry.Time.After(readAt))
			if waiting {
				moments = append(moments, s.moment(entry, current))
			}
			messages++
			current = exchange{asked: strings.TrimSpace(entry.Text)}
		}
	}
	slices.SortStableFunc(moments, func(a, b habits.Moment) int { return a.At.Compare(b.At) })
	return moments
}

func (s *storedSession) moment(entry sessionextract.Entry, before exchange) habits.Moment {
	return habits.Moment{
		Machine: s.key.Machine,
		Project: s.key.Project,
		Session: s.key.Session,
		At:      entry.Time,
		Asked:   before.asked,
		Did:     strings.Join(before.calls, callSeparator),
		Said:    before.said,
		User:    strings.TrimSpace(entry.Text),
	}
}

func (e *exchange) addCall(entry sessionextract.Entry) {
	line := []rune(strings.Join(strings.Fields(entry.Text), " "))
	e.calls = append(e.calls, entry.Tool+": "+string(line[:min(len(line), maxCallRunes)]))
	e.calls = e.calls[max(len(e.calls)-maxCalls, 0):]
}

func isMessage(entry sessionextract.Entry) bool {
	text := strings.TrimSpace(entry.Text)
	return entry.Kind == sessionextract.KindUser && text != "" && !strings.HasPrefix(text, interruptionMarker)
}
