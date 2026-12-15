package storemigrate

import (
	"context"
	"errors"
	"log/slog"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitserver"
	"claude-memory-sync/internal/gitutil"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/machinelayout"
	"claude-memory-sync/internal/machinestore"
	"claude-memory-sync/internal/pipeline"
	"claude-memory-sync/internal/pipeline/client"
	"claude-memory-sync/internal/synclist"
)

const (
	migrationActor   = "store-migration"
	expiredNote      = "store layout changed: this proposal was written for the old layout and cannot be moved to the new one"
	proposalListSize = 500
)

//go:generate go tool moq -out proposals_mock.go . ProposalStore:MockProposalStore
type ProposalStore interface {
	List(ctx context.Context, params client.ListParams) ([]pipeline.Proposal, error)
	Relayout(ctx context.Context, id string, req client.RelayoutRequest) (pipeline.Proposal, error)
	MarkExpired(ctx context.Context, id, actor, note string) (pipeline.Proposal, error)
	Rejections(ctx context.Context, kind *pipeline.Kind) ([]pipeline.Rejection, error)
	AddRejection(ctx context.Context, req client.AddRejectionRequest) error
}

type ProposalOptions struct {
	ReposDir  string
	Converter machinestore.Converter
}

type ProposalsResult struct {
	Converted []string
	Expired   []string
}

func MigrateProposals(ctx context.Context, proposals ProposalStore, opts ProposalOptions) (ProposalsResult, error) {
	var result ProposalsResult
	if err := copyInstructionsRejection(ctx, proposals); err != nil {
		return result, err
	}

	legacy, err := legacyProposals(ctx, proposals)
	if err != nil {
		return result, err
	}
	for _, p := range legacy {
		moved, err := relayoutProposal(ctx, proposals, opts, p)
		if err != nil {
			return result, err
		}
		if moved {
			result.Converted = append(result.Converted, p.ID)
			continue
		}
		if p.Status != pipeline.StatusPending {
			continue
		}
		if _, err := proposals.MarkExpired(ctx, p.ID, migrationActor, expiredNote); err != nil {
			return result, domain.WrapError(err, slog.String("proposal_id", p.ID))
		}
		result.Expired = append(result.Expired, p.ID)
	}
	return result, nil
}

func relayoutProposal(ctx context.Context, proposals ProposalStore, opts ProposalOptions, p pipeline.Proposal) (bool, error) {
	files, convertible := convertFiles(ctx, p.Files, opts)
	if !convertible {
		return false, nil
	}
	_, err := proposals.Relayout(ctx, p.ID, client.RelayoutRequest{Actor: migrationActor, Files: files})
	if errors.Is(err, domain.ErrValidation) || errors.Is(err, domain.ErrConflict) {
		return false, nil
	}
	if err != nil {
		return false, domain.WrapError(err, slog.String("proposal_id", p.ID))
	}
	return true, nil
}

func legacyProposals(ctx context.Context, proposals ProposalStore) ([]pipeline.Proposal, error) {
	var legacy []pipeline.Proposal
	for _, status := range pipeline.RelayoutStatuses() {
		listed, err := proposals.List(ctx, client.ListParams{Status: &status, Limit: proposalListSize})
		if err != nil {
			return nil, domain.WrapError(err, slog.String("status", string(status)))
		}
		for _, p := range listed {
			targets := make([]string, 0, len(p.Files))
			for _, f := range p.Files {
				targets = append(targets, f.TargetPath)
			}
			if NeedsMigration(targets) {
				legacy = append(legacy, p)
			}
		}
	}
	return legacy, nil
}

func convertFiles(ctx context.Context, files []pipeline.File, opts ProposalOptions) ([]pipeline.File, bool) {
	converted := make([]pipeline.File, 0, len(files))
	for _, f := range files {
		file, ok := convertFile(ctx, f, opts)
		if !ok {
			return nil, false
		}
		converted = append(converted, file)
	}
	return converted, true
}

func convertFile(ctx context.Context, f pipeline.File, opts ProposalOptions) (pipeline.File, bool) {
	machine := synclist.DefaultClient()
	storePath, ok := opts.Converter.MachinePathToStorePath(machine, f.TargetPath)
	if !ok {
		return pipeline.File{}, false
	}
	converted := pipeline.File{TargetPath: storePath, Delete: f.Delete, Note: f.Note}
	if !f.Delete {
		content, ok := convertContent(machine, f, storePath, opts.Converter)
		if !ok {
			return pipeline.File{}, false
		}
		converted.Content = content
	}
	base, ok := rebase(ctx, f.BaseSHA256, storePath, opts.ReposDir)
	if !ok {
		return pipeline.File{}, false
	}
	converted.BaseSHA256 = base
	return converted, true
}

func convertContent(machine synclist.Client, f pipeline.File, storePath string, converter machinestore.Converter) (string, bool) {
	entries, err := converter.MachineFileToStoreEntries(machine, f.TargetPath, []byte(f.Content))
	if err != nil {
		return "", false
	}
	for _, entry := range entries {
		if entry.Path == storePath {
			return string(entry.Content), true
		}
	}
	return "", false
}

func rebase(ctx context.Context, base *string, storePath, reposDir string) (*string, bool) {
	if base == nil || *base == pipeline.BaseAbsent {
		return base, true
	}
	current, err := gitutil.RunInput(ctx, gitserver.CanonicalDir(reposDir), nil, "cat-file", "blob", mainRef+":"+storePath)
	if err != nil {
		return nil, false
	}
	sha := pipeline.ContentSHA256(current)
	return &sha, true
}

func copyInstructionsRejection(ctx context.Context, proposals ProposalStore) error {
	kind := pipeline.KindGlobal
	rejections, err := proposals.Rejections(ctx, &kind)
	if err != nil {
		return domain.WrapError(err, slog.String("kind", string(kind)))
	}
	oldName := pipeline.GroupOf(machinelayout.Instructions())
	newName := pipeline.GroupOf(layout.Instructions())
	var reason *string
	found := false
	for _, r := range rejections {
		if r.Name == newName {
			return nil
		}
		if r.Name == oldName {
			found = true
			reason = r.Reason
		}
	}
	if !found {
		return nil
	}
	req := client.AddRejectionRequest{Kind: kind, Name: newName, Actor: migrationActor, Reason: reason}
	return domain.WrapError(proposals.AddRejection(ctx, req), slog.String("name", newName))
}
