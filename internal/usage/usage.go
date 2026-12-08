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

type Tokens struct {
	Sessions     int `json:"sessions"`
	Requests     int `json:"requests"`
	Input        int `json:"input"`
	CacheWrite   int `json:"cache_write"`
	CacheRead    int `json:"cache_read"`
	Output       int `json:"output"`
	StartContext int `json:"start_context"`
}

func (t Tokens) Add(other Tokens) Tokens {
	return Tokens{
		Sessions:     t.Sessions + other.Sessions,
		Requests:     t.Requests + other.Requests,
		Input:        t.Input + other.Input,
		CacheWrite:   t.CacheWrite + other.CacheWrite,
		CacheRead:    t.CacheRead + other.CacheRead,
		Output:       t.Output + other.Output,
		StartContext: t.StartContext + other.StartContext,
	}
}

func (t Tokens) invalid() bool {
	negative := t.Sessions < 0 || t.Input < 0 || t.CacheWrite < 0 || t.CacheRead < 0 || t.Output < 0 || t.StartContext < 0
	return negative || t.Requests <= 0
}

type File struct {
	Version int                          `json:"version"`
	Since   string                       `json:"since"`
	Counts  map[string]map[string]int    `json:"counts"`
	Tokens  map[string]map[string]Tokens `json:"tokens,omitempty"`
}

var pathPattern = regexp.MustCompile(`^(global/skills/[^/]+/SKILL\.md|projects/[^/]+/memory/[^/]+\.md)$`)

var projectPattern = regexp.MustCompile(`^[^/\s\p{Cc}]{1,200}$`)

func ValidPath(path string) bool {
	return pathPattern.MatchString(path)
}

func ValidProject(key string) bool {
	return projectPattern.MatchString(key)
}

func validateCounts(counts map[string]map[string]int) error {
	for path, days := range counts {
		if !ValidPath(path) {
			return domain.Error(domain.ErrValidation, "usage file path is not allowed", slog.String("path", path))
		}
		for day, count := range days {
			if _, err := time.Parse(DayLayout, day); err != nil || count <= 0 {
				return domain.Error(domain.ErrValidation, "usage file entry is invalid", slog.String("path", path), slog.String("day", day))
			}
		}
	}
	return nil
}

func validateTokens(tokens map[string]map[string]Tokens) error {
	for project, days := range tokens {
		if !ValidProject(project) {
			return domain.Error(domain.ErrValidation, "usage file project is not allowed", slog.String("project", project))
		}
		for day, t := range days {
			_, err := time.Parse(DayLayout, day)
			if err != nil || t.invalid() {
				return domain.Error(domain.ErrValidation, "usage file tokens entry is invalid", slog.String("project", project), slog.String("day", day))
			}
		}
	}
	return nil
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
	if err := validateCounts(f.Counts); err != nil {
		return File{}, err
	}
	if err := validateTokens(f.Tokens); err != nil {
		return File{}, err
	}
	if f.Counts == nil {
		f.Counts = map[string]map[string]int{}
	}
	return f, nil
}
