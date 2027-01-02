package corrections

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/binary"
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
	maxCallRunes  = 80
	maxCalls      = 4
	callSeparator = "; "
)

type identity [sha256.Size]byte

type mark struct {
	id        identity
	at        time.Time
	moment    *habits.Moment
	main      bool
	opening   bool
	message   bool
	command   bool
	withError bool
}

type storedSession struct {
	key       extractstore.Key
	id        string
	first     time.Time
	last      time.Time
	lastByLog map[string]time.Time
	marks     []mark
}

type exchange struct {
	asked string
	said  string
	calls []string
}

type conversation struct {
	key        extractstore.Key
	readAt     time.Time
	seen       bool
	spoken     bool
	current    exchange
	unanswered string
	waiting    *habits.Moment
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
		session, unreadable := readSession(ctx, source, sessionRefs, read)
		if err := ctx.Err(); err != nil {
			return Planned{}, domain.WrapError(err)
		}
		planned.Unreadable += unreadable
		if unreadable > 0 || !session.hasNew(read) {
			session.keepOwnershipOnly()
		}
		sessions = append(sessions, session)
	}

	slices.SortFunc(sessions, func(a, b storedSession) int {
		return cmp.Or(a.first.Compare(b.first), a.last.Compare(b.last), cmp.Compare(a.id, b.id))
	})
	owners := map[identity]int{}
	for index, session := range sessions {
		for log, last := range session.lastByLog {
			planned.Read[session.id+"/"+log] = last
		}
		days, moments := session.resolve(owners, index)
		planned.Days = append(planned.Days, days...)
		planned.Moments = append(planned.Moments, moments...)
	}
	return planned, nil
}

func readSession(ctx context.Context, source lessons.Source, refs []extractstore.LogRef, read map[string]time.Time) (storedSession, int) {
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
		session.add(ref.Log, entries, read)
	}
	return session, unreadable
}

func (s *storedSession) add(log string, entries []sessionextract.Entry, read map[string]time.Time) {
	failed := map[int]bool{}
	for _, entry := range entries {
		if entry.Call != 0 && repeats.HasShellError(entry) {
			failed[entry.Call] = true
		}
	}

	readAt, seen := read[s.id+"/"+log]
	talk := conversation{key: s.key, readAt: readAt, seen: seen}
	for _, entry := range entries {
		s.observe(log, entry.Time)
		data := binary.BigEndian.AppendUint64(nil, uint64(entry.Time.UnixNano()))
		data = append(data, entry.Kind...)
		data = append(data, 0)
		data = append(data, entry.Text...)
		marked := mark{id: sha256.Sum256(data), at: entry.Time, main: log == extractstore.MainLog}
		if entry.Kind == sessionextract.KindToolCall && entry.Tool == sessionextract.ToolShell {
			marked.command = true
			marked.withError = failed[entry.Call]
		}
		if marked.main {
			marked = talk.follow(entry, marked)
		}
		s.marks = append(s.marks, marked)
	}
}

func (s *storedSession) observe(log string, at time.Time) {
	if len(s.lastByLog) == 0 || at.Before(s.first) {
		s.first = at
	}
	if len(s.lastByLog) == 0 || at.After(s.last) {
		s.last = at
	}
	if last, ok := s.lastByLog[log]; !ok || at.After(last) {
		s.lastByLog[log] = at
	}
}

func (c *conversation) follow(entry sessionextract.Entry, marked mark) mark {
	switch {
	case entry.Kind == sessionextract.KindToolCall,
		entry.Kind == sessionextract.KindAssistant && strings.TrimSpace(entry.Text) != "":
		if c.unanswered != "" {
			c.current = exchange{asked: c.unanswered}
			c.unanswered = ""
		}
		if entry.Kind == sessionextract.KindToolCall {
			c.current.addCall(entry)
			break
		}
		c.current.said = strings.TrimSpace(entry.Text)
		if c.waiting != nil {
			c.waiting.Afterward = c.current.said
			c.waiting = nil
		}
	case isMessage(entry):
		marked.message = true
		c.waiting = nil
		did := strings.Join(c.current.calls, callSeparator)
		if !c.seen || entry.Time.After(c.readAt) {
			c.waiting = &habits.Moment{
				Machine: c.key.Machine,
				Project: c.key.Project,
				Session: c.key.Session,
				At:      entry.Time,
				Asked:   c.current.asked,
				Did:     did,
				Said:    c.current.said,
				User:    strings.TrimSpace(entry.Text),
			}
			marked.moment = c.waiting
			marked.opening = !c.spoken
		}
		c.spoken = true
		if c.current.said+did == "" {
			c.current = exchange{asked: strings.TrimSpace(entry.Text)}
		} else {
			c.unanswered = strings.TrimSpace(entry.Text)
		}
	}
	return marked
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

func (s *storedSession) keepOwnershipOnly() {
	for i, marked := range s.marks {
		s.marks[i] = mark{id: marked.id}
	}
	s.lastByLog = nil
}

func (s *storedSession) resolve(owners map[identity]int, index int) ([]habits.SessionDay, []habits.Moment) {
	counted := map[string]habits.SessionDay{}
	var moments []habits.Moment
	continued := false
	for _, marked := range s.marks {
		if owner, ok := owners[marked.id]; ok && owner != index {
			continued = continued || marked.main
			continue
		}
		owners[marked.id] = index
		if marked.moment != nil && (!marked.opening || continued) {
			moments = append(moments, *marked.moment)
		}
		s.count(counted, marked)
	}

	days := make([]habits.SessionDay, 0, len(counted))
	for _, name := range slices.Sorted(maps.Keys(counted)) {
		days = append(days, counted[name])
	}
	slices.SortStableFunc(moments, func(a, b habits.Moment) int { return a.At.Compare(b.At) })
	return days, moments
}

func (s *storedSession) count(counted map[string]habits.SessionDay, marked mark) {
	if !marked.message && !marked.command {
		return
	}
	name := marked.at.UTC().Format(time.DateOnly)
	day, ok := counted[name]
	if !ok {
		day = habits.SessionDay{Machine: s.key.Machine, Project: s.key.Project, Session: s.key.Session, Day: name}
	}
	if marked.message {
		day.Messages++
	}
	if marked.command {
		day.Commands++
	}
	if marked.withError {
		day.CommandsWithErrors++
	}
	counted[name] = day
}

func (e *exchange) addCall(entry sessionextract.Entry) {
	line := []rune(strings.Join(strings.Fields(entry.Text), " "))
	e.calls = append(e.calls, entry.Tool+": "+string(line[:min(len(line), maxCallRunes)]))
	e.calls = e.calls[max(len(e.calls)-maxCalls, 0):]
}

func isMessage(entry sessionextract.Entry) bool {
	text := strings.TrimSpace(entry.Text)
	return entry.Kind == sessionextract.KindUser && text != "" && text != sessionextract.InterruptionText
}
