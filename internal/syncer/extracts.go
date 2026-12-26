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
	"slices"
	"strings"
	"time"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/sessionextract"
	"claude-memory-sync/internal/sessionextract/readers"
	"claude-memory-sync/internal/synclist"
	"claude-memory-sync/internal/syncwire"
)

const (
	extractStateFile         = "extracts.json"
	extractStateVersion      = 2
	extractStateOlderVersion = 1
	extractQuietPeriod       = 30 * time.Minute
	extractSendBudget        = 2 * time.Minute
)

type sessionLog struct {
	sessionextract.Log
	reader   sessionextract.Reader
	key      string
	path     string
	failedAt time.Time
}

type sessionLogs struct {
	selected []sessionLog
	listed   map[string]map[string]bool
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
	selectsSessions := slices.ContainsFunc(slices.Collect(maps.Values(client.Roots)), func(r synclist.Root) bool { return len(r.Sessions.Include) > 0 })
	if !selectsSessions {
		if client.OldExtracts {
			return domain.Error(domain.ErrValidation, "the top-level key extracts moved to sessions under the root of the tool", slog.String("path", a.cfg.ConfigPath))
		}
		return nil
	}
	roots, err := resolveRoots(client, a.cfg.SlugPrefix)
	if err != nil {
		return domain.Error(err, "resolve sync roots")
	}

	start := a.now()
	logs, listErr := a.listSessionLogs(ctx, roots)
	state, err := a.loadExtractState(ctx, logs.listed)
	if err != nil {
		return errors.Join(listErr, err)
	}

	changed := changedLogs(logs.selected, state)

	due := slices.DeleteFunc(slices.Clone(changed), func(l sessionLog) bool { return start.Sub(l.ModTime) < extractQuietPeriod })
	if len(due) == 0 {
		return listErr
	}
	tally, err := a.sendLogs(ctx, due, state, start)
	if tally.sent > 0 {
		slog.InfoContext(ctx, "sent session extracts",
			slog.Int("sent", tally.sent),
			slog.Int("not_stored", tally.unstored),
			slog.Int("dropped_entries", tally.dropped),
			slog.Int("waiting", len(changed)-tally.recorded),
		)
	}
	return errors.Join(listErr, err)
}

func changedLogs(selected []sessionLog, state extractState) []sessionLog {
	var changed []sessionLog
	for _, log := range selected {
		record, recorded := state.Logs[log.key]
		if recorded && record.FailedAt.IsZero() && record.Size == log.Size && record.ModTime.Equal(log.ModTime) {
			continue
		}
		log.failedAt = record.FailedAt
		changed = append(changed, log)
	}
	slices.SortStableFunc(changed, func(x, y sessionLog) int {
		return cmp.Or(x.failedAt.Compare(y.failedAt), x.ModTime.Compare(y.ModTime))
	})
	return changed
}

func (a *Agent) listSessionLogs(ctx context.Context, roots rootSet) (sessionLogs, error) {
	found := sessionLogs{listed: map[string]map[string]bool{}}
	var errs []error
	for _, name := range roots.client.RootNames() {
		root := roots.client.Roots[name]
		if len(root.Sessions.Include) == 0 {
			continue
		}
		reader, ok := readers.For(string(root.Kind), a.cfg.SlugPrefix)
		if !ok {
			slog.WarnContext(ctx, "no session reader for this tool, sending nothing", slog.String("root", name), slog.String("kind", string(root.Kind)))
			continue
		}
		logs, err := reader.Logs(roots.paths[name])
		keys := make(map[string]bool, len(logs))
		for _, log := range logs {
			key := name + "/" + log.Rel
			keys[key] = true
			if root.Sessions.Match(log.Project) {
				path := filepath.Join(roots.paths[name], filepath.FromSlash(log.Rel))
				found.selected = append(found.selected, sessionLog{Log: log, reader: reader, key: key, path: path})
			}
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		found.listed[name] = keys
	}
	return found, errors.Join(errs...)
}

func (a *Agent) loadExtractState(ctx context.Context, listed map[string]map[string]bool) (extractState, error) {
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
	parsed := json.Unmarshal(data, &state) == nil
	if parsed && state.Version == extractStateOlderVersion {
		slog.InfoContext(ctx, "extract state has an older format, sending all sessions once more", slog.String("path", path))
		return empty, a.saveExtractState(empty)
	}
	if !parsed || state.Version != extractStateVersion || state.Logs == nil {
		slog.WarnContext(ctx, "extract state is unreadable, starting empty", slog.String("path", path))
		return empty, a.saveExtractState(empty)
	}

	known := len(state.Logs)
	maps.DeleteFunc(state.Logs, func(key string, _ extractRecord) bool {
		root, _, _ := strings.Cut(key, "/")
		keys, complete := listed[root]
		return complete && !keys[key]
	})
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

func (a *Agent) sendLogs(ctx context.Context, due []sessionLog, state extractState, start time.Time) (extractTally, error) {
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
		content, err := readExtract(extractor, log)
		if err != nil {
			readErrs = append(readErrs, err)
			continue
		}
		if content.changed {
			continue
		}
		if err := a.sendExtract(ctx, log, content, &tally); err != nil {
			state.Logs[log.key] = extractRecord{FailedAt: a.now()}
			return tally, errors.Join(append(readErrs, err, a.saveExtractState(state))...)
		}
		state.Logs[log.key] = extractRecord{Size: log.Size, ModTime: log.ModTime}
		if err := a.saveExtractState(state); err != nil {
			return tally, errors.Join(append(readErrs, err)...)
		}
		tally.recorded++
	}
	return tally, errors.Join(readErrs...)
}

func readExtract(extractor *sessionextract.Extractor, log sessionLog) (extractContent, error) {
	file := slog.String("file", log.key)
	source, err := os.Open(log.path)
	if err != nil {
		return extractContent{}, domain.Error(domain.ErrInternal, "open session log failed", file, slog.String("cause", err.Error()))
	}
	defer source.Close()

	extract, err := extractor.Read(log.reader, source)
	if err != nil {
		return extractContent{}, domain.Error(err, "extract session log failed", file)
	}
	info, err := os.Stat(log.path)
	if err != nil {
		return extractContent{}, domain.Error(domain.ErrInternal, "stat session log failed", file, slog.String("cause", err.Error()))
	}
	if info.Size() != log.Size || !info.ModTime().Equal(log.ModTime) {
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
	attrs := []slog.Attr{slog.String("project", log.Project), slog.String("session", log.Session), slog.String("log", log.Name)}
	if len(content.data) > syncwire.MaxExtractSize {
		slog.LogAttrs(ctx, slog.LevelWarn, "session extract is too large, not sending it", append(attrs, slog.Int("size", len(content.data)))...)
		return nil
	}

	resp, err := a.api.extract(ctx, syncwire.ExtractRequest{
		Tool:    log.reader.Tool(),
		Project: log.Project,
		Session: log.Session,
		Log:     log.Name,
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
