package intake

import (
	"context"
	"path/filepath"

	"claude-memory-sync/internal/archive"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitutil"
)

func ReadCandidate(ctx context.Context, reposDir string, client ClientScan, cand MemoryCandidate) ([]byte, error) {
	repoDir := filepath.Join(reposDir, "clients", client.ID+".git")
	content, err := gitutil.RunInput(ctx, repoDir, nil, "show", client.Head+":"+cand.Path)
	if err != nil {
		return nil, domain.Error(err, "git show memory candidate failed")
	}
	return content, nil
}

func DropArchived(ctx context.Context, reposDir, workDir string, scan ScanResult) (ScanResult, error) {
	clients := make([]ClientScan, 0, len(scan.Clients))
	for _, client := range scan.Clients {
		kept := make([]MemoryCandidate, 0, len(client.Memory))
		for _, cand := range client.Memory {
			content, err := ReadCandidate(ctx, reposDir, client, cand)
			if err != nil {
				return ScanResult{}, err
			}
			known, err := archive.Known(workDir, cand.Project, filepath.Base(cand.Path), content)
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
