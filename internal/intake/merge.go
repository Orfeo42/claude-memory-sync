package intake

import (
	"context"
	"os"
	"path/filepath"
	"sort"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/githook"
	"claude-memory-sync/internal/hiddentext"
	"claude-memory-sync/internal/machinestore"
	"claude-memory-sync/internal/synclist"
	"claude-memory-sync/internal/tooladapter"
)

const (
	skipReasonSecret        = "secret"
	skipReasonUnconvertible = "unconvertible"
)

type MergeSkip struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

type MergeResult struct {
	Changed []string    `json:"changed"`
	Skipped []MergeSkip `json:"skipped"`
}

type configWinner struct {
	MachinePath string
	StorePath   string
	Timestamp   int64
	Deleted     bool
	Client      ClientScan
}

type configApplyOutcome struct {
	Changed bool
	Skip    *MergeSkip
}

func MergeConfig(ctx context.Context, reposDir, workDir string, scan ScanResult, converter machinestore.Converter) (MergeResult, error) {
	winners := selectConfigWinners(scan)

	result := MergeResult{Changed: make([]string, 0), Skipped: make([]MergeSkip, 0)}

	for _, winner := range winners {
		outcome, err := applyConfigWinner(ctx, reposDir, workDir, winner, converter)
		if err != nil {
			return MergeResult{}, err
		}
		if outcome.Skip != nil {
			result.Skipped = append(result.Skipped, *outcome.Skip)
			continue
		}
		if outcome.Changed {
			result.Changed = append(result.Changed, winner.StorePath)
		}
	}

	return result, nil
}

func selectConfigWinners(scan ScanResult) []configWinner {
	winners := make(map[string]configWinner)

	for _, client := range scan.Clients {
		for _, cand := range client.Config {
			current, exists := winners[cand.StorePath]
			if exists && cand.Timestamp <= current.Timestamp {
				continue
			}
			winners[cand.StorePath] = configWinner{
				MachinePath: cand.Path,
				StorePath:   cand.StorePath,
				Timestamp:   cand.Timestamp,
				Deleted:     cand.Deleted,
				Client:      client,
			}
		}
	}

	paths := make([]string, 0, len(winners))
	for path := range winners {
		paths = append(paths, path)
	}
	sort.Strings(paths)

	result := make([]configWinner, 0, len(paths))
	for _, path := range paths {
		result = append(result, winners[path])
	}
	return result
}

func applyConfigWinner(ctx context.Context, reposDir, workDir string, winner configWinner, converter machinestore.Converter) (configApplyOutcome, error) {
	if winner.Deleted {
		return removeConfigPath(filepath.Join(workDir, filepath.FromSlash(winner.StorePath)))
	}

	raw, err := showClientFile(ctx, reposDir, winner.Client.ID, winner.Client.Head, winner.MachinePath)
	if err != nil {
		return configApplyOutcome{}, err
	}

	raw = hiddentext.Clean(raw)
	if githook.ContainsSecret(raw) {
		return configApplyOutcome{Skip: &MergeSkip{Path: winner.MachinePath, Reason: skipReasonSecret}}, nil
	}

	entries, convertible := convertToStoreEntries(converter, winner.Client.Client, winner.MachinePath, raw)
	if !convertible {
		return configApplyOutcome{Skip: &MergeSkip{Path: winner.MachinePath, Reason: skipReasonUnconvertible}}, nil
	}

	if err := writeStoreEntries(workDir, entries); err != nil {
		return configApplyOutcome{}, err
	}

	return configApplyOutcome{Changed: true}, nil
}

func convertToStoreEntries(converter machinestore.Converter, client synclist.Client, machinePath string, raw []byte) ([]tooladapter.Entry, bool) {
	entries, err := converter.MachineFileToStoreEntries(client, machinePath, raw)
	return entries, err == nil
}

func writeStoreEntries(workDir string, entries []tooladapter.Entry) error {
	for _, entry := range entries {
		dest := filepath.Join(workDir, filepath.FromSlash(entry.Path))
		if err := os.MkdirAll(filepath.Dir(dest), 0o750); err != nil {
			return domain.Error(err, "create config directory failed")
		}
		if err := os.WriteFile(dest, entry.Content, 0o600); err != nil {
			return domain.Error(err, "write config file failed")
		}
	}
	return nil
}

func removeConfigPath(dest string) (configApplyOutcome, error) {
	if _, err := os.Stat(dest); os.IsNotExist(err) {
		return configApplyOutcome{}, nil
	}
	if err := os.Remove(dest); err != nil {
		return configApplyOutcome{}, domain.Error(err, "remove config file failed")
	}
	return configApplyOutcome{Changed: true}, nil
}
