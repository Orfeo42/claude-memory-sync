package dream

import (
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"slices"

	"claude-memory-sync/internal/atomicfile"
	"claude-memory-sync/internal/domain"
)

const (
	RulesRetryFile = "rules-retry.json"

	rulesRetrySuffix = atomicfile.TempSuffix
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

	return atomicfile.Write(path, data)
}
