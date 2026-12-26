package syncer

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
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
	lineSearchChunk          = 64 << 10
	stateSaveInterval        = time.Second
)

type sessionLog struct {
	sessionextract.Log
	reader sessionextract.Reader
	key    string
	path   string
}

type sessionLogs struct {
	selected []sessionLog
	listed   map[string]map[string]bool
}

type extractRecord struct {
	Size     int64     `json:"size"`
	ModTime  time.Time `json:"mod_time"`
	Position int64     `json:"position,omitempty"`
	Sum      string    `json:"sum,omitempty"`
	FailedAt time.Time `json:"failed_at,omitzero"`
}

type extractState struct {
	Version int                      `json:"version"`
	Logs    map[string]extractRecord `json:"logs"`
}

type cleanJob struct {
	log      sessionLog
	previous extractRecord
}

type cleanedLog struct {
	log     sessionLog
	part    extractPart
	record  extractRecord
	settled bool
	err     error
}

type logResume struct {
	from int64
	sum  string
}

type newPart struct {
	extract sessionextract.Extract
	from    int64
	to      int64
	sum     string
	changed bool
}

type extractCycle struct {
	moved    []cleanJob
	logErrs  []error
	unsaved  bool
	savedAt  time.Time
	requests int
	bytes    int
	sent     int
	unstored int
	dropped  int
	recorded int
	cleaning time.Duration
	sending  time.Duration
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
	cycle, err := a.sendLogs(ctx, due, state)
	if cycle.sent > 0 {
		slog.InfoContext(ctx, "sent session extracts",
			slog.Int("sent", cycle.sent),
			slog.Int("not_stored", cycle.unstored),
			slog.Int("dropped_entries", cycle.dropped),
			slog.Int("waiting", len(changed)-cycle.recorded),
			slog.Int("requests", cycle.requests),
			slog.Int("bytes", cycle.bytes),
			slog.Int64("clean_ms", cycle.cleaning.Milliseconds()),
			slog.Int64("send_ms", cycle.sending.Milliseconds()),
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
		changed = append(changed, log)
	}
	slices.SortStableFunc(changed, func(x, y sessionLog) int { return x.ModTime.Compare(y.ModTime) })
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

func (a *Agent) sendLogs(ctx context.Context, due []sessionLog, state extractState) (extractCycle, error) {
	var cycle extractCycle
	if _, err := a.sendBatch(ctx, nil, state, &cycle); err != nil {
		return cycle, domain.Error(err, "check the session extract endpoint")
	}
	pool, err := sessionextract.NewPool([]string{a.cfg.Token}, len(due))
	if err != nil {
		return cycle, err
	}

	jobs := make([]cleanJob, len(due))
	for i, log := range due {
		jobs[i] = cleanJob{log: log, previous: state.Logs[log.key]}
	}
	err = a.sendRound(ctx, pool, jobs, state, &cycle)
	if err == nil && len(cycle.moved) > 0 {
		again := cycle.moved
		cycle.moved = nil
		err = a.sendRound(ctx, pool, again, state, &cycle)
		for _, job := range cycle.moved {
			slog.LogAttrs(ctx, slog.LevelWarn, "session extract moved again, trying in a later cycle",
				slog.String("project", job.log.Project), slog.String("session", job.log.Session), slog.String("log", job.log.Name))
		}
	}
	return cycle, errors.Join(append(cycle.logErrs, err, a.saveChanged(state, &cycle))...)
}

func (a *Agent) sendRound(ctx context.Context, pool []*sessionextract.Extractor, jobs []cleanJob, state extractState, cycle *extractCycle) error {
	started := time.Now()
	cleaned := sessionextract.Each(ctx, pool, jobs, cleanLog)
	cycle.cleaning += time.Since(started)

	var queued []cleanedLog
	for _, result := range cleaned {
		switch {
		case result.err != nil:
			cycle.logErrs = append(cycle.logErrs, result.err)
		case len(result.part.content) > 0:
			queued = append(queued, result)
		case result.settled:
			state.Logs[result.log.key] = result.record
			cycle.recorded++
			cycle.unsaved = true
		}
	}
	if err := ctx.Err(); err != nil {
		return domain.Error(err, "clean session logs")
	}

	return a.sendQueued(ctx, queued, state, cycle)
}

func (a *Agent) sendQueued(ctx context.Context, queued []cleanedLog, state extractState, cycle *extractCycle) error {
	failedBefore := func(c cleanedLog) bool { return !state.Logs[c.log.key].FailedAt.IsZero() }
	alone := slices.DeleteFunc(slices.Clone(queued), func(c cleanedLog) bool { return !failedBefore(c) })
	together := slices.DeleteFunc(queued, failedBefore)

	for first := 0; first < len(together); {
		last, size := first+1, together[first].part.wireSize
		for last < len(together) && last-first < a.api.batchParts && size+together[last].part.wireSize <= a.api.batchLimit {
			size += together[last].part.wireSize
			last++
		}
		failed, err := a.sendParts(ctx, together[first:last], state, cycle)
		if err != nil {
			return err
		}
		alone = append(alone, failed...)
		first = last
	}

	slices.SortStableFunc(alone, func(x, y cleanedLog) int {
		return state.Logs[x.log.key].FailedAt.Compare(state.Logs[y.log.key].FailedAt)
	})
	for i := range alone {
		if _, err := a.sendParts(ctx, alone[i:i+1], state, cycle); err != nil {
			return err
		}
	}
	return nil
}

func (a *Agent) sendParts(ctx context.Context, batch []cleanedLog, state extractState, cycle *extractCycle) ([]cleanedLog, error) {
	started := time.Now()
	defer func() { cycle.sending += time.Since(started) }()

	cycle.requests++
	unanswered, sendErr := a.sendBatch(ctx, batch, state, cycle)
	failedAt := a.now()
	for _, cleaned := range unanswered {
		record := state.Logs[cleaned.log.key]
		record.FailedAt = failedAt
		state.Logs[cleaned.log.key] = record
		cycle.unsaved = true
	}
	if err := a.saveChanged(state, cycle); err != nil {
		return nil, errors.Join(sendErr, err)
	}
	if sendErr == nil {
		return nil, nil
	}
	if len(batch) == 1 {
		log := batch[0].log
		sendErr = domain.WrapError(sendErr, slog.String("project", log.Project), slog.String("session", log.Session), slog.String("log", log.Name))
	}
	if err := ctx.Err(); err != nil {
		return nil, errors.Join(sendErr, domain.Error(err, "send session extracts"))
	}
	if _, err := a.sendBatch(ctx, nil, state, cycle); err != nil {
		return nil, errors.Join(sendErr, domain.Error(err, "check the session extract endpoint"))
	}
	if len(batch) > 1 && len(unanswered) > 0 {
		domain.LogWarn(ctx, "request with several session extracts failed, sending the unanswered ones alone", sendErr, slog.Int("unanswered", len(unanswered)))
		return unanswered, nil
	}
	cycle.logErrs = append(cycle.logErrs, sendErr)
	return nil, nil
}

func cleanLog(ctx context.Context, extractor *sessionextract.Extractor, job cleanJob) cleanedLog {
	log := job.log
	result := cleanedLog{log: log, record: extractRecord{Size: log.Size, ModTime: log.ModTime}}
	file := slog.String("file", log.key)
	added, err := readNewPart(extractor, log, job.previous)
	if err != nil {
		result.err = domain.Error(err, "read session log", file)
		return result
	}
	if added.changed {
		return result
	}
	extract := added.extract
	if len(extract.Entries) == 0 {
		if added.from > 0 {
			result.record.Position, result.record.Sum = job.previous.Position, job.previous.Sum
		}
		result.settled = true
		return result
	}

	content, err := compressEntries(extract.Entries)
	if err != nil {
		result.err = domain.Error(err, "compress session extract", file)
		return result
	}
	if len(content) > syncwire.MaxExtractSize {
		slog.LogAttrs(ctx, slog.LevelWarn, "session extract is too large, not sending it",
			slog.String("project", log.Project), slog.String("session", log.Session), slog.String("log", log.Name), slog.Int("size", len(content)))
		result.settled = true
		return result
	}

	header := syncwire.ExtractHeader{
		Tool:    log.reader.Tool(),
		Project: log.Project,
		Session: log.Session,
		Log:     log.Name,
		Dropped: extract.Stats.DroppedSensitive + extract.Stats.DroppedSuspicious,
		From:    added.from,
		To:      added.to,
		Size:    int64(len(content)),
	}
	line, err := json.Marshal(header)
	if err != nil {
		result.err = domain.Error(domain.ErrInternal, "encode extract header failed", file, slog.String("cause", err.Error()))
		return result
	}
	result.part = extractPart{header: header, content: content, wireSize: len(line) + 1 + len(content)}
	result.record.Position, result.record.Sum = added.to, added.sum
	return result
}

func readNewPart(extractor *sessionextract.Extractor, log sessionLog, previous extractRecord) (newPart, error) {
	source, err := os.Open(log.path)
	if err != nil {
		return newPart{}, domain.Error(domain.ErrInternal, "open session log failed", slog.String("cause", err.Error()))
	}
	defer source.Close()

	to, err := completeSize(source, log.Size)
	if err != nil {
		return newPart{}, err
	}
	resume, err := resumePoint(source, to, previous)
	if err != nil {
		return newPart{}, err
	}
	added := newPart{from: resume.from, to: to, sum: resume.sum}
	if added.from < to {
		added.extract, err = extractor.ReadFrom(log.reader, io.NewSectionReader(source, 0, to), added.from)
		if err != nil {
			return newPart{}, domain.Error(err, "extract session log failed")
		}
	}
	info, err := os.Stat(log.path)
	if err != nil {
		return newPart{}, domain.Error(domain.ErrInternal, "stat session log failed", slog.String("cause", err.Error()))
	}
	added.changed = info.Size() != log.Size || !info.ModTime().Equal(log.ModTime)
	return added, nil
}

func completeSize(source io.ReaderAt, size int64) (int64, error) {
	buffer := make([]byte, lineSearchChunk)
	for end := size; end > 0; end -= lineSearchChunk {
		offset := max(0, end-lineSearchChunk)
		read, err := source.ReadAt(buffer[:end-offset], offset)
		if err != nil && !errors.Is(err, io.EOF) {
			return 0, domain.Error(domain.ErrInternal, "read session log failed", slog.String("cause", err.Error()))
		}
		if newline := bytes.LastIndexByte(buffer[:read], '\n'); newline >= 0 {
			return offset + int64(newline) + 1, nil
		}
	}
	return 0, nil
}

func resumePoint(source io.ReaderAt, to int64, previous extractRecord) (logResume, error) {
	var resume logResume
	hasher := sha256.New()
	complete := io.NewSectionReader(source, 0, to)
	if previous.Position > 0 && previous.Position <= to {
		if _, err := io.CopyN(hasher, complete, previous.Position); err != nil && !errors.Is(err, io.EOF) {
			return logResume{}, domain.Error(domain.ErrInternal, "hash session log failed", slog.String("cause", err.Error()))
		}
		if hex.EncodeToString(hasher.Sum(nil)) == previous.Sum {
			resume.from = previous.Position
		}
	}
	if _, err := io.Copy(hasher, complete); err != nil {
		return logResume{}, domain.Error(domain.ErrInternal, "hash session log failed", slog.String("cause", err.Error()))
	}
	resume.sum = hex.EncodeToString(hasher.Sum(nil))
	return resume, nil
}

func compressEntries(entries []sessionextract.Entry) ([]byte, error) {
	var compressed bytes.Buffer
	zipper := gzip.NewWriter(&compressed)
	writeErr := sessionextract.WriteEntries(zipper, entries)
	if err := errors.Join(writeErr, zipper.Close()); err != nil {
		return nil, domain.Error(domain.ErrInternal, "compress failed", slog.String("cause", err.Error()))
	}
	return compressed.Bytes(), nil
}

func (a *Agent) sendBatch(ctx context.Context, batch []cleanedLog, state extractState, cycle *extractCycle) ([]cleanedLog, error) {
	parts := make([]extractPart, len(batch))
	for i, cleaned := range batch {
		parts[i] = cleaned.part
		cycle.bytes += len(cleaned.part.content)
	}
	answered := make(map[string]bool, len(batch))
	answers, err := a.api.extractBatch(ctx, parts)
	if err == nil {
		defer answers.close()
		for err == nil && answers.next() {
			err = a.takeResult(ctx, batch, answers.result, answered, state, cycle)
		}
		err = cmp.Or(err, answers.failure)
	}

	unanswered := slices.DeleteFunc(slices.Clone(batch), func(c cleanedLog) bool { return answered[c.log.key] })
	err = domain.Error(err, "send session extracts", slog.Int("logs", len(batch)))
	if err == nil && len(unanswered) > 0 {
		err = domain.Error(domain.ErrUpstream, "memory server answer ended early", slog.Int("unanswered", len(unanswered)))
	}
	return unanswered, err
}

func (a *Agent) takeResult(ctx context.Context, batch []cleanedLog, result syncwire.ExtractResult, answered map[string]bool, state extractState, cycle *extractCycle) error {
	if result.Index < 0 || result.Index >= len(batch) || answered[batch[result.Index].log.key] {
		return domain.Error(domain.ErrUpstream, "memory server answered a log it was not asked about", slog.Int("index", result.Index))
	}
	if err := applyResult(ctx, batch[result.Index], result, state, cycle); err != nil {
		return err
	}
	answered[batch[result.Index].log.key] = true
	if a.now().Sub(cycle.savedAt) < stateSaveInterval {
		return nil
	}
	return a.saveChanged(state, cycle)
}

func applyResult(ctx context.Context, cleaned cleanedLog, result syncwire.ExtractResult, state extractState, cycle *extractCycle) error {
	attrs := []slog.Attr{slog.String("project", cleaned.log.Project), slog.String("session", cleaned.log.Session), slog.String("log", cleaned.log.Name)}
	switch result.Status {
	case syncwire.ExtractStored, syncwire.ExtractIgnored:
		state.Logs[cleaned.log.key] = cleaned.record
		cycle.sent++
		cycle.dropped += result.Dropped
		if result.Status == syncwire.ExtractIgnored {
			cycle.unstored++
		}
	case syncwire.ExtractRejected:
		slog.LogAttrs(ctx, slog.LevelWarn, "session extract rejected, not sending it again", attrs...)
		state.Logs[cleaned.log.key] = extractRecord{Size: cleaned.log.Size, ModTime: cleaned.log.ModTime}
	case syncwire.ExtractMoved:
		cycle.moved = append(cycle.moved, cleanJob{log: cleaned.log})
		return nil
	case syncwire.ExtractFailed:
		slog.LogAttrs(ctx, slog.LevelWarn, "memory server failed to store a session extract, trying in a later cycle", attrs...)
		return nil
	default:
		return domain.Error(domain.ErrUpstream, "memory server answered with an unknown status", slog.String("status", string(result.Status)))
	}
	cycle.recorded++
	cycle.unsaved = true
	return nil
}

func (a *Agent) saveChanged(state extractState, cycle *extractCycle) error {
	if !cycle.unsaved {
		return nil
	}
	if err := a.saveExtractState(state); err != nil {
		return err
	}
	cycle.unsaved = false
	cycle.savedAt = a.now()
	return nil
}
