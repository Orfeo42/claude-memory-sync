package intake

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"claude-memory-sync/internal/archive"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/frontmatter"
	"claude-memory-sync/internal/gitutil"
	"claude-memory-sync/internal/machinestore"
	"claude-memory-sync/internal/tooladapter"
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

func (r CandidateReader) CandidateDate(ctx context.Context, client ClientScan, cand MemoryCandidate, workDir string) (time.Time, error) {
	content, err := r.StoreContent(ctx, client, cand)
	if err != nil {
		return time.Time{}, err
	}
	stored, err := readStoreNote(workDir, cand.StorePath)
	if err != nil {
		return time.Time{}, err
	}
	if r.noteDate(cand.StorePath, content).Equal(r.noteDate(cand.StorePath, stored)) {
		return time.Time{}, nil
	}
	return r.ownDate(ctx, client, cand, content)
}

func (r CandidateReader) ownDate(ctx context.Context, client ClientScan, cand MemoryCandidate, content []byte) (time.Time, error) {
	own := r.noteDate(cand.StorePath, content)
	if own.IsZero() {
		return time.Time{}, nil
	}
	repoDir := filepath.Join(r.ReposDir, "clients", client.ID+".git")
	seconds, err := gitCommitTimestamp(ctx, repoDir, client.Head, cand.Path)
	if err != nil {
		return time.Time{}, domain.WrapError(err, slog.String("client", client.ID), slog.String("path", cand.Path))
	}
	received := time.Unix(seconds, 0).UTC()
	if received.Before(own) {
		return received, nil
	}
	return own, nil
}

func (r CandidateReader) normalized(storePath string, content []byte) []byte {
	if entry, ok := r.Converter.Normalize(tooladapter.Entry{Path: storePath, Content: content}); ok {
		return entry.Content
	}
	return content
}

func (r CandidateReader) noteDate(storePath string, content []byte) time.Time {
	return frontmatter.UpdatedOf(r.normalized(storePath, content))
}

func (r CandidateReader) sameNote(storePath string, left, right []byte) bool {
	return bytes.Equal(
		frontmatter.SetUpdated(r.normalized(storePath, left), time.Time{}),
		frontmatter.SetUpdated(r.normalized(storePath, right), time.Time{}),
	)
}

func readStoreNote(workDir, storePath string) ([]byte, error) {
	content, err := os.ReadFile(filepath.Join(workDir, filepath.FromSlash(storePath)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, domain.Error(err, "read store note failed", slog.String("path", storePath))
	}
	return content, nil
}

type KnownNotes struct {
	Scan      ScanResult
	Archived  int
	Unchanged int
	Dates     map[string]time.Time
}

func DropKnown(ctx context.Context, reader CandidateReader, workDir string, scan ScanResult) (KnownNotes, error) {
	known := KnownNotes{Dates: map[string]time.Time{}}
	clients := make([]ClientScan, 0, len(scan.Clients))
	for _, client := range scan.Clients {
		kept := make([]MemoryCandidate, 0, len(client.Memory))
		for _, cand := range client.Memory {
			match, err := reader.match(ctx, client, cand, workDir)
			if err != nil {
				return KnownNotes{}, err
			}
			switch {
			case match.archived:
				known.Archived++
			case match.unchanged:
				known.Unchanged++
				if match.laterDate.After(known.Dates[cand.StorePath]) {
					known.Dates[cand.StorePath] = match.laterDate
				}
			default:
				kept = append(kept, cand)
			}
		}
		client.Memory = kept
		clients = append(clients, client)
	}
	known.Scan = ScanResult{Clients: clients}
	return known, nil
}

type candidateMatch struct {
	archived  bool
	unchanged bool
	laterDate time.Time
}

func (r CandidateReader) match(ctx context.Context, client ClientScan, cand MemoryCandidate, workDir string) (candidateMatch, error) {
	content, err := r.StoreContent(ctx, client, cand)
	if err != nil {
		return candidateMatch{}, err
	}
	own, err := r.ownDate(ctx, client, cand, content)
	if err != nil {
		return candidateMatch{}, err
	}
	archived, err := archive.Known(workDir, cand.Project, filepath.Base(cand.StorePath), func(rec archive.Record, body []byte) bool {
		return r.sameNote(cand.StorePath, content, body) && !own.After(r.archivedDate(cand.StorePath, rec, body))
	})
	if err != nil || archived {
		return candidateMatch{archived: archived}, err
	}
	stored, err := readStoreNote(workDir, cand.StorePath)
	if err != nil {
		return candidateMatch{}, err
	}
	if stored == nil || !r.sameNote(cand.StorePath, content, stored) {
		return candidateMatch{}, nil
	}
	if !own.After(r.noteDate(cand.StorePath, stored)) {
		return candidateMatch{unchanged: true}, nil
	}
	return candidateMatch{unchanged: true, laterDate: own}, nil
}

func WriteDates(reader CandidateReader, workDir string, dates map[string]time.Time) error {
	root, err := os.OpenRoot(workDir)
	if err != nil {
		return domain.Error(err, "open work tree failed")
	}
	defer root.Close()

	for storePath, at := range dates {
		content, err := root.ReadFile(storePath)
		if err != nil {
			return domain.Error(err, "read store note failed", slog.String("path", storePath))
		}
		if frontmatter.UpdatedOf(content).IsZero() && !reader.noteDate(storePath, content).IsZero() {
			content = reader.normalized(storePath, content)
		}
		if err := root.WriteFile(storePath, frontmatter.SetUpdated(content, at), 0o600); err != nil {
			return domain.Error(err, "write store note failed", slog.String("path", storePath))
		}
	}
	return nil
}

func (r CandidateReader) archivedDate(storePath string, rec archive.Record, body []byte) time.Time {
	if at := r.noteDate(storePath, body); !at.IsZero() {
		return at
	}
	return rec.At
}

func (s ScanResult) MemoryCount() int {
	total := 0
	for _, client := range s.Clients {
		total += len(client.Memory)
	}
	return total
}
