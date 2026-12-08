package usagescan

import (
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/usage"
)

const StateVersion = 1

type FileState struct {
	Size        int64  `json:"size"`
	Offset      int64  `json:"offset"`
	TokenOffset int64  `json:"token_offset,omitempty"`
	LastMessage string `json:"last_message,omitempty"`
	Started     bool   `json:"started,omitempty"`
}

type State struct {
	Version int                                `json:"version"`
	Since   string                             `json:"since"`
	Files   map[string]FileState               `json:"files"`
	Counts  map[string]map[string]int          `json:"counts"`
	Recent  []string                           `json:"recent"`
	Tokens  map[string]map[string]usage.Tokens `json:"tokens,omitempty"`
}

func LoadState(path string) (State, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return State{}, nil
	}
	if err != nil {
		return State{}, domain.Error(err, "read usage scan state", slog.String("path", path))
	}

	var state State
	err = json.Unmarshal(data, &state)
	if err == nil && state.Version == StateVersion {
		return state, nil
	}
	return State{}, nil
}

func SaveState(path string, state State) error {
	state.Version = StateVersion
	data, err := json.Marshal(state)
	if err != nil {
		return domain.Error(err, "encode usage scan state")
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return domain.Error(err, "create usage scan state dir", slog.String("dir", dir))
	}
	tmp, err := os.CreateTemp(dir, ".usage-scan-*.tmp")
	if err != nil {
		return domain.Error(err, "create usage scan state temp file", slog.String("dir", dir))
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())
		return domain.Error(err, "write usage scan state temp file", slog.String("file", tmp.Name()))
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmp.Name())
		return domain.Error(err, "close usage scan state temp file", slog.String("file", tmp.Name()))
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		_ = os.Remove(tmp.Name())
		return domain.Error(err, "replace usage scan state", slog.String("path", path))
	}
	return nil
}
