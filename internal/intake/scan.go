package intake

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"claude-memory-sync/internal/deletions"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitserver"
	"claude-memory-sync/internal/gitutil"
	"claude-memory-sync/internal/machinelayout"
	"claude-memory-sync/internal/machinestore"
	"claude-memory-sync/internal/synclist"
)

const emptyTreeSHA = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"

const (
	deletedStatus  = "D"
	modifiedStatus = "M"
	trailerPrefix  = "--format=%(trailers:key="
	trailerSuffix  = ",valueonly,unfold)"
)

func MachineConfigAreas() []string {
	return machinelayout.ConfigAreas()
}

type intakeError string

func (e intakeError) Error() string { return string(e) }

const errClientHeadMissing intakeError = "client head missing"

type ConfigCandidate struct {
	Path      string `json:"path"`
	StorePath string `json:"store_path"`
	Timestamp int64  `json:"timestamp"`
	Deleted   bool   `json:"deleted"`
}

type MemoryCandidate struct {
	Project   string `json:"project"`
	Path      string `json:"path"`
	StorePath string `json:"store_path"`
}

type ClientScan struct {
	ID     string            `json:"id"`
	Head   string            `json:"head"`
	Marker string            `json:"marker"`
	Client synclist.Client   `json:"client"`
	Config []ConfigCandidate `json:"config"`
	Memory []MemoryCandidate `json:"memory"`

	Redacted []string `json:"redacted"`
	Cleaned  []string `json:"cleaned"`

	Lists     bool  `json:"lists"`
	HeadTime  int64 `json:"head_time"`
	Unmanaged int   `json:"unmanaged"`

	HeldObject string `json:"held_object"`
}

type ScanResult struct {
	Clients []ClientScan `json:"clients"`
}

type diffLine struct {
	Status string
	Path   string
	Valid  bool
}

type scanTarget struct {
	RepoDir   string
	Head      string
	Client    synclist.Client
	Rules     synclist.Rules
	Converter machinestore.Converter
}

type diffScan struct {
	Config    []ConfigCandidate
	Memory    []MemoryCandidate
	Unmanaged int
}

func Scan(ctx context.Context, reposDir string, rules synclist.Rules, converter machinestore.Converter) (ScanResult, error) {
	dirs, err := gitutil.ClientRepoDirs(reposDir)
	if err != nil {
		return ScanResult{}, err
	}

	clients := make([]ClientScan, 0, len(dirs))
	for _, dir := range dirs {
		client, err := scanClientRepo(ctx, reposDir, dir, rules, converter)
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

func scanClientRepo(ctx context.Context, reposDir, dirName string, rules synclist.Rules, converter machinestore.Converter) (*ClientScan, error) {
	repoDir := filepath.Join(reposDir, "clients", dirName)
	id := strings.TrimSuffix(dirName, ".git")

	head, _ := gitRevParse(ctx, repoDir, "refs/heads/main")
	if head == "" {
		return nil, errClientHeadMissing
	}

	marker, _ := gitRevParse(ctx, repoDir, MarkerRef)

	headTime, err := gitCommitTimestamp(ctx, repoDir, head, "")
	if err != nil {
		return nil, err
	}

	effective, hasLists := ReadClientLists(ctx, repoDir, head)

	redacted, err := commitTrailers(ctx, repoDir, marker, head, gitserver.TrailerRedacted)
	if err != nil {
		return nil, err
	}
	cleaned, err := commitTrailers(ctx, repoDir, marker, head, gitserver.TrailerCleaned)
	if err != nil {
		return nil, err
	}

	client := ClientScan{
		ID:       id,
		Head:     head,
		Marker:   marker,
		Client:   effective,
		Config:   make([]ConfigCandidate, 0),
		Memory:   make([]MemoryCandidate, 0),
		Redacted: redacted,
		Cleaned:  cleaned,
		Lists:    hasLists,
		HeadTime: headTime,
	}

	target := scanTarget{RepoDir: repoDir, Head: head, Client: effective, Rules: rules, Converter: converter}
	found, err := changedCandidates(ctx, target, marker)
	if err != nil {
		return nil, err
	}

	heldObject, err := addHeldCandidates(ctx, target, &found)
	if err != nil {
		return nil, err
	}
	client.HeldObject = heldObject

	client.Config = found.Config
	client.Memory = found.Memory
	client.Unmanaged = found.Unmanaged
	return &client, nil
}

func changedCandidates(ctx context.Context, target scanTarget, marker string) (diffScan, error) {
	found := diffScan{Config: make([]ConfigCandidate, 0), Memory: make([]MemoryCandidate, 0)}
	if marker == target.Head {
		return found, nil
	}

	base := marker
	if base == "" {
		base = emptyTreeSHA
	}

	found, err := computeDiffCandidates(ctx, target, base)
	if err != nil {
		return diffScan{}, err
	}

	removed, unmanaged, err := recordedDeletions(ctx, target, marker)
	if err != nil {
		return diffScan{}, err
	}

	found.Config = append(found.Config, removed...)
	found.Unmanaged += unmanaged
	return found, nil
}

func addHeldCandidates(ctx context.Context, target scanTarget, found *diffScan) (string, error) {
	held, err := ReadHeld(ctx, target.RepoDir)
	if err != nil {
		return "", err
	}

	for _, file := range held.Files {
		if slices.ContainsFunc(found.Memory, func(cand MemoryCandidate) bool { return cand.Path == file.Path }) {
			continue
		}

		listing, err := gitutil.RunOutput(ctx, target.RepoDir, "ls-tree", target.Head, "--", file.Path)
		if err != nil {
			return "", domain.Error(err, "git ls-tree failed", slog.String("path", file.Path))
		}
		if listing == "" {
			continue
		}

		line := diffLine{Status: modifiedStatus, Path: file.Path, Valid: true}
		if err := classifyDiffLine(ctx, target, line, found); err != nil {
			return "", err
		}
	}
	return held.Object, nil
}

func commitTrailers(ctx context.Context, repoDir, marker, head, key string) ([]string, error) {
	values := make([]string, 0)
	if marker == head {
		return values, nil
	}

	rev := head
	if marker != "" {
		rev = marker + ".." + head
	}

	out, err := gitutil.RunOutput(ctx, repoDir, "log", trailerPrefix+key+trailerSuffix, rev)
	if err != nil {
		return nil, domain.Error(err, "git log trailers failed", slog.String("trailer", key))
	}

	for _, line := range strings.Split(out, "\n") {
		if value := strings.TrimSpace(line); value != "" {
			values = append(values, value)
		}
	}
	slices.Sort(values)
	return slices.Compact(values), nil
}

func ReadClientLists(ctx context.Context, repoDir, head string) (synclist.Client, bool) {
	content, err := gitutil.RunInput(ctx, repoDir, nil, "show", head+":"+synclist.FileName)
	if err != nil {
		return synclist.DefaultClient(), false
	}
	parsed, err := synclist.ParseClient(content)
	if err != nil {
		return synclist.DefaultClient(), false
	}
	return parsed, true
}

func gitRevParse(ctx context.Context, repoDir, ref string) (string, error) {
	return gitutil.RunOutput(ctx, repoDir, "rev-parse", "--verify", "--quiet", ref)
}

func computeDiffCandidates(ctx context.Context, target scanTarget, base string) (diffScan, error) {
	out, err := gitutil.RunOutput(ctx, target.RepoDir, "diff", "--name-status", "--no-renames", base, target.Head)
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

		if err := classifyDiffLine(ctx, target, line, &result); err != nil {
			return diffScan{}, err
		}
	}

	return result, nil
}

func classifyDiffLine(ctx context.Context, target scanTarget, line diffLine, result *diffScan) error {
	if strings.HasPrefix(line.Status, deletedStatus) {
		return nil
	}

	note, isNote := machinelayout.NoteFile(line.Path)
	if !isConfigPath(line.Path) && !isNote {
		return nil
	}

	storePath, managed := managedStorePath(target, line.Path)
	if !managed {
		result.Unmanaged++
		return nil
	}

	if isNote {
		result.Memory = append(result.Memory, MemoryCandidate{Project: note.Project, Path: line.Path, StorePath: storePath})
		return nil
	}

	ts, err := gitCommitTimestamp(ctx, target.RepoDir, target.Head, line.Path)
	if err != nil {
		return err
	}
	result.Config = append(result.Config, ConfigCandidate{Path: line.Path, StorePath: storePath, Timestamp: ts})
	return nil
}

func managedStorePath(target scanTarget, machinePath string) (string, bool) {
	if !target.Rules.Match(machinePath) {
		return "", false
	}
	return target.Converter.MachinePathToStorePath(target.Client, machinePath)
}

func recordedDeletions(ctx context.Context, target scanTarget, marker string) ([]ConfigCandidate, int, error) {
	baseFile, err := readDeletionsFile(ctx, target.RepoDir, marker)
	if err != nil {
		return nil, 0, err
	}
	headFile, err := readDeletionsFile(ctx, target.RepoDir, target.Head)
	if err != nil {
		return nil, 0, err
	}

	candidates := make([]ConfigCandidate, 0)
	unmanaged := 0
	for _, record := range deletions.Added(baseFile, headFile) {
		if !isConfigPath(record.Path) {
			continue
		}
		if !target.Rules.Match(record.Path) {
			unmanaged++
			continue
		}
		listing, err := gitutil.RunOutput(ctx, target.RepoDir, "ls-tree", target.Head, "--", record.Path)
		if err != nil {
			return nil, 0, domain.Error(err, "git ls-tree failed", slog.String("path", record.Path))
		}
		if listing != "" {
			continue
		}
		storePath, translated := target.Converter.MachinePathToStorePath(target.Client, record.Path)
		if !translated {
			unmanaged++
			continue
		}
		candidates = append(candidates, ConfigCandidate{Path: record.Path, StorePath: storePath, Timestamp: record.At.Unix(), Deleted: true})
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

func isConfigPath(path string) bool {
	return slices.ContainsFunc(MachineConfigAreas(), func(area string) bool {
		return machinelayout.Within(path, area)
	})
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
