package intake

import (
	"context"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/githook"
	"claude-memory-sync/internal/gitutil"
	"claude-memory-sync/internal/hiddentext"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/machinestore"
	"claude-memory-sync/internal/synclist"
)

const listsGateWindow = 30 * 24 * time.Hour

type ListsResult struct {
	Changed  bool     `json:"changed"`
	Removed  []string `json:"removed"`
	Restored []string `json:"restored"`
	Waiting  []string `json:"waiting"`
}

type restoreCandidate struct {
	MachinePath string
	StorePath   string
	Timestamp   int64
	Client      ClientScan
}

func ApplyLists(ctx context.Context, reposDir, workDir string, rules synclist.Rules, scan ScanResult, now time.Time, converter machinestore.Converter) (ListsResult, error) {
	result := ListsResult{Removed: []string{}, Restored: []string{}, Waiting: []string{}}

	previous, hadFile, err := readPreviousLists(workDir)
	if err != nil {
		return ListsResult{}, err
	}
	if hadFile && slices.Equal(previous.Include, rules.Include) && slices.Equal(previous.Exclude, rules.Exclude) {
		return result, nil
	}

	toRemove, err := listsToRemove(workDir, rules, converter)
	if err != nil {
		return ListsResult{}, err
	}

	if len(toRemove) > 0 {
		result.Waiting = waitingClients(scan, now)
		if len(result.Waiting) > 0 {
			return result, nil
		}
	}

	result.Removed = toRemove
	if err := applyListsChange(ctx, reposDir, workDir, rules, previous, hadFile, scan, converter, &result); err != nil {
		return ListsResult{}, err
	}
	result.Changed = true
	return result, nil
}

func applyListsChange(ctx context.Context, reposDir, workDir string, rules, previous synclist.Rules, hadFile bool, scan ScanResult, converter machinestore.Converter, result *ListsResult) error {
	for _, path := range result.Removed {
		if err := removeManagedFile(workDir, path); err != nil {
			return err
		}
	}

	if hadFile {
		restored, err := restoreManaged(ctx, reposDir, workDir, rules, previous, scan, converter)
		if err != nil {
			return err
		}
		result.Restored = restored
	}

	out, err := synclist.MarshalServer(rules)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(workDir, synclist.FileName), out, 0o600); err != nil {
		return domain.Error(err, "write canonical sync list failed")
	}
	return nil
}

func readPreviousLists(workDir string) (synclist.Rules, bool, error) {
	data, err := os.ReadFile(filepath.Join(workDir, synclist.FileName))
	if os.IsNotExist(err) {
		return synclist.Rules{}, false, nil
	}
	if err != nil {
		return synclist.Rules{}, false, domain.Error(err, "read canonical sync list failed")
	}
	previous, err := synclist.ParseServer(data)
	if err != nil {
		return synclist.Rules{}, false, err
	}
	return previous, true, nil
}

func waitingClients(scan ScanResult, now time.Time) []string {
	waiting := []string{}
	for _, client := range scan.Clients {
		if !client.Lists && now.Sub(time.Unix(client.HeadTime, 0)) <= listsGateWindow {
			waiting = append(waiting, client.ID)
		}
	}
	slices.Sort(waiting)
	return waiting
}

func listsToRemove(workDir string, rules synclist.Rules, converter machinestore.Converter) ([]string, error) {
	paths := []string{}
	for _, area := range layout.ConfigAreas() {
		found, err := listAreaToRemove(workDir, area, rules, converter)
		if err != nil {
			return nil, err
		}
		paths = append(paths, found...)
	}
	slices.Sort(paths)
	return paths, nil
}

func listAreaToRemove(workDir, area string, rules synclist.Rules, converter machinestore.Converter) ([]string, error) {
	root := filepath.Join(workDir, area)
	paths := []string{}
	if _, err := os.Stat(root); os.IsNotExist(err) {
		return paths, nil
	}
	err := filepath.WalkDir(root, func(full string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(workDir, full)
		if err != nil {
			return err
		}
		storePath := filepath.ToSlash(rel)
		machinePath, translated := converter.StorePathToMachinePath(storePath)
		if translated && !rules.Match(machinePath) {
			paths = append(paths, storePath)
		}
		return nil
	})
	if err != nil {
		return nil, domain.Error(err, "walk canonical config directory failed", slog.String("area", area))
	}
	return paths, nil
}

func removeManagedFile(workDir, path string) error {
	full := filepath.Join(workDir, filepath.FromSlash(path))
	if err := os.Remove(full); err != nil {
		return domain.Error(err, "remove unmanaged file failed")
	}
	area, _ := layout.ConfigArea(path)
	root := filepath.Join(workDir, area)
	dir := filepath.Dir(full)
	for dir != root && os.Remove(dir) == nil {
		dir = filepath.Dir(dir)
	}
	return nil
}

func restoreManaged(ctx context.Context, reposDir, workDir string, rules, previous synclist.Rules, scan ScanResult, converter machinestore.Converter) ([]string, error) {
	winners := map[string]restoreCandidate{}
	for _, client := range scan.Clients {
		if err := collectRestorable(ctx, reposDir, workDir, rules, previous, client, converter, winners); err != nil {
			return nil, err
		}
	}

	restored := []string{}
	for storePath, winner := range winners {
		written, err := writeRestored(ctx, reposDir, workDir, winner, converter)
		if err != nil {
			return nil, err
		}
		if written {
			restored = append(restored, storePath)
		}
	}
	slices.Sort(restored)
	return restored, nil
}

func collectRestorable(ctx context.Context, reposDir, workDir string, rules, previous synclist.Rules, client ClientScan, converter machinestore.Converter, winners map[string]restoreCandidate) error {
	repoDir := filepath.Join(reposDir, "clients", client.ID+".git")
	args := append([]string{"ls-tree", "-r", "-z", "--name-only", client.Head, "--"}, MachineConfigAreas()...)
	out, err := gitutil.RunInput(ctx, repoDir, nil, args...)
	if err != nil {
		return domain.Error(err, "git ls-tree failed")
	}
	for name := range strings.SplitSeq(string(out), "\x00") {
		storePath, restorable := restorableStorePath(workDir, rules, previous, client, converter, name)
		if !restorable {
			continue
		}
		ts, err := gitCommitTimestamp(ctx, repoDir, client.Head, name)
		if err != nil {
			return err
		}
		if current, exists := winners[storePath]; exists && ts <= current.Timestamp {
			continue
		}
		winners[storePath] = restoreCandidate{MachinePath: name, StorePath: storePath, Timestamp: ts, Client: client}
	}
	return nil
}

func restorableStorePath(workDir string, rules, previous synclist.Rules, client ClientScan, converter machinestore.Converter, machinePath string) (string, bool) {
	if machinePath == "" || !rules.Match(machinePath) || previous.Match(machinePath) {
		return "", false
	}
	storePath, translated := converter.MachinePathToStorePath(client.Client, machinePath)
	if !translated || fileExists(filepath.Join(workDir, filepath.FromSlash(storePath))) {
		return "", false
	}
	return storePath, true
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func writeRestored(ctx context.Context, reposDir, workDir string, winner restoreCandidate, converter machinestore.Converter) (bool, error) {
	raw, err := showClientFile(ctx, reposDir, winner.Client.ID, winner.Client.Head, winner.MachinePath)
	if err != nil {
		return false, err
	}
	raw = hiddentext.Clean(raw)
	if githook.ContainsSecret(raw) {
		return false, nil
	}
	entries, convertible := convertToStoreEntries(converter, winner.Client.Client, winner.MachinePath, raw)
	if !convertible {
		return false, nil
	}
	if err := writeStoreEntries(workDir, entries); err != nil {
		return false, err
	}
	return true, nil
}
