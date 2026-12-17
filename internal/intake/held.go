package intake

import (
	"context"
	"encoding/json"
	"log/slog"
	"path/filepath"
	"sort"
	"strings"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitutil"
)

const (
	HeldRef     = "refs/intake/held"
	heldVersion = 1
)

type HeldFile struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

type heldDocument struct {
	Version int        `json:"version"`
	Files   []HeldFile `json:"files"`
}

func ReadHeld(ctx context.Context, repoDir string) ([]HeldFile, error) {
	listing, err := gitutil.RunOutput(ctx, repoDir, "for-each-ref", "--format=%(refname) %(objectname)", HeldRef)
	if err != nil {
		return nil, domain.Error(err, "read held ref failed", slog.String("ref", HeldRef))
	}

	blob := ""
	for _, line := range strings.Split(listing, "\n") {
		if name, object, found := strings.Cut(line, " "); found && name == HeldRef {
			blob = object
		}
	}
	if blob == "" {
		return []HeldFile{}, nil
	}

	out, err := gitutil.RunOutput(ctx, repoDir, "cat-file", "blob", blob)
	if err != nil {
		return nil, domain.Error(err, "read held blob failed", slog.String("ref", HeldRef))
	}

	var doc heldDocument
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		return nil, domain.Error(domain.ErrInternal, "decode held list failed", slog.String("ref", HeldRef))
	}

	if doc.Version != heldVersion {
		return nil, domain.Error(domain.ErrInternal, "unsupported held list version",
			slog.String("ref", HeldRef), slog.Int("version", doc.Version))
	}

	if doc.Files == nil {
		return []HeldFile{}, nil
	}

	return doc.Files, nil
}

func WriteHeld(ctx context.Context, reposDir, client string, files []HeldFile) error {
	repoDir := filepath.Join(reposDir, "clients", client+".git")

	if len(files) == 0 {
		if err := gitutil.Run(ctx, repoDir, "update-ref", "-d", HeldRef); err != nil {
			return domain.Error(err, "delete held ref failed", slog.String("client", client))
		}
		return nil
	}

	byPath := make(map[string]HeldFile, len(files))
	for _, file := range files {
		byPath[file.Path] = file
	}

	unique := make([]HeldFile, 0, len(byPath))
	for _, file := range byPath {
		unique = append(unique, file)
	}
	sort.Slice(unique, func(i, j int) bool { return unique[i].Path < unique[j].Path })

	data, err := json.Marshal(heldDocument{Version: heldVersion, Files: unique})
	if err != nil {
		return domain.Error(err, "encode held list failed", slog.String("client", client))
	}

	blob, err := gitutil.RunInput(ctx, repoDir, append(data, '\n'), "hash-object", "-w", "--stdin")
	if err != nil {
		return domain.Error(err, "write held blob failed", slog.String("client", client))
	}

	if err := gitutil.Run(ctx, repoDir, "update-ref", HeldRef, strings.TrimSpace(string(blob))); err != nil {
		return domain.Error(err, "update held ref failed", slog.String("client", client))
	}
	return nil
}
