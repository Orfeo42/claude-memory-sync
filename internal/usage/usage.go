package usage

import (
	"encoding/json"
	"log/slog"
	"regexp"
	"time"

	"claude-memory-sync/internal/domain"
)

const (
	FileName      = "usage.json"
	FormatVersion = 1
	DayLayout     = "2006-01-02"
	RetentionDays = 180
)

type File struct {
	Version int                       `json:"version"`
	Since   string                    `json:"since"`
	Counts  map[string]map[string]int `json:"counts"`
}

var pathPattern = regexp.MustCompile(`^(global/skills/[^/]+/SKILL\.md|projects/[^/]+/memory/[^/]+\.md)$`)

func ValidPath(path string) bool {
	return pathPattern.MatchString(path)
}

func (f File) Marshal() ([]byte, error) {
	if f.Counts == nil {
		f.Counts = map[string]map[string]int{}
	}
	out, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return nil, domain.Error(err, "encode usage file failed")
	}
	return append(out, '\n'), nil
}

func Parse(data []byte) (File, error) {
	var f File
	if err := json.Unmarshal(data, &f); err != nil {
		return File{}, domain.Error(domain.ErrValidation, "usage file is not valid json")
	}
	if f.Version != FormatVersion {
		return File{}, domain.Error(domain.ErrValidation, "unsupported usage file version", slog.Int("version", f.Version))
	}
	if _, err := time.Parse(DayLayout, f.Since); err != nil {
		return File{}, domain.Error(domain.ErrValidation, "usage file since is not a day", slog.String("since", f.Since))
	}
	for path, days := range f.Counts {
		if !ValidPath(path) {
			return File{}, domain.Error(domain.ErrValidation, "usage file path is not allowed", slog.String("path", path))
		}
		for day, count := range days {
			if _, err := time.Parse(DayLayout, day); err != nil || count <= 0 {
				return File{}, domain.Error(domain.ErrValidation, "usage file entry is invalid", slog.String("path", path), slog.String("day", day))
			}
		}
	}
	if f.Counts == nil {
		f.Counts = map[string]map[string]int{}
	}
	return f, nil
}
