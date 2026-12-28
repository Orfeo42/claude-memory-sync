package ops

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/frontmatter"
	"claude-memory-sync/internal/guardrails"
	"claude-memory-sync/internal/pipeline"
)

const (
	ReasonInvalidProposalPath = "invalid proposal path"

	reasonDeletesNotAllowed   = "deletes not allowed"
	reasonNoSuchEntry         = "no such entry"
	reasonProposalsNotAllowed = "proposals not allowed"
)

type ApplyOptions struct {
	MemoryDir        string
	AllowDelete      bool
	ProposalsDir     string
	Submitter        ProposalSubmitter
	ReservesNoteFile func(file string) bool
	SourceDates      map[string]time.Time
}

type SubmitOutcome struct {
	Created  []string     `json:"created"`
	Rejected []RejectedOp `json:"rejected"`
}

//go:generate go tool moq -out submitter_mock.go . ProposalSubmitter:MockProposalSubmitter
type ProposalSubmitter interface {
	Submit(ctx context.Context, files []pipeline.File) (SubmitOutcome, error)
}

type RejectedOp struct {
	Name    string   `json:"name"`
	Reason  string   `json:"reason"`
	Sources []string `json:"sources,omitempty"`
}

type ApplyResult struct {
	Applied        []string            `json:"applied"`
	AppliedSources map[string][]string `json:"applied_sources"`
	Covered        map[string][]string `json:"covered"`
	Deleted        []string            `json:"deleted"`
	Proposals      []string            `json:"proposals"`
	ProposalIDs    []string            `json:"proposal_ids"`
	Rejected       []RejectedOp        `json:"rejected"`
	Held           []RejectedOp        `json:"held"`
	Repaired       []RepairedOp        `json:"repaired"`
	Nothing        bool                `json:"nothing"`
}

type RepairedOp struct {
	Name  string   `json:"name"`
	Fixes []string `json:"fixes"`
}

func Apply(ctx context.Context, opts ApplyOptions, in io.Reader) (ApplyResult, error) {
	parsed, err := Parse(in)
	if err != nil {
		return ApplyResult{}, domain.Error(err, "parse ops output failed")
	}

	result := ApplyResult{
		Applied:        make([]string, 0, len(parsed.Files)),
		AppliedSources: make(map[string][]string, len(parsed.Files)),
		Covered:        make(map[string][]string, len(parsed.Covered)),
		Deleted:        make([]string, 0, len(parsed.Deletes)),
		Proposals:      make([]string, 0, len(parsed.Proposals)),
		ProposalIDs:    make([]string, 0, len(parsed.Proposals)),
		Rejected:       make([]RejectedOp, 0),
		Held:           make([]RejectedOp, 0),
		Repaired:       make([]RepairedOp, 0),
	}

	if parsed.Nothing {
		result.Nothing = true
		return result, nil
	}

	if len(parsed.Files) > 0 {
		if err := os.MkdirAll(opts.MemoryDir, 0o750); err != nil {
			return ApplyResult{}, domain.Error(err, "create memory dir failed", slog.String("memory_dir", opts.MemoryDir))
		}
	}

	if err := applyFileOps(opts, parsed.Files, &result); err != nil {
		return ApplyResult{}, err
	}
	applyDeleteOps(opts.MemoryDir, opts.ReservesNoteFile, opts.AllowDelete, parsed.Deletes, &result)
	if err := applyCoveredOps(opts, parsed.Covered, &result); err != nil {
		return ApplyResult{}, err
	}

	if opts.Submitter != nil {
		if err := submitProposalOps(ctx, opts.Submitter, parsed.Proposals, &result); err != nil {
			return ApplyResult{}, err
		}
	} else {
		applyProposalOps(opts.ProposalsDir, parsed.Proposals, &result)
	}

	return result, nil
}

func submitProposalOps(ctx context.Context, submitter ProposalSubmitter, proposals []FileOp, result *ApplyResult) error {
	files := make([]pipeline.File, 0, len(proposals))
	for _, p := range proposals {
		if err := pipeline.ValidateTarget(p.Name); err != nil {
			reject(result, p.Name, ReasonInvalidProposalPath)
			continue
		}
		if err := scanContent(p.Content); err != nil {
			reject(result, p.Name, err.Error())
			continue
		}
		files = append(files, pipeline.File{TargetPath: p.Name, Content: string(p.Content)})
	}

	outcome, err := submitter.Submit(ctx, files)
	if err != nil {
		return err
	}

	result.ProposalIDs = append(result.ProposalIDs, outcome.Created...)
	result.Rejected = append(result.Rejected, outcome.Rejected...)
	return nil
}

func reject(result *ApplyResult, name, reason string) {
	result.Rejected = append(result.Rejected, RejectedOp{Name: name, Reason: reason})
}

func hold(result *ApplyResult, name, reason string, sources []string) {
	result.Held = append(result.Held, RejectedOp{Name: name, Reason: reason, Sources: slices.Clone(sources)})
}

func applyFileOps(opts ApplyOptions, files []FileOp, result *ApplyResult) error {
	for _, f := range files {
		name, err := guardrails.NormalizeFilename(f.Name, opts.ReservesNoteFile)
		if err != nil {
			hold(result, f.Name, err.Error(), f.Sources)
			continue
		}
		repaired := guardrails.Repair(name, f.Content)
		target := filepath.Join(opts.MemoryDir, name)
		content, err := datedContent(target, repaired.Content, f.Sources, opts.SourceDates)
		if err != nil {
			return err
		}
		if err := guardrails.ValidateFrontmatter(content); err != nil {
			hold(result, name, err.Error(), f.Sources)
			continue
		}
		if err := scanContent(content); err != nil {
			hold(result, name, err.Error(), f.Sources)
			continue
		}
		if err := os.WriteFile(target, content, 0o600); err != nil {
			return domain.Error(err, "write memory file failed", slog.String("file", name))
		}
		result.Applied = append(result.Applied, name)
		result.AppliedSources[name] = append([]string{}, f.Sources...)
		if len(repaired.Fixes) > 0 {
			result.Repaired = append(result.Repaired, RepairedOp{Name: name, Fixes: repaired.Fixes})
		}
	}
	return nil
}

func datedContent(target string, content []byte, sources []string, sourceDates map[string]time.Time) ([]byte, error) {
	existing, err := os.ReadFile(target)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, domain.Error(err, "read memory file failed", slog.String("path", target))
	}
	exists := err == nil
	previous := frontmatter.UpdatedOf(existing)
	if sourceDates == nil {
		return frontmatter.SetUpdated(content, previous), nil
	}
	name := filepath.Base(target)
	ownName := func(source string) bool { return guardrails.NormalizeFilenameCase(source) == name }
	found := slices.DeleteFunc(slices.Clone(sources), func(source string) bool {
		_, known := sourceDates[source]
		return !known
	})
	if len(found) == 0 {
		found = slices.DeleteFunc(slices.Collect(maps.Keys(sourceDates)), func(source string) bool { return !ownName(source) })
	}
	newerVersion := slices.ContainsFunc(found, ownName)
	parts := make([]time.Time, 0, len(found))
	for _, source := range found {
		parts = append(parts, sourceDates[source])
	}
	if len(parts) > 0 && exists && (!previous.IsZero() || !newerVersion) {
		parts = append(parts, previous)
	}
	return frontmatter.SetUpdated(content, frontmatter.Newest(parts...)), nil
}

func applyDeleteOps(memoryDir string, reserved func(file string) bool, allowDelete bool, deletes []string, result *ApplyResult) {
	for _, raw := range deletes {
		name, err := guardrails.NormalizeFilename(raw, reserved)
		if err != nil {
			reject(result, raw, err.Error())
			continue
		}
		if !allowDelete {
			reject(result, name, reasonDeletesNotAllowed)
			continue
		}

		path := filepath.Join(memoryDir, name)
		if _, statErr := os.Stat(path); statErr != nil {
			reject(result, name, reasonNoSuchEntry)
			continue
		}
		if err := os.Remove(path); err != nil {
			reject(result, name, err.Error())
			continue
		}
		result.Deleted = append(result.Deleted, name)
	}
}

func applyCoveredOps(opts ApplyOptions, covered []CoveredOp, result *ApplyResult) error {
	for _, op := range covered {
		by, err := guardrails.NormalizeFilename(op.By, opts.ReservesNoteFile)
		if err != nil {
			reject(result, op.Name, reasonNoSuchEntry)
			continue
		}
		target := filepath.Join(opts.MemoryDir, by)
		if _, err := os.Stat(target); err != nil {
			reject(result, op.Name, reasonNoSuchEntry)
			continue
		}
		if at := opts.SourceDates[op.Name]; !at.IsZero() {
			if err := dateCoveringNote(opts.MemoryDir, by, at); err != nil {
				return err
			}
		}
		if !slices.Contains(result.Covered[op.Name], by) {
			result.Covered[op.Name] = append(result.Covered[op.Name], by)
		}
	}
	return nil
}

func dateCoveringNote(memoryDir, file string, at time.Time) error {
	root, err := os.OpenRoot(memoryDir)
	if err != nil {
		return domain.Error(err, "open memory dir failed", slog.String("memory_dir", memoryDir))
	}
	defer root.Close()

	content, err := root.ReadFile(file)
	if err != nil {
		return domain.Error(err, "read memory file failed", slog.String("file", file))
	}
	if previous := frontmatter.UpdatedOf(content); previous.IsZero() || !at.After(previous) {
		return nil
	}
	if err := root.WriteFile(file, frontmatter.SetUpdated(content, at), 0o600); err != nil {
		return domain.Error(err, "write memory file failed", slog.String("file", file))
	}
	return nil
}

func applyProposalOps(proposalsDir string, proposals []FileOp, result *ApplyResult) {
	for _, p := range proposals {
		if proposalsDir == "" {
			reject(result, p.Name, reasonProposalsNotAllowed)
			continue
		}
		if err := pipeline.ValidateTarget(p.Name); err != nil {
			reject(result, p.Name, ReasonInvalidProposalPath)
			continue
		}
		if err := scanContent(p.Content); err != nil {
			reject(result, p.Name, err.Error())
			continue
		}

		flattened := strings.ReplaceAll(p.Name, "/", "__")
		if err := writeProposalFiles(proposalsDir, flattened, p); err != nil {
			reject(result, p.Name, err.Error())
			continue
		}
		result.Proposals = append(result.Proposals, flattened)
	}
}

func writeProposalFiles(proposalsDir, flattened string, p FileOp) error {
	if err := os.MkdirAll(proposalsDir, 0o750); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(proposalsDir, flattened), p.Content, 0o600); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(proposalsDir, flattened+".path"), []byte(p.Name), 0o600)
}

func scanContent(content []byte) error {
	if err := guardrails.ScanSecrets(content); err != nil {
		return err
	}
	return guardrails.ScanHidden(content)
}
