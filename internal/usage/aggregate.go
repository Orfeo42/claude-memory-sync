package usage

import (
	"context"
	"log/slog"
	"path/filepath"
	"strings"
	"time"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitutil"
	"claude-memory-sync/internal/machinestore"
	"claude-memory-sync/internal/synclist"
)

const mainBlob = "refs/heads/main:" + FileName

type Totals struct {
	Since    string
	Paths    map[string]PathUsage
	Projects map[string]Tokens
}

func (t *Totals) Covers(now time.Time, windowDays int) bool {
	return t.Since != "" && t.Since <= now.UTC().AddDate(0, 0, -windowDays).Format(DayLayout)
}

type PathUsage struct {
	Uses     int
	LastUsed string
}

type Source struct {
	ReposDir  string
	Converter machinestore.Converter
}

func (s Source) Load(ctx context.Context, now time.Time, windowDays int) (Totals, error) {
	return Load(ctx, s.ReposDir, s.Converter, now, windowDays)
}

func Load(ctx context.Context, reposDir string, converter machinestore.Converter, now time.Time, windowDays int) (Totals, error) {
	dirs, err := gitutil.ClientRepoDirs(reposDir)
	if err != nil {
		return Totals{}, err
	}

	cutoff := now.UTC().AddDate(0, 0, -windowDays).Format(DayLayout)
	totals := Totals{Paths: map[string]PathUsage{}, Projects: map[string]Tokens{}}
	client := synclist.DefaultClient()
	for _, dir := range dirs {
		repoDir := filepath.Join(reposDir, "clients", dir)
		file, found, err := readClientFile(ctx, repoDir)
		if err != nil {
			return Totals{}, domain.WrapError(err, slog.String("client", strings.TrimSuffix(dir, ".git")))
		}
		if !found {
			continue
		}
		totals.add(file, converter, client, cutoff)
	}

	return totals, nil
}

func readClientFile(ctx context.Context, repoDir string) (File, bool, error) {
	blob, _ := gitutil.RunOutput(ctx, repoDir, "rev-parse", "--verify", "--quiet", mainBlob)
	if blob == "" {
		return File{}, false, nil
	}

	content, err := gitutil.RunOutput(ctx, repoDir, "cat-file", "blob", blob)
	if err != nil {
		return File{}, false, domain.Error(err, "read client usage file failed")
	}

	file, err := Parse([]byte(content))
	if err != nil {
		domain.LogWarn(ctx, "client usage file skipped", err, slog.String("repo", filepath.Base(repoDir)))
		return File{}, false, nil
	}

	return file, true, nil
}

func (t *Totals) add(file File, converter machinestore.Converter, client synclist.Client, cutoff string) {
	if file.Since > t.Since {
		t.Since = file.Since
	}

	for machinePath, days := range file.Counts {
		path, ok := converter.MachinePathToStorePath(client, machinePath)
		if !ok {
			continue
		}
		current := t.Paths[path]
		for day, count := range days {
			if day > current.LastUsed {
				current.LastUsed = day
			}
			if day > cutoff {
				current.Uses += count
			}
		}
		t.Paths[path] = current
	}
	t.addTokens(file.Tokens, cutoff)
}

func (t *Totals) addTokens(tokens map[string]map[string]Tokens, cutoff string) {
	for project, days := range tokens {
		for day, dayTokens := range days {
			if day > cutoff {
				t.Projects[project] = t.Projects[project].Add(dayTokens)
			}
		}
	}
}
