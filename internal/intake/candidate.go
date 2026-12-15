package intake

import (
	"context"
	"log/slog"
	"path/filepath"

	"claude-memory-sync/internal/archive"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitutil"
	"claude-memory-sync/internal/machinestore"
)

type CandidateReader struct {
	ReposDir  string
	Converter machinestore.Converter
}

func (r CandidateReader) StoreContent(ctx context.Context, client ClientScan, cand MemoryCandidate) ([]byte, error) {
	raw, err := showClientFile(ctx, r.ReposDir, client.ID, client.Head, cand.Path)
	if err != nil {
		return nil, err
	}
	entries, err := r.Converter.MachineFileToStoreEntries(client.Client, cand.Path, raw)
	if err != nil {
		return nil, domain.WrapError(err, slog.String("client", client.ID), slog.String("path", cand.Path))
	}
	for _, entry := range entries {
		if entry.Path == cand.StorePath {
			return entry.Content, nil
		}
	}
	return nil, domain.Error(domain.ErrInternal, "memory candidate has no store entry", slog.String("client", client.ID), slog.String("path", cand.Path))
}

func showClientFile(ctx context.Context, reposDir, clientID, head, machinePath string) ([]byte, error) {
	repoDir := filepath.Join(reposDir, "clients", clientID+".git")
	content, err := gitutil.RunInput(ctx, repoDir, nil, "show", head+":"+machinePath)
	if err != nil {
		return nil, domain.Error(err, "git show client file failed", slog.String("client", clientID), slog.String("path", machinePath))
	}
	return content, nil
}

func DropArchived(ctx context.Context, reader CandidateReader, workDir string, scan ScanResult) (ScanResult, error) {
	clients := make([]ClientScan, 0, len(scan.Clients))
	for _, client := range scan.Clients {
		kept := make([]MemoryCandidate, 0, len(client.Memory))
		for _, cand := range client.Memory {
			content, err := reader.StoreContent(ctx, client, cand)
			if err != nil {
				return ScanResult{}, err
			}
			known, err := archive.Known(workDir, cand.Project, filepath.Base(cand.StorePath), content)
			if err != nil {
				return ScanResult{}, err
			}
			if known {
				continue
			}
			kept = append(kept, cand)
		}
		client.Memory = kept
		clients = append(clients, client)
	}
	return ScanResult{Clients: clients}, nil
}

func (s ScanResult) MemoryCount() int {
	total := 0
	for _, client := range s.Clients {
		total += len(client.Memory)
	}
	return total
}
