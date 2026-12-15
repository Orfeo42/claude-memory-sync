package corpus

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/intake"
	"claude-memory-sync/internal/layout"
)

func WriteContext(ctx context.Context, out io.Writer, reader intake.CandidateReader, workDir, project string, scan intake.ScanResult) error {
	if _, err := fmt.Fprint(out, "ENTRIES:\n"); err != nil {
		return domain.Error(err, "write context header failed")
	}
	if err := writeContextEntries(out, workDir, project); err != nil {
		return err
	}
	return writeContextCandidates(ctx, out, reader, project, scan)
}

func writeContextEntries(out io.Writer, workDir, project string) error {
	memoryDir := filepath.Join(workDir, filepath.FromSlash(layout.NotesDir(project)))

	names, err := corpusEntryNames(memoryDir)
	if err != nil {
		return err
	}

	for _, name := range names {
		content, err := os.ReadFile(filepath.Join(memoryDir, name))
		if err != nil {
			return domain.Error(err, "read memory entry failed")
		}
		if err := writeContextBlock(out, name, content); err != nil {
			return err
		}
	}

	if _, err := fmt.Fprint(out, "\n"); err != nil {
		return domain.Error(err, "write context separator failed")
	}
	return nil
}

func writeContextBlock(out io.Writer, name string, content []byte) error {
	trimmed := strings.TrimRight(string(content), "\n")
	if _, err := fmt.Fprintf(out, "--- %s ---\n%s\n", name, trimmed); err != nil {
		return domain.Error(err, "write context block failed")
	}
	return nil
}

func writeContextCandidates(ctx context.Context, out io.Writer, reader intake.CandidateReader, project string, scan intake.ScanResult) error {
	for _, client := range scan.Clients {
		candidates := filterMemoryCandidates(client.Memory, project)
		if len(candidates) == 0 {
			continue
		}

		if _, err := fmt.Fprintf(out, "CANDIDATES (from machine %s):\n", client.ID); err != nil {
			return domain.Error(err, "write candidates header failed")
		}

		if err := writeCandidateBlocks(ctx, out, reader, client, candidates); err != nil {
			return err
		}
	}
	return nil
}

func filterMemoryCandidates(candidates []intake.MemoryCandidate, project string) []intake.MemoryCandidate {
	filtered := make([]intake.MemoryCandidate, 0, len(candidates))
	for _, cand := range candidates {
		if cand.Project == project {
			filtered = append(filtered, cand)
		}
	}
	return filtered
}

func writeCandidateBlocks(ctx context.Context, out io.Writer, reader intake.CandidateReader, client intake.ClientScan, candidates []intake.MemoryCandidate) error {
	for _, cand := range candidates {
		content, err := reader.StoreContent(ctx, client, cand)
		if err != nil {
			return err
		}

		basename := filepath.Base(cand.StorePath)
		if err := writeContextBlock(out, basename, content); err != nil {
			return err
		}
	}
	return nil
}
