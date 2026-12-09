package dream

import (
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"

	"claude-memory-sync/internal/domain"
)

const (
	RulesRetryFile = "rules-retry.json"

	rulesRetryDirMode  = 0o750
	rulesRetryFileMode = 0o600
	rulesRetrySuffix   = ".tmp"
)

type rulesRetry struct {
	Topics []string `json:"topics"`
}

func LoadRulesRetry(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, domain.Error(err, "read rules retry file failed", slog.String("path", path))
	}

	var state rulesRetry
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, domain.Error(err, "decode rules retry file failed", slog.String("path", path))
	}
	return slices.Compact(slices.Sorted(slices.Values(state.Topics))), nil
}

func SaveRulesRetry(path string, topics []string) error {
	state := rulesRetry{Topics: slices.Compact(slices.Sorted(slices.Values(topics)))}
	if state.Topics == nil {
		state.Topics = []string{}
	}
	data, err := json.Marshal(state)
	if err != nil {
		return domain.Error(err, "encode rules retry file failed")
	}

	return writeAtomic(path, data)
}

func writeAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), rulesRetryDirMode); err != nil {
		return domain.Error(err, "create state directory failed", slog.String("path", path))
	}
	tmp := path + rulesRetrySuffix
	if err := os.WriteFile(tmp, data, rulesRetryFileMode); err != nil {
		return domain.Error(err, "write state file failed", slog.String("path", tmp))
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return domain.Error(err, "replace state file failed", slog.String("path", path))
	}
	return nil
}
