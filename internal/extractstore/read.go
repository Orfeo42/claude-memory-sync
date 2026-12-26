package extractstore

import (
	"bufio"
	"cmp"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/sessionextract"
)

const (
	maxHeaderBytes = 64 << 10
	logPathParts   = 4
)

type storedSession struct {
	detail  SessionDetail
	touched time.Time
}

func (s Store) List(ctx context.Context, query Query) (Listing, error) {
	sessions, err := s.sessions(ctx)
	if err != nil {
		return Listing{}, err
	}
	listing := Listing{Sessions: []Session{}, Projects: []ProjectTotal{}, Machines: []string{}}
	totals := map[string]ProjectTotal{}
	for _, session := range sessions {
		total := totals[session.Project]
		totals[session.Project] = ProjectTotal{Project: session.Project, Sessions: total.Sessions + 1, Bytes: total.Bytes + session.Bytes}
		listing.Machines = append(listing.Machines, session.Machine)
		if (query.Machine == "" || query.Machine == session.Machine) && (query.Project == "" || query.Project == session.Project) {
			listing.Sessions = append(listing.Sessions, session)
		}
	}
	for _, total := range totals {
		listing.Projects = append(listing.Projects, total)
	}
	slices.SortFunc(listing.Projects, func(a, b ProjectTotal) int { return cmp.Compare(a.Project, b.Project) })
	slices.Sort(listing.Machines)
	listing.Machines = slices.Compact(listing.Machines)
	slices.SortFunc(listing.Sessions, func(a, b Session) int {
		return cmp.Or(b.LastAt.Compare(a.LastAt), cmp.Compare(a.ID, b.ID))
	})
	listing.Total = len(listing.Sessions)
	listing.Sessions = listing.Sessions[min(max(query.Offset, 0), listing.Total):]
	if query.Limit > 0 {
		listing.Sessions = listing.Sessions[:min(query.Limit, len(listing.Sessions))]
	}
	return listing, nil
}

func (s Store) sessions(ctx context.Context) ([]Session, error) {
	keys, err := s.keys(ctx)
	if err != nil {
		return nil, err
	}
	sessions := make([]Session, 0, len(keys))
	for _, key := range keys {
		if err := ctx.Err(); err != nil {
			return nil, domain.WrapError(err)
		}
		stored, err := s.load(ctx, key)
		if err != nil {
			return nil, err
		}
		if len(stored.detail.Logs) > 0 {
			sessions = append(sessions, stored.detail.Session)
		}
	}
	return sessions, nil
}

func (s Store) Logs(ctx context.Context) ([]LogRef, error) {
	keys, err := s.keys(ctx)
	if err != nil {
		return nil, err
	}
	refs := []LogRef{}
	for _, key := range keys {
		if err := ctx.Err(); err != nil {
			return nil, domain.WrapError(err)
		}
		names, err := s.logNames(key)
		if err != nil {
			return nil, err
		}
		for _, name := range names {
			path := filepath.Join(s.sessionDir(key), name+logSuffix)
			info, err := os.Stat(path)
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, domain.Error(err, "stat session log failed", slog.String("path", path))
			}
			refs = append(refs, LogRef{Key: key, Log: name, Size: info.Size(), ModTime: info.ModTime()})
		}
	}
	slices.SortFunc(refs, func(a, b LogRef) int {
		return cmp.Or(
			cmp.Compare(a.Key.Machine, b.Key.Machine),
			cmp.Compare(a.Key.Project, b.Key.Project),
			cmp.Compare(a.Key.Session, b.Key.Session),
			cmp.Compare(a.Log, b.Log),
		)
	})
	return refs, nil
}

func (s Store) Get(ctx context.Context, id string) (SessionDetail, error) {
	key, err := s.resolve(ctx, id)
	if err != nil {
		return SessionDetail{}, err
	}
	stored, err := s.load(ctx, key)
	if err != nil {
		return SessionDetail{}, err
	}
	if len(stored.detail.Logs) == 0 {
		return SessionDetail{}, domain.Error(domain.ErrNotFound, "session not found", slog.String("id", id))
	}
	return stored.detail, nil
}

func (s Store) Entries(ctx context.Context, id, log string, offset, limit int) (EntryPage, error) {
	if !ValidLog(log) {
		return EntryPage{}, domain.Error(domain.ErrValidation, "session log name is not allowed", slog.String("log", log))
	}
	if offset < 0 || limit < 0 {
		return EntryPage{}, domain.Error(domain.ErrValidation, "offset and limit must not be negative")
	}
	key, err := s.resolve(ctx, id)
	if err != nil {
		return EntryPage{}, err
	}
	return s.readLog(ctx, key, log, offset, limit)
}

func (s Store) ReadLog(ctx context.Context, ref LogRef) ([]sessionextract.Entry, error) {
	if err := ref.Key.Validate(); err != nil {
		return nil, err
	}
	if !ValidLog(ref.Log) {
		return nil, domain.Error(domain.ErrValidation, "session log name is not allowed", slog.String("log", ref.Log))
	}
	page, err := s.readLog(ctx, ref.Key, ref.Log, 0, 0)
	if err != nil {
		return nil, err
	}
	return page.Entries, nil
}

func (s Store) readLog(ctx context.Context, key Key, log string, offset, limit int) (EntryPage, error) {
	path := filepath.Join(s.sessionDir(key), log+logSuffix)
	file, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return EntryPage{}, domain.Error(domain.ErrNotFound, "session log not found", slog.String("id", key.ID()), slog.String("log", log))
	}
	if err != nil {
		return EntryPage{}, domain.Error(err, "open session log failed", slog.String("path", path))
	}
	defer func() { _ = file.Close() }()

	buffered := bufio.NewReader(file)
	summary, err := readHeader(buffered)
	if err != nil {
		return EntryPage{}, domain.WrapError(err, slog.String("path", path))
	}
	plain, err := gzip.NewReader(buffered)
	if err != nil {
		return EntryPage{}, domain.Error(domain.ErrInternal, "read stored session log failed", slog.String("path", path), slog.String("cause", err.Error()))
	}
	page, err := readPage(ctx, plain, offset, limit)
	if err != nil {
		return EntryPage{}, domain.WrapError(err, slog.String("path", path))
	}
	page.Total = summary.Entries
	return page, nil
}

func readPage(ctx context.Context, r io.Reader, offset, limit int) (EntryPage, error) {
	page := EntryPage{Entries: []sessionextract.Entry{}}
	index := 0
	for entry, err := range sessionextract.ReadEntries(r) {
		if err != nil {
			return EntryPage{}, domain.Error(domain.ErrInternal, "read stored session log failed", slog.String("cause", err.Error()))
		}
		if err := ctx.Err(); err != nil {
			return EntryPage{}, domain.WrapError(err)
		}
		if index >= offset {
			page.Entries = append(page.Entries, entry)
		}
		index++
		if limit > 0 && len(page.Entries) == limit {
			break
		}
	}
	return page, nil
}

func readHeader(r *bufio.Reader) (LogSummary, error) {
	plain, err := gzip.NewReader(r)
	if err != nil {
		return LogSummary{}, domain.Error(domain.ErrInternal, "read session log header failed", slog.String("cause", err.Error()))
	}
	plain.Multistream(false)
	data, err := io.ReadAll(io.LimitReader(plain, maxHeaderBytes))
	if err != nil {
		return LogSummary{}, domain.Error(domain.ErrInternal, "read session log header failed", slog.String("cause", err.Error()))
	}
	var summary LogSummary
	if err := json.Unmarshal(data, &summary); err != nil {
		return LogSummary{}, domain.Error(domain.ErrInternal, "decode session log header failed", slog.String("cause", err.Error()))
	}
	return summary, nil
}

func (s Store) keys(ctx context.Context) ([]Key, error) {
	keys := []Key{}
	err := fs.WalkDir(os.DirFS(s.Dir), ".", func(path string, entry fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		key, ok := keyOfLog(path)
		if ok && !entry.IsDir() && (len(keys) == 0 || keys[len(keys)-1] != key) {
			keys = append(keys, key)
		}
		return nil
	})
	if err != nil {
		return nil, domain.Error(err, "read extract store dir failed", slog.String("path", s.Dir))
	}
	return keys, nil
}

func keyOfLog(path string) (Key, bool) {
	parts := strings.Split(path, "/")
	if len(parts) != logPathParts {
		return Key{}, false
	}
	key := Key{Machine: parts[0], Project: parts[1], Session: parts[2]}
	log, ok := strings.CutSuffix(parts[3], logSuffix)
	return key, ok && ValidLog(log) && key.Validate() == nil
}

func (s Store) logNames(key Key) ([]string, error) {
	dir := s.sessionDir(key)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, domain.Error(err, "read session dir failed", slog.String("path", dir))
	}
	logs := make([]string, 0, len(entries))
	for _, entry := range entries {
		log, ok := strings.CutSuffix(entry.Name(), logSuffix)
		if ok && !entry.IsDir() && ValidLog(log) {
			logs = append(logs, log)
		}
	}
	return logs, nil
}

func (s Store) resolve(ctx context.Context, id string) (Key, error) {
	keys, err := s.keys(ctx)
	if err != nil {
		return Key{}, err
	}
	for _, key := range keys {
		if key.ID() == id {
			return key, nil
		}
	}
	return Key{}, domain.Error(domain.ErrNotFound, "session not found", slog.String("id", id))
}

func (s Store) load(ctx context.Context, key Key) (storedSession, error) {
	names, err := s.logNames(key)
	if err != nil {
		return storedSession{}, err
	}
	stored := storedSession{detail: SessionDetail{
		Session: Session{ID: key.ID(), Machine: key.Machine, Project: key.Project, Session: key.Session},
		Logs:    []LogSummary{},
	}}
	for _, name := range names {
		path := filepath.Join(s.sessionDir(key), name+logSuffix)
		info, err := os.Stat(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return storedSession{}, domain.Error(err, "stat session log failed", slog.String("path", path))
		}
		summary, err := readSummary(path)
		if err != nil {
			domain.LogWarn(ctx, "skipping unreadable session log", err,
				slog.String("machine", key.Machine), slog.String("project", key.Project),
				slog.String("session", key.Session), slog.String("log", name))
			stored.touched = latest(stored.touched, info.ModTime())
			continue
		}
		summary.Log = name
		summary.Bytes = info.Size()
		stored.add(summary)
		stored.touched = latest(stored.touched, earliest(info.ModTime(), summary.LastAt))
	}
	slices.SortFunc(stored.detail.Logs, func(a, b LogSummary) int {
		if (a.Log == MainLog) != (b.Log == MainLog) {
			if a.Log == MainLog {
				return -1
			}
			return 1
		}
		return cmp.Or(a.FirstAt.Compare(b.FirstAt), cmp.Compare(a.Log, b.Log))
	})
	if len(stored.detail.Logs) > 0 {
		stored.detail.Tool = stored.detail.Logs[0].Tool
	}
	return stored, nil
}

func readSummary(path string) (LogSummary, error) {
	file, err := os.Open(path)
	if err != nil {
		return LogSummary{}, domain.Error(err, "open session log failed", slog.String("path", path))
	}
	defer func() { _ = file.Close() }()

	return readHeader(bufio.NewReader(file))
}

func (s *storedSession) add(summary LogSummary) {
	s.detail.Logs = append(s.detail.Logs, summary)
	s.detail.FirstAt = earliest(s.detail.FirstAt, summary.FirstAt)
	s.detail.LastAt = latest(s.detail.LastAt, summary.LastAt)
	s.detail.Entries += summary.Entries
	s.detail.Bytes += summary.Bytes
	if summary.Log == MainLog {
		s.detail.Title = summary.Title
		return
	}
	s.detail.Subagents++
}
