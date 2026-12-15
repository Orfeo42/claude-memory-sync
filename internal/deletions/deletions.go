package deletions

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"slices"
	"strings"
	"time"

	"claude-memory-sync/internal/domain"
)

const (
	FileName      = "deletions.json"
	FormatVersion = 1
	MaxSize       = 1 << 20
)

type Record struct {
	Path string    `json:"path"`
	At   time.Time `json:"at"`
}

type File struct {
	Version int      `json:"version"`
	Deleted []Record `json:"deleted"`
}

func validateRecords(records []Record) error {
	seen := make(map[string]bool, len(records))
	for i, record := range records {
		if record.Path == "." || !fs.ValidPath(record.Path) {
			return domain.Error(domain.ErrValidation, "deletions file path is invalid", slog.String("path", record.Path))
		}
		if record.At.IsZero() {
			return domain.Error(domain.ErrValidation, "deletions file time is missing", slog.String("path", record.Path))
		}
		if seen[record.Path] {
			return domain.Error(domain.ErrValidation, "deletions file path is duplicated", slog.String("path", record.Path))
		}
		seen[record.Path] = true
		records[i].At = record.At.UTC()
	}
	return nil
}

func Parse(data []byte) (File, error) {
	if len(data) > MaxSize {
		return File{}, domain.Error(domain.ErrValidation, "deletions file is too large", slog.Int("size", len(data)))
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return File{Version: FormatVersion, Deleted: []Record{}}, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var f File
	if err := decoder.Decode(&f); err != nil {
		return File{}, domain.Error(domain.ErrValidation, "deletions file is not valid json", slog.String("cause", err.Error()))
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return File{}, domain.Error(domain.ErrValidation, "deletions file has trailing data")
	}
	if f.Version != FormatVersion {
		return File{}, domain.Error(domain.ErrValidation, "unsupported deletions file version", slog.Int("version", f.Version))
	}
	if f.Deleted == nil {
		f.Deleted = []Record{}
	}
	if err := validateRecords(f.Deleted); err != nil {
		return File{}, err
	}
	return f, nil
}

func (f File) Marshal() ([]byte, error) {
	records := slices.Clone(f.Deleted)
	if records == nil {
		records = []Record{}
	}
	for i := range records {
		records[i].At = records[i].At.UTC()
	}
	slices.SortFunc(records, func(a, b Record) int { return strings.Compare(a.Path, b.Path) })
	out, err := json.MarshalIndent(File{Version: f.Version, Deleted: records}, "", "  ")
	if err != nil {
		return nil, domain.Error(domain.ErrInternal, "encode deletions file failed", slog.String("cause", err.Error()))
	}
	return append(out, '\n'), nil
}

func (f File) Add(paths []string, at time.Time) File {
	records := slices.Clone(f.Deleted)
	if records == nil {
		records = []Record{}
	}
	for _, path := range paths {
		index := slices.IndexFunc(records, func(r Record) bool { return r.Path == path })
		if index >= 0 {
			records[index].At = at
			continue
		}
		records = append(records, Record{Path: path, At: at})
	}
	return File{Version: f.Version, Deleted: records}
}

func (f File) Without(paths []string) File {
	records := []Record{}
	for _, record := range f.Deleted {
		if !slices.Contains(paths, record.Path) {
			records = append(records, record)
		}
	}
	return File{Version: f.Version, Deleted: records}
}

func (f File) Prune(before time.Time) File {
	records := []Record{}
	for _, record := range f.Deleted {
		if !record.At.Before(before) {
			records = append(records, record)
		}
	}
	return File{Version: f.Version, Deleted: records}
}

func Added(base, head File) []Record {
	known := make(map[string]time.Time, len(base.Deleted))
	for _, record := range base.Deleted {
		known[record.Path] = record.At
	}
	added := []Record{}
	for _, record := range head.Deleted {
		at, ok := known[record.Path]
		if !ok || !at.Equal(record.At) {
			added = append(added, record)
		}
	}
	slices.SortFunc(added, func(a, b Record) int { return strings.Compare(a.Path, b.Path) })
	return added
}
