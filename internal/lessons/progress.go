package lessons

import (
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"time"

	"claude-memory-sync/internal/atomicfile"
	"claude-memory-sync/internal/domain"
)

const progressVersion = 1

type Progress struct {
	File string
}

type progressState struct {
	Version int                  `json:"version"`
	Read    map[string]time.Time `json:"read"`
}

func (p Progress) Load() (map[string]time.Time, error) {
	data, err := os.ReadFile(p.File)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]time.Time{}, nil
	}
	if err != nil {
		return nil, domain.Error(err, "read lesson progress failed", slog.String("path", p.File))
	}
	var state progressState
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, domain.Error(err, "decode lesson progress failed", slog.String("path", p.File))
	}
	if state.Version != progressVersion {
		return nil, domain.Error(domain.ErrInternal, "lesson progress version is not supported",
			slog.String("path", p.File), slog.Int("version", state.Version))
	}
	if state.Read == nil {
		return map[string]time.Time{}, nil
	}
	return state.Read, nil
}

func (p Progress) Advance(read map[string]time.Time) error {
	if len(read) == 0 {
		return nil
	}
	stored, err := p.Load()
	if err != nil {
		return domain.WrapError(err)
	}
	for id, at := range read {
		if at.After(stored[id]) {
			stored[id] = at
		}
	}
	data, err := json.Marshal(progressState{Version: progressVersion, Read: stored})
	if err != nil {
		return domain.Error(err, "encode lesson progress failed", slog.String("path", p.File))
	}
	return domain.WrapError(atomicfile.Write(p.File, data))
}
