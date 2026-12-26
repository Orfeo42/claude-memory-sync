package syncer

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/projectslug"
	"claude-memory-sync/internal/sessionextract"
	"claude-memory-sync/internal/synclist"
	"claude-memory-sync/internal/syncwire"
	"claude-memory-sync/internal/usagescan"
)

const (
	extractStateFile    = "extracts.json"
	extractStateVersion = 1
	extractQuietPeriod  = 30 * time.Minute
	extractSendBudget   = 2 * time.Minute

	sessionProjectsDir = "projects"
	sessionLogSuffix   = ".jsonl"
	mainSessionLog     = "main"
	subagentsDir       = "subagents"
	subagentPrefix     = "agent-"

	mainLogSegments        = 2
	minSubagentLogSegments = 4
)

var subagentIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

type sessionLog struct {
	rel      string
	slug     string
	project  string
	session  string
	name     string
	size     int64
	modTime  time.Time
	failedAt time.Time
}

type extractRecord struct {
	Size     int64     `json:"size"`
	ModTime  time.Time `json:"mod_time"`
	FailedAt time.Time `json:"failed_at,omitzero"`
}

type extractState struct {
	Version int                      `json:"version"`
	Logs    map[string]extractRecord `json:"logs"`
}

type extractContent struct {
	data    []byte
	dropped int
	changed bool
}

type extractTally struct {
	sent     int
	unstored int
	dropped  int
	recorded int
}

func (a *Agent) SendExtracts(ctx context.Context) error {
	client, err := a.loadClientConfig(ctx)
	if err != nil {
		return err
	}
	if len(client.Extracts.Projects) == 0 {
		return nil
	}
	roots, err := resolveRoots(client, a.cfg.SlugPrefix)
	if err != nil {
		return domain.Error(err, "resolve sync roots")
	}
	claudeDir, ok := roots.claudeDir()
	if !ok {
		return nil
	}

	start := a.now()
	projects := filepath.Join(claudeDir, sessionProjectsDir)
	rels, err := usagescan.ListLogs(projects)
	if err != nil {
		return err
	}
	state, err := a.loadExtractState(ctx, rels)
	if err != nil {
		return err
	}
	changed, statErr := a.changedLogs(projects, client.Extracts, rels, state)

	due := slices.DeleteFunc(slices.Clone(changed), func(l sessionLog) bool { return start.Sub(l.modTime) < extractQuietPeriod })
	if len(due) == 0 {
		return statErr
	}
	tally, err := a.sendLogs(ctx, projects, due, state, start)
	if tally.sent > 0 {
		slog.InfoContext(ctx, "sent session extracts",
			slog.Int("sent", tally.sent),
			slog.Int("not_stored", tally.unstored),
			slog.Int("dropped_entries", tally.dropped),
			slog.Int("waiting", len(changed)-tally.recorded),
		)
	}
	return errors.Join(statErr, err)
}

func (a *Agent) loadExtractState(ctx context.Context, rels []string) (extractState, error) {
	path := filepath.Join(a.cfg.StateDir, extractStateFile)
	empty := extractState{Version: extractStateVersion, Logs: map[string]extractRecord{}}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return empty, nil
	}
	if err != nil {
		return extractState{}, domain.Error(err, "read extract state", slog.String("path", path))
	}

	var state extractState
	readable := json.Unmarshal(data, &state) == nil && state.Version == extractStateVersion && state.Logs != nil
	if !readable {
		slog.WarnContext(ctx, "extract state is unreadable, starting empty", slog.String("path", path))
		return empty, nil
	}

	listed := make(map[string]bool, len(rels))
	for _, rel := range rels {
		listed[rel] = true
	}
	known := len(state.Logs)
	maps.DeleteFunc(state.Logs, func(rel string, _ extractRecord) bool { return !listed[rel] })
	if len(state.Logs) == known {
		return state, nil
	}
	return state, a.saveExtractState(state)
}

func (a *Agent) saveExtractState(state extractState) error {
	data, err := json.Marshal(state)
	if err != nil {
		return domain.Error(err, "encode extract state")
	}
	if err := os.MkdirAll(a.cfg.StateDir, 0o750); err != nil {
		return domain.Error(err, "create state dir", slog.String("path", a.cfg.StateDir))
	}
	tmp, err := os.CreateTemp(a.cfg.StateDir, ".extracts-*.tmp")
	if err != nil {
		return domain.Error(err, "create extract state temp file", slog.String("path", a.cfg.StateDir))
	}
	_, writeErr := tmp.Write(data)
	err = errors.Join(writeErr, tmp.Close())
	if err == nil {
		err = os.Rename(tmp.Name(), filepath.Join(a.cfg.StateDir, extractStateFile))
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
		return domain.Error(err, "replace extract state", slog.String("path", a.cfg.StateDir))
	}
	return nil
}

func parseSessionLog(rel string) (sessionLog, bool) {
	parts := strings.Split(rel, "/")
	file, isLog := strings.CutSuffix(parts[len(parts)-1], sessionLogSuffix)
	if !isLog {
		return sessionLog{}, false
	}
	log := sessionLog{rel: rel, slug: parts[0], name: mainSessionLog}
	switch {
	case len(parts) == mainLogSegments:
		log.session = file
	case len(parts) >= minSubagentLogSegments:
		id, isAgent := strings.CutPrefix(file, subagentPrefix)
		if parts[2] != subagentsDir || !isAgent || !subagentIDPattern.MatchString(id) {
			return sessionLog{}, false
		}
		log.session = parts[1]
		log.name = file
	default:
		return sessionLog{}, false
	}
	id, err := uuid.Parse(log.session)
	return log, err == nil && id.String() == log.session
}

func (a *Agent) changedLogs(projects string, extracts synclist.Extracts, rels []string, state extractState) ([]sessionLog, error) {
	var changed []sessionLog
	var errs []error
	for _, rel := range rels {
		log, ok := parseSessionLog(rel)
		if !ok {
			continue
		}
		log.project, ok = projectslug.Key(log.slug, a.cfg.SlugPrefix)
		if !ok || !extracts.Match(log.project) {
			continue
		}
		info, err := os.Stat(filepath.Join(projects, filepath.FromSlash(rel)))
		if err != nil {
			errs = append(errs, domain.Error(domain.ErrInternal, "stat session log failed", slog.String("file", rel), slog.String("cause", err.Error())))
			continue
		}
		log.size = info.Size()
		log.modTime = info.ModTime()
		record, recorded := state.Logs[rel]
		if recorded && record.FailedAt.IsZero() && record.Size == log.size && record.ModTime.Equal(log.modTime) {
			continue
		}
		log.failedAt = record.FailedAt
		changed = append(changed, log)
	}
	slices.SortStableFunc(changed, func(x, y sessionLog) int {
		return cmp.Or(x.failedAt.Compare(y.failedAt), x.modTime.Compare(y.modTime))
	})
	return changed, errors.Join(errs...)
}

func (a *Agent) sendLogs(ctx context.Context, projects string, due []sessionLog, state extractState, start time.Time) (extractTally, error) {
	var tally extractTally
	extractor, err := sessionextract.New([]string{a.cfg.Token})
	if err != nil {
		return tally, err
	}

	var readErrs []error
	for _, log := range due {
		if a.now().Sub(start) >= extractSendBudget {
			break
		}
		content, err := readExtract(extractor, projects, log)
		if err != nil {
			readErrs = append(readErrs, err)
			continue
		}
		if content.changed {
			continue
		}
		if err := a.sendExtract(ctx, log, content, &tally); err != nil {
			state.Logs[log.rel] = extractRecord{FailedAt: a.now()}
			return tally, errors.Join(append(readErrs, err, a.saveExtractState(state))...)
		}
		state.Logs[log.rel] = extractRecord{Size: log.size, ModTime: log.modTime}
		if err := a.saveExtractState(state); err != nil {
			return tally, errors.Join(append(readErrs, err)...)
		}
		tally.recorded++
	}
	return tally, errors.Join(readErrs...)
}

func readExtract(extractor *sessionextract.Extractor, projects string, log sessionLog) (extractContent, error) {
	path := filepath.Join(projects, filepath.FromSlash(log.rel))
	file := slog.String("file", log.rel)
	source, err := os.Open(path)
	if err != nil {
		return extractContent{}, domain.Error(domain.ErrInternal, "open session log failed", file, slog.String("cause", err.Error()))
	}
	defer source.Close()

	extract, err := extractor.Read(nil, source)
	if err != nil {
		return extractContent{}, domain.Error(err, "extract session log failed", file)
	}
	info, err := os.Stat(path)
	if err != nil {
		return extractContent{}, domain.Error(domain.ErrInternal, "stat session log failed", file, slog.String("cause", err.Error()))
	}
	if info.Size() != log.size || !info.ModTime().Equal(log.modTime) {
		return extractContent{changed: true}, nil
	}
	if len(extract.Entries) == 0 {
		return extractContent{}, nil
	}

	var compressed bytes.Buffer
	zipper := gzip.NewWriter(&compressed)
	writeErr := sessionextract.WriteEntries(zipper, extract.Entries)
	if err := errors.Join(writeErr, zipper.Close()); err != nil {
		return extractContent{}, domain.Error(domain.ErrInternal, "compress session extract failed", file, slog.String("cause", err.Error()))
	}
	dropped := extract.Stats.DroppedSensitive + extract.Stats.DroppedSuspicious
	return extractContent{data: compressed.Bytes(), dropped: dropped}, nil
}

func (a *Agent) sendExtract(ctx context.Context, log sessionLog, content extractContent, tally *extractTally) error {
	if len(content.data) == 0 {
		return nil
	}
	attrs := []slog.Attr{slog.String("project", log.project), slog.String("session", log.session), slog.String("log", log.name)}
	if len(content.data) > syncwire.MaxExtractSize {
		slog.LogAttrs(ctx, slog.LevelWarn, "session extract is too large, not sending it", append(attrs, slog.Int("size", len(content.data)))...)
		return nil
	}

	resp, err := a.api.extract(ctx, syncwire.ExtractRequest{
		Project: log.project,
		Session: log.session,
		Log:     log.name,
		Dropped: content.dropped,
		Content: content.data,
	})
	if errors.Is(err, domain.ErrValidation) {
		domain.LogWarn(ctx, "session extract rejected, not sending it again", err, attrs...)
		return nil
	}
	if err != nil {
		return domain.Error(err, "send session extract", attrs...)
	}
	tally.sent++
	tally.dropped += resp.Dropped
	if !resp.Stored {
		tally.unstored++
	}
	return nil
}
