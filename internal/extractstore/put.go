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
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitutil"
	"claude-memory-sync/internal/sessionextract"
	"claude-memory-sync/internal/syncwire"
)

const maxTitleRunes = 160

type tally struct {
	summary LogSummary
	titled  bool
}

func (s Store) Spool() (*os.File, error) {
	if err := os.MkdirAll(s.Dir, dirPerm); err != nil {
		return nil, domain.Error(err, "create extract store dir failed", slog.String("path", s.Dir))
	}
	spool, err := os.CreateTemp(s.Dir, tempPattern)
	if err != nil {
		return nil, domain.Error(err, "create temp file failed")
	}
	return spool, nil
}

func (s Store) Put(ctx context.Context, key Key, upload Upload, cleaner Cleaner) (PutResult, error) {
	if err := key.Validate(); err != nil {
		return PutResult{}, err
	}
	if err := upload.Validate(); err != nil {
		return PutResult{}, err
	}
	deleted, err := s.deleted(key)
	if err != nil || deleted {
		return PutResult{}, err
	}
	body, err := s.Spool()
	if err != nil {
		return PutResult{}, err
	}
	defer func() {
		_ = body.Close()
		_ = os.Remove(body.Name())
	}()

	summary, err := writeBody(ctx, body, upload.Content, cleaner)
	if err != nil {
		return PutResult{}, domain.WrapError(err, slog.String("machine", key.Machine), slog.String("session", key.Session), slog.String("log", upload.Log))
	}
	summary.Log = upload.Log
	summary.Tool = upload.Tool
	summary.Source = upload.To
	dropped := summary.Dropped
	summary.Dropped += upload.Dropped
	packed := io.NewSectionReader(body, 0, math.MaxInt64)
	if upload.From > 0 {
		return s.extend(ctx, key, upload.From, summary, packed, dropped)
	}
	return s.replace(key, summary, packed, dropped)
}

func (s Store) replace(key Key, summary LogSummary, content io.Reader, dropped int) (PutResult, error) {
	if summary.Entries == 0 {
		return s.publish(key, summary, "", dropped)
	}
	staged, err := s.stage(summary, content)
	if err != nil {
		return PutResult{}, err
	}
	defer func() { _ = os.Remove(staged) }()
	return s.publish(key, summary, staged, dropped)
}

func writeBody(ctx context.Context, body io.Writer, content io.Reader, cleaner Cleaner) (LogSummary, error) {
	plain, err := gzip.NewReader(content)
	if err != nil {
		return LogSummary{}, domain.Error(domain.ErrValidation, "session content is not gzip", slog.String("cause", err.Error()))
	}
	limited := &io.LimitedReader{R: plain, N: syncwire.MaxExtractContentSize + 1}
	packed := gzip.NewWriter(body)
	result := tally{}
	for entry, err := range sessionextract.ReadEntries(limited) {
		if limited.N == 0 {
			break
		}
		if err != nil {
			return LogSummary{}, domain.WrapError(err)
		}
		if err := ctx.Err(); err != nil {
			return LogSummary{}, domain.WrapError(err)
		}
		if err := result.keep(packed, entry, cleaner); err != nil {
			return LogSummary{}, err
		}
	}
	if limited.N == 0 {
		return LogSummary{}, domain.Error(domain.ErrValidation, "session content is too large")
	}
	if err := packed.Close(); err != nil {
		return LogSummary{}, domain.Error(err, "compress session entries failed")
	}
	return result.summary, nil
}

func (t *tally) keep(packed io.Writer, entry sessionextract.Entry, cleaner Cleaner) error {
	switch entry.Kind {
	case sessionextract.KindUser, sessionextract.KindAssistant, sessionextract.KindToolCall, sessionextract.KindToolOutput:
	default:
		return domain.Error(domain.ErrValidation, "session entry kind is unknown", slog.String("kind", string(entry.Kind)))
	}
	cleaned, ok := cleaner.CleanEntry(entry)
	if !ok {
		t.summary.Dropped++
		return nil
	}
	if err := sessionextract.WriteEntries(packed, []sessionextract.Entry{cleaned}); err != nil {
		return domain.WrapError(err)
	}
	t.add(cleaned)
	return nil
}

func (t *tally) add(entry sessionextract.Entry) {
	t.summary.Entries++
	t.summary.FirstAt = earliest(t.summary.FirstAt, entry.Time)
	t.summary.LastAt = latest(t.summary.LastAt, entry.Time)
	if t.titled || entry.Kind != sessionextract.KindUser {
		return
	}
	t.titled = true
	for line := range strings.SplitSeq(entry.Text, "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			runes := []rune(trimmed)
			t.summary.Title = string(runes[:min(len(runes), maxTitleRunes)])
			return
		}
	}
}

func earliest(current, candidate time.Time) time.Time {
	if candidate.IsZero() || (!current.IsZero() && current.Before(candidate)) {
		return current
	}
	return candidate
}

func latest(current, candidate time.Time) time.Time {
	if candidate.After(current) {
		return candidate
	}
	return current
}

func (s Store) stage(summary LogSummary, content io.Reader) (string, error) {
	staged, err := os.CreateTemp(s.Dir, tempPattern)
	if err != nil {
		return "", domain.Error(err, "create temp file failed")
	}
	err = writeLog(staged, summary, content)
	if closeErr := staged.Close(); err == nil && closeErr != nil {
		err = domain.Error(closeErr, "close session log failed")
	}
	if err != nil {
		_ = os.Remove(staged.Name())
		return "", err
	}
	return staged.Name(), nil
}

func writeLog(staged *os.File, summary LogSummary, content io.Reader) error {
	header := gzip.NewWriter(staged)
	if err := json.NewEncoder(header).Encode(summary); err != nil {
		return domain.Error(err, "write session log header failed")
	}
	if err := header.Close(); err != nil {
		return domain.Error(err, "write session log header failed")
	}
	if _, err := io.Copy(staged, content); err != nil {
		return domain.Error(err, "write session entries failed")
	}
	if err := staged.Sync(); err != nil {
		return domain.Error(err, "sync session log failed")
	}
	return nil
}

func (s Store) publish(key Key, summary LogSummary, staged string, dropped int) (PutResult, error) {
	var result PutResult
	err := gitutil.WithFileLock(s.lockPath(key.Machine), func() error {
		deleted, err := s.deleted(key)
		if err != nil || deleted {
			return err
		}
		dir := s.sessionDir(key)
		target := filepath.Join(dir, summary.Log+logSuffix)
		if staged == "" {
			if err := os.Remove(target); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return domain.Error(err, "remove session log failed", slog.String("path", target))
			}
			_ = os.Remove(dir)
			result = PutResult{Dropped: dropped}
			return nil
		}
		if err := os.MkdirAll(dir, dirPerm); err != nil {
			return domain.Error(err, "create session dir failed", slog.String("path", dir))
		}
		if err := os.Rename(staged, target); err != nil {
			return domain.Error(err, "store session log failed", slog.String("path", target))
		}
		result = PutResult{Stored: true, Entries: summary.Entries, Dropped: dropped}
		return nil
	})
	return result, err
}

func (s Store) extend(ctx context.Context, key Key, from int64, part LogSummary, content io.Reader, dropped int) (PutResult, error) {
	var result PutResult
	err := gitutil.WithFileLock(s.lockPath(key.Machine), func() error {
		var err error
		result, err = s.appendLocked(ctx, key, from, part, content, dropped)
		return err
	})
	return result, err
}

func (s Store) appendLocked(ctx context.Context, key Key, from int64, part LogSummary, content io.Reader, dropped int) (PutResult, error) {
	deleted, err := s.deleted(key)
	if err != nil || deleted {
		return PutResult{}, err
	}
	target := filepath.Join(s.sessionDir(key), part.Log+logSuffix)
	file, err := os.Open(target)
	if errors.Is(err, fs.ErrNotExist) {
		return PutResult{Moved: true}, nil
	}
	if err != nil {
		return PutResult{}, domain.Error(err, "open session log failed", slog.String("path", target))
	}
	defer func() { _ = file.Close() }()

	stored := bufio.NewReader(file)
	merged, err := readHeader(stored)
	if err != nil {
		domain.LogWarn(ctx, "not appending to unreadable session log", err,
			slog.String("machine", key.Machine), slog.String("project", key.Project),
			slog.String("session", key.Session), slog.String("log", part.Log))
	}
	if merged.Source != from || merged.Tool != part.Tool {
		return PutResult{Moved: true}, nil
	}
	merged.Title = cmp.Or(merged.Title, part.Title)
	merged.FirstAt = earliest(merged.FirstAt, part.FirstAt)
	merged.LastAt = latest(merged.LastAt, part.LastAt)
	merged.Entries += part.Entries
	merged.Dropped += part.Dropped
	merged.Source = part.Source

	staged, err := s.stage(merged, io.MultiReader(stored, content))
	if err != nil {
		return PutResult{}, err
	}
	defer func() { _ = os.Remove(staged) }()
	if err := os.Rename(staged, target); err != nil {
		return PutResult{}, domain.Error(err, "store session log failed", slog.String("path", target))
	}
	return PutResult{Stored: true, Entries: part.Entries, Dropped: dropped}, nil
}

func (s Store) lockPath(machine string) string {
	return filepath.Join(s.Dir, machine+lockSuffix)
}

func (s Store) sessionDir(key Key) string {
	return filepath.Join(s.Dir, key.Machine, key.Project, key.Session)
}

func (s Store) deleted(key Key) (bool, error) {
	_, err := os.Stat(s.sessionDir(key) + markerSuffix)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, domain.Error(err, "check deletion marker failed", slog.String("session", key.Session))
	}
	return true, nil
}
