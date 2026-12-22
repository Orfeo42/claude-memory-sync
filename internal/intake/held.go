package intake

import (
	"context"
	"encoding/json"
	"log/slog"
	"maps"
	"path/filepath"
	"slices"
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

type HeldList struct {
	Files  []HeldFile `json:"files"`
	Object string     `json:"object"`
}

type heldDocument struct {
	Version int        `json:"version"`
	Files   []HeldFile `json:"files"`
}

func ReadHeld(ctx context.Context, repoDir string) (HeldList, error) {
	listing, err := gitutil.RunOutput(ctx, repoDir, "for-each-ref", "--format=%(refname) %(objectname)", HeldRef)
	if err != nil {
		return HeldList{}, domain.Error(err, "read held ref failed", slog.String("ref", HeldRef))
	}

	blob := ""
	for _, line := range strings.Split(listing, "\n") {
		if name, object, found := strings.Cut(line, " "); found && name == HeldRef {
			blob = object
		}
	}
	if blob == "" {
		return HeldList{Files: []HeldFile{}}, nil
	}

	out, err := gitutil.RunOutput(ctx, repoDir, "cat-file", "blob", blob)
	if err != nil {
		return HeldList{}, domain.Error(err, "read held blob failed", slog.String("ref", HeldRef))
	}

	var doc heldDocument
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		return HeldList{}, domain.Error(domain.ErrInternal, "decode held list failed", slog.String("ref", HeldRef))
	}

	if doc.Version != heldVersion {
		return HeldList{}, domain.Error(domain.ErrInternal, "unsupported held list version",
			slog.String("ref", HeldRef), slog.Int("version", doc.Version))
	}

	if doc.Files == nil {
		return HeldList{Files: []HeldFile{}, Object: blob}, nil
	}

	return HeldList{Files: doc.Files, Object: blob}, nil
}

func WriteHeld(ctx context.Context, reposDir, client, expected string, files []HeldFile) error {
	repoDir := filepath.Join(reposDir, "clients", client+".git")

	if len(files) == 0 && expected == "" {
		transaction := []byte("start\nverify " + HeldRef + " \ncommit\n")
		if _, err := gitutil.RunInput(ctx, repoDir, transaction, "update-ref", "--stdin"); err != nil {
			return domain.Error(err, "verify absent held ref failed", slog.String("client", client))
		}
		return nil
	}

	if len(files) == 0 {
		if err := gitutil.Run(ctx, repoDir, "update-ref", "-d", HeldRef, expected); err != nil {
			return domain.Error(err, "delete held ref failed", slog.String("client", client))
		}
		return nil
	}

	byPath := make(map[string]HeldFile, len(files))
	for _, file := range files {
		byPath[file.Path] = file
	}

	unique := slices.SortedFunc(maps.Values(byPath), func(a, b HeldFile) int { return strings.Compare(a.Path, b.Path) })

	data, err := json.Marshal(heldDocument{Version: heldVersion, Files: unique})
	if err != nil {
		return domain.Error(err, "encode held list failed", slog.String("client", client))
	}

	blob, err := gitutil.RunInput(ctx, repoDir, append(data, '\n'), "hash-object", "-w", "--stdin")
	if err != nil {
		return domain.Error(err, "write held blob failed", slog.String("client", client))
	}

	if err := gitutil.Run(ctx, repoDir, "update-ref", HeldRef, strings.TrimSpace(string(blob)), expected); err != nil {
		return domain.Error(err, "update held ref failed", slog.String("client", client))
	}
	return nil
}
