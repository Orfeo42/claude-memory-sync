package intake

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"strconv"
	"strings"

	"claude-memory-sync/internal/deletions"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitutil"
	"claude-memory-sync/internal/synclist"
)

const emptyTreeSHA = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"

const (
	memoryIndexFile = "MEMORY.md"
	deletedStatus   = "D"
)

func ConfigAreas() []string {
	return []string{"global", "roots"}
}

type intakeError string

func (e intakeError) Error() string { return string(e) }

const errClientHeadMissing intakeError = "client head missing"

type ConfigCandidate struct {
	Path      string `json:"path"`
	Timestamp int64  `json:"timestamp"`
	Deleted   bool   `json:"deleted"`
}

type MemoryCandidate struct {
	Project string `json:"project"`
	Path    string `json:"path"`
}

type ClientScan struct {
	ID     string            `json:"id"`
	Head   string            `json:"head"`
	Marker string            `json:"marker"`
	Config []ConfigCandidate `json:"config"`
	Memory []MemoryCandidate `json:"memory"`

	Lists     bool  `json:"lists"`
	HeadTime  int64 `json:"head_time"`
	Unmanaged int   `json:"unmanaged"`
}

type ScanResult struct {
	Clients []ClientScan `json:"clients"`
}

type diffLine struct {
	Status string
	Path   string
	Valid  bool
}

type memoryPathInfo struct {
	Project  string
	Basename string
	Matched  bool
}

type diffScan struct {
	Config    []ConfigCandidate
	Memory    []MemoryCandidate
	Unmanaged int
}

func Scan(ctx context.Context, reposDir string, rules synclist.Rules) (ScanResult, error) {
	dirs, err := gitutil.ClientRepoDirs(reposDir)
	if err != nil {
		return ScanResult{}, err
	}

	clients := make([]ClientScan, 0, len(dirs))
	for _, dir := range dirs {
		client, err := scanClientRepo(ctx, reposDir, dir, rules)
		if errors.Is(err, errClientHeadMissing) {
			continue
		}
		if err != nil {
			return ScanResult{}, err
		}
		clients = append(clients, *client)
	}

	return ScanResult{Clients: clients}, nil
}

func scanClientRepo(ctx context.Context, reposDir, dirName string, rules synclist.Rules) (*ClientScan, error) {
	repoDir := filepath.Join(reposDir, "clients", dirName)
	id := strings.TrimSuffix(dirName, ".git")

	head, _ := gitRevParse(ctx, repoDir, "refs/heads/main")
	if head == "" {
		return nil, errClientHeadMissing
	}

	marker, _ := gitRevParse(ctx, repoDir, "refs/intake/last-processed")

	headTime, err := gitCommitTimestamp(ctx, repoDir, head, "")
	if err != nil {
		return nil, err
	}

	var lists *synclist.Client
	if content, err := gitutil.RunInput(ctx, repoDir, nil, "show", head+":"+synclist.FileName); err == nil {
		if parsed, err := synclist.ParseClient(content); err == nil {
			lists = &parsed
		}
	}

	client := ClientScan{
		ID:       id,
		Head:     head,
		Marker:   marker,
		Config:   make([]ConfigCandidate, 0),
		Memory:   make([]MemoryCandidate, 0),
		Lists:    lists != nil,
		HeadTime: headTime,
	}

	if marker != "" && marker == head {
		return &client, nil
	}

	base := marker
	if base == "" {
		base = emptyTreeSHA
	}

	diff, err := computeDiffCandidates(ctx, repoDir, base, head, rules)
	if err != nil {
		return nil, err
	}

	removed, unmanaged, err := recordedDeletions(ctx, repoDir, marker, head, rules)
	if err != nil {
		return nil, err
	}

	diff.Config = append(diff.Config, removed...)
	diff.Unmanaged += unmanaged

	client.Config = diff.Config
	client.Memory = diff.Memory
	client.Unmanaged = diff.Unmanaged
	return &client, nil
}

func gitRevParse(ctx context.Context, repoDir, ref string) (string, error) {
	return gitutil.RunOutput(ctx, repoDir, "rev-parse", "--verify", "--quiet", ref)
}

func computeDiffCandidates(ctx context.Context, repoDir, base, head string, rules synclist.Rules) (diffScan, error) {
	out, err := gitutil.RunOutput(ctx, repoDir, "diff", "--name-status", "--no-renames", base, head)
	if err != nil {
		return diffScan{}, domain.Error(err, "git diff failed")
	}

	result := diffScan{Config: make([]ConfigCandidate, 0), Memory: make([]MemoryCandidate, 0)}

	for _, raw := range strings.Split(out, "\n") {
		if raw == "" {
			continue
		}

		line := parseDiffStatusLine(raw)
		if !line.Valid {
			continue
		}

		if err := classifyDiffLine(ctx, repoDir, head, line, rules, &result); err != nil {
			return diffScan{}, err
		}
	}

	return result, nil
}

func classifyDiffLine(ctx context.Context, repoDir, head string, line diffLine, rules synclist.Rules, result *diffScan) error {
	if strings.HasPrefix(line.Status, deletedStatus) {
		return nil
	}

	if isConfigPath(line.Path) {
		if !rules.Match(line.Path) {
			result.Unmanaged++
			return nil
		}
		ts, err := gitCommitTimestamp(ctx, repoDir, head, line.Path)
		if err != nil {
			return err
		}
		result.Config = append(result.Config, ConfigCandidate{Path: line.Path, Timestamp: ts})
		return nil
	}

	info := parseMemoryPath(line.Path)
	if info.Matched {
		if !rules.Match(line.Path) {
			result.Unmanaged++
			return nil
		}
		result.Memory = append(result.Memory, MemoryCandidate{Project: info.Project, Path: line.Path})
	}
	return nil
}

func recordedDeletions(ctx context.Context, repoDir, marker, head string, rules synclist.Rules) ([]ConfigCandidate, int, error) {
	baseFile, err := readDeletionsFile(ctx, repoDir, marker)
	if err != nil {
		return nil, 0, err
	}
	headFile, err := readDeletionsFile(ctx, repoDir, head)
	if err != nil {
		return nil, 0, err
	}

	candidates := make([]ConfigCandidate, 0)
	unmanaged := 0
	for _, record := range deletions.Added(baseFile, headFile) {
		if !isConfigPath(record.Path) {
			continue
		}
		if !rules.Match(record.Path) {
			unmanaged++
			continue
		}
		listing, err := gitutil.RunOutput(ctx, repoDir, "ls-tree", head, "--", record.Path)
		if err != nil {
			return nil, 0, domain.Error(err, "git ls-tree failed", slog.String("path", record.Path))
		}
		if listing != "" {
			continue
		}
		candidates = append(candidates, ConfigCandidate{Path: record.Path, Timestamp: record.At.Unix(), Deleted: true})
	}
	return candidates, unmanaged, nil
}

func readDeletionsFile(ctx context.Context, repoDir, commit string) (deletions.File, error) {
	if commit == "" {
		return deletions.File{}, nil
	}
	listing, err := gitutil.RunOutput(ctx, repoDir, "ls-tree", commit, "--", deletions.FileName)
	if err != nil {
		return deletions.File{}, domain.Error(err, "git ls-tree failed", slog.String("path", deletions.FileName))
	}
	if listing == "" {
		return deletions.File{}, nil
	}
	content, err := gitutil.RunInput(ctx, repoDir, nil, "show", commit+":"+deletions.FileName)
	if err != nil {
		return deletions.File{}, domain.Error(err, "git show failed", slog.String("path", deletions.FileName))
	}
	file, err := deletions.Parse(content)
	if err != nil {
		return deletions.File{}, domain.WrapError(err, slog.String("path", deletions.FileName), slog.String("commit", commit))
	}
	return file, nil
}

func parseDiffStatusLine(line string) diffLine {
	fields := strings.Split(line, "\t")
	if len(fields) < 2 {
		return diffLine{}
	}
	return diffLine{Status: fields[0], Path: fields[1], Valid: true}
}

func configArea(path string) (string, bool) {
	for _, area := range ConfigAreas() {
		if strings.HasPrefix(path, area+"/") {
			return area, true
		}
	}
	return "", false
}

func isConfigPath(path string) bool {
	_, ok := configArea(path)
	return ok
}

func parseMemoryPath(path string) memoryPathInfo {
	segments := strings.Split(path, "/")
	if len(segments) != 4 || segments[0] != "projects" || segments[2] != "memory" {
		return memoryPathInfo{}
	}
	if !strings.HasSuffix(segments[3], ".md") || segments[3] == memoryIndexFile {
		return memoryPathInfo{}
	}
	return memoryPathInfo{Project: segments[1], Basename: segments[3], Matched: true}
}

func gitCommitTimestamp(ctx context.Context, repoDir, head, path string) (int64, error) {
	args := []string{"log", "-1", "--format=%ct", head}
	if path != "" {
		args = append(args, "--", path)
	}
	out, err := gitutil.RunOutput(ctx, repoDir, args...)
	if err != nil {
		return 0, domain.Error(err, "git log timestamp failed")
	}
	if out == "" {
		return 0, nil
	}

	ts, err := strconv.ParseInt(out, 10, 64)
	if err != nil {
		return 0, domain.Error(err, "parse commit timestamp failed")
	}
	return ts, nil
}
