package proposalapply

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/frontmatter"
	"claude-memory-sync/internal/gitutil"
	"claude-memory-sync/internal/guardrails"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/pipeline"
	"claude-memory-sync/internal/storelinks"
	"claude-memory-sync/internal/workrepo"
)

type ApplyApprovedOptions struct {
	WorkDir string
	Lock    string
	Worker  string
}

type AppliedProposal struct {
	ID      string        `json:"id"`
	Kind    pipeline.Kind `json:"kind"`
	Name    string        `json:"name"`
	Targets []string      `json:"targets"`
}

type ApplyApprovedResult struct {
	Applied          []string          `json:"applied"`
	Failed           []string          `json:"failed"`
	AppliedProposals []AppliedProposal `json:"applied_proposals"`
}

type committedProposal struct {
	ID      string
	SHA     string
	Kind    pipeline.Kind
	Name    string
	Targets []string
}

func ApplyApproved(ctx context.Context, p Pipeline, opts ApplyApprovedOptions) (ApplyApprovedResult, error) {
	result := ApplyApprovedResult{Applied: []string{}, Failed: []string{}, AppliedProposals: []AppliedProposal{}}

	committed, err := claimAndCommit(ctx, p, opts, &result)
	if err != nil {
		return result, err
	}

	if err := finalizeCommitted(ctx, p, opts, committed, &result); err != nil {
		return result, err
	}

	if len(result.Failed) > 0 {
		return result, domain.Error(ErrProposalsFailed, "apply-approved finished with failures", slog.Int("failed", len(result.Failed)))
	}
	return result, nil
}

func claimAndCommit(ctx context.Context, p Pipeline, opts ApplyApprovedOptions, result *ApplyApprovedResult) ([]committedProposal, error) {
	committed := make([]committedProposal, 0)

	for {
		proposal, err := p.Claim(ctx, opts.Worker, 0)
		if errors.Is(err, pipeline.ErrNothingToClaim) {
			return committed, nil
		}
		if err != nil {
			return committed, err
		}

		sha, applyErr := applyClaimed(ctx, opts.WorkDir, opts.Lock, proposal)
		if applyErr == nil {
			targets := make([]string, 0, len(proposal.Files))
			for _, f := range proposal.Files {
				targets = append(targets, f.TargetPath)
			}
			committed = append(committed, committedProposal{ID: proposal.ID, SHA: sha, Kind: proposal.Kind, Name: proposal.Name, Targets: targets})
			continue
		}

		if _, err := p.MarkFailed(ctx, proposal.ID, opts.Worker, applyErr.Error()); err != nil {
			return committed, err
		}
		result.Failed = append(result.Failed, proposal.ID)
	}
}

func finalizeCommitted(ctx context.Context, p Pipeline, opts ApplyApprovedOptions, committed []committedProposal, result *ApplyApprovedResult) error {
	if len(committed) == 0 {
		return nil
	}

	if pushErr := workrepo.Push(ctx, opts.WorkDir, opts.Lock); pushErr != nil {
		for _, c := range committed {
			if _, err := p.MarkFailed(ctx, c.ID, opts.Worker, "push failed: "+pushErr.Error()); err != nil {
				return err
			}
			result.Failed = append(result.Failed, c.ID)
		}
		return pushErr
	}

	for _, c := range committed {
		if _, err := p.MarkApplied(ctx, c.ID, opts.Worker, c.SHA); err != nil {
			return err
		}
		result.Applied = append(result.Applied, c.ID)
		result.AppliedProposals = append(result.AppliedProposals, AppliedProposal{ID: c.ID, Kind: c.Kind, Name: c.Name, Targets: c.Targets})
	}
	return nil
}

func resolveProposalDests(workDir string, proposal pipeline.Proposal) ([]string, error) {
	if len(proposal.Files) == 0 {
		return nil, domain.Error(domain.ErrValidation, "proposal has no files")
	}

	dests := make([]string, 0, len(proposal.Files))
	for _, f := range proposal.Files {
		if err := pipeline.ValidateTarget(f.TargetPath); err != nil {
			return nil, domain.Error(err, "reject proposal target")
		}
		if !f.Delete {
			if err := guardrails.ScanSecrets([]byte(f.Content)); err != nil {
				return nil, domain.Error(err, "proposal secret scan failed")
			}
			if err := guardrails.ScanHidden([]byte(f.Content)); err != nil {
				return nil, domain.Error(err, "proposal hidden character scan failed")
			}
		}
		dest, err := resolveProposalDest(workDir, f.TargetPath)
		if err != nil {
			return nil, err
		}
		dests = append(dests, dest)
	}
	return dests, nil
}

func applyClaimed(ctx context.Context, workDir, lock string, proposal pipeline.Proposal) (string, error) {
	dests, err := resolveProposalDests(workDir, proposal)
	if err != nil {
		return "", err
	}

	message := "proposal: apply " + string(proposal.Kind) + " " + proposal.Name
	if proposal.Reason != "" {
		message += "\n\n" + wrapText(proposal.Reason, commitBodyWidth)
	}
	sha := ""

	err = gitutil.WithFileLock(lock, func() error {
		replacements, err := removalReplacements(proposal.Files, dests)
		if err != nil {
			return err
		}

		if err := checkBases(proposal.Files, dests); err != nil {
			return err
		}

		sha, err = commitProposal(ctx, workDir, message, proposal.Files, dests, replacements)
		if err == nil {
			return nil
		}
		if discardErr := workrepo.Discard(ctx, workDir); discardErr != nil {
			return errors.Join(err, discardErr)
		}
		return err
	})
	if err != nil {
		return "", err
	}
	return sha, nil
}

func commitProposal(ctx context.Context, workDir, message string, files []pipeline.File, dests []string, replacements []storelinks.Replacement) (string, error) {
	if err := writeProposalFiles(files, dests); err != nil {
		return "", err
	}

	followed, err := storelinks.Follow(workDir, replacements)
	if err != nil {
		return "", err
	}
	pathspecs := append(pipeline.PathspecsOf(files), followed...)
	slices.Sort(pathspecs)
	pathspecs = slices.Compact(pathspecs)

	if _, err := workrepo.CommitPathspecs(ctx, workDir, message, pathspecs); err != nil {
		return "", err
	}

	head, err := gitutil.RunOutput(ctx, workDir, "rev-parse", "HEAD")
	if err != nil {
		return "", domain.Error(err, "read HEAD sha failed")
	}
	return head, nil
}

func removalReplacements(files []pipeline.File, dests []string) ([]storelinks.Replacement, error) {
	written := slices.DeleteFunc(slices.Clone(files), func(f pipeline.File) bool { return f.Delete })
	if len(written) > 1 {
		return nil, nil
	}
	target := ""
	for _, f := range written {
		target = f.TargetPath
	}

	var replacements []storelinks.Replacement
	for i, f := range files {
		if !f.Delete {
			continue
		}
		place := layout.Classify(f.TargetPath)
		file := place.File
		switch place.Kind {
		case layout.KindSkill:
			file = place.Name + ".md"
		case layout.KindRule, layout.KindAgent, layout.KindNote:
		default:
			continue
		}
		content, err := os.ReadFile(dests[i])
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, domain.Error(err, "read removed proposal file failed")
		}
		replacements = append(replacements, storelinks.Replacement{Project: place.Project, Names: storelinks.Names(file, content), Target: target})
	}
	return replacements, nil
}

func checkBases(files []pipeline.File, dests []string) error {
	for i, f := range files {
		if f.BaseSHA256 == nil {
			continue
		}
		current, err := currentBase(dests[i])
		if err != nil {
			return domain.Error(err, "read proposal target failed")
		}
		if current != *f.BaseSHA256 {
			return proposalError(targetChangedPrefix + f.TargetPath)
		}
	}
	return nil
}

func currentBase(dest string) (string, error) {
	content, err := os.ReadFile(dest)
	if errors.Is(err, os.ErrNotExist) {
		return pipeline.BaseAbsent, nil
	}
	if err != nil {
		return "", err
	}
	return pipeline.ContentSHA256(content), nil
}

func writeProposalFiles(files []pipeline.File, dests []string) error {
	for i, f := range files {
		if f.Delete {
			if err := removeProposalFile(dests[i]); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dests[i]), 0o750); err != nil {
			return domain.Error(err, "create proposal target directory failed")
		}
		if err := writeProposalContent(dests[i], datedContent(f)); err != nil {
			return domain.Error(err, "write proposal file failed")
		}
	}
	return nil
}

func datedContent(f pipeline.File) []byte {
	content := []byte(f.Content)
	if layout.Classify(f.TargetPath).Kind != layout.KindNote {
		return content
	}
	return frontmatter.SetUpdated(content, time.Now())
}

func removeProposalFile(dest string) error {
	if err := os.Remove(dest); err != nil && !errors.Is(err, os.ErrNotExist) {
		return domain.Error(err, "remove proposal file failed")
	}
	if err := os.Remove(filepath.Dir(dest)); err != nil && !errors.Is(err, os.ErrNotExist) && !errors.Is(err, syscall.ENOTEMPTY) {
		return domain.Error(err, "remove proposal directory failed")
	}
	return nil
}

const commitBodyWidth = 72

func wrapText(text string, width int) string {
	var lines []string
	for _, paragraph := range strings.Split(text, "\n") {
		line := ""
		for _, word := range strings.Fields(paragraph) {
			if line != "" && len(line)+1+len(word) > width {
				lines = append(lines, line)
				line = word
				continue
			}
			if line != "" {
				line += " "
			}
			line += word
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}
