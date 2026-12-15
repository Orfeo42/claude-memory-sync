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
	Path      string
	Timestamp int64
	ClientID  string
	Head      string
}

func ApplyLists(ctx context.Context, reposDir, workDir string, rules synclist.Rules, scan ScanResult, now time.Time) (ListsResult, error) {
	result := ListsResult{Removed: []string{}, Restored: []string{}, Waiting: []string{}}

	previous, hadFile, err := readPreviousLists(workDir)
	if err != nil {
		return ListsResult{}, err
	}
	if hadFile && slices.Equal(previous.Include, rules.Include) && slices.Equal(previous.Exclude, rules.Exclude) {
		return result, nil
	}

	toRemove, err := listsToRemove(workDir, rules)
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
	if err := applyListsChange(ctx, reposDir, workDir, rules, previous, hadFile, scan, &result); err != nil {
		return ListsResult{}, err
	}
	result.Changed = true
	return result, nil
}

func applyListsChange(ctx context.Context, reposDir, workDir string, rules, previous synclist.Rules, hadFile bool, scan ScanResult, result *ListsResult) error {
	for _, path := range result.Removed {
		if err := removeManagedFile(workDir, path); err != nil {
			return err
		}
	}

	if hadFile {
		restored, err := restoreManaged(ctx, reposDir, workDir, rules, previous, scan)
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

func listsToRemove(workDir string, rules synclist.Rules) ([]string, error) {
	paths := []string{}
	for _, area := range ConfigAreas() {
		found, err := listAreaToRemove(workDir, area, rules)
		if err != nil {
			return nil, err
		}
		paths = append(paths, found...)
	}
	slices.Sort(paths)
	return paths, nil
}

func listAreaToRemove(workDir, area string, rules synclist.Rules) ([]string, error) {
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
		path := filepath.ToSlash(rel)
		if !rules.Match(path) {
			paths = append(paths, path)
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
	area, _ := configArea(path)
	root := filepath.Join(workDir, area)
	dir := filepath.Dir(full)
	for dir != root && os.Remove(dir) == nil {
		dir = filepath.Dir(dir)
	}
	return nil
}

func restoreManaged(ctx context.Context, reposDir, workDir string, rules, previous synclist.Rules, scan ScanResult) ([]string, error) {
	winners := map[string]restoreCandidate{}
	for _, client := range scan.Clients {
		if err := collectRestorable(ctx, reposDir, workDir, rules, previous, client, winners); err != nil {
			return nil, err
		}
	}

	restored := []string{}
	for path, winner := range winners {
		written, err := writeRestored(ctx, reposDir, workDir, winner)
		if err != nil {
			return nil, err
		}
		if written {
			restored = append(restored, path)
		}
	}
	slices.Sort(restored)
	return restored, nil
}

func collectRestorable(ctx context.Context, reposDir, workDir string, rules, previous synclist.Rules, client ClientScan, winners map[string]restoreCandidate) error {
	repoDir := filepath.Join(reposDir, "clients", client.ID+".git")
	args := append([]string{"ls-tree", "-r", "-z", "--name-only", client.Head, "--"}, ConfigAreas()...)
	out, err := gitutil.RunInput(ctx, repoDir, nil, args...)
	if err != nil {
		return domain.Error(err, "git ls-tree failed")
	}
	for name := range strings.SplitSeq(string(out), "\x00") {
		if name == "" || !rules.Match(name) || previous.Match(name) || fileExists(filepath.Join(workDir, filepath.FromSlash(name))) {
			continue
		}
		ts, err := gitCommitTimestamp(ctx, repoDir, client.Head, name)
		if err != nil {
			return err
		}
		if current, exists := winners[name]; exists && ts <= current.Timestamp {
			continue
		}
		winners[name] = restoreCandidate{Path: name, Timestamp: ts, ClientID: client.ID, Head: client.Head}
	}
	return nil
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func writeRestored(ctx context.Context, reposDir, workDir string, winner restoreCandidate) (bool, error) {
	repoDir := filepath.Join(reposDir, "clients", winner.ClientID+".git")
	content, err := gitutil.RunInput(ctx, repoDir, nil, "show", winner.Head+":"+winner.Path)
	if err != nil {
		return false, domain.Error(err, "git show config content failed")
	}
	if githook.ContainsSecret(content) {
		return false, nil
	}
	dest := filepath.Join(workDir, filepath.FromSlash(winner.Path))
	if err := os.MkdirAll(filepath.Dir(dest), 0o750); err != nil {
		return false, domain.Error(err, "create config directory failed")
	}
	if err := os.WriteFile(dest, content, 0o600); err != nil {
		return false, domain.Error(err, "write config file failed")
	}
	return true, nil
}
