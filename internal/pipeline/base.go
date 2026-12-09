package pipeline

import (
	"crypto/sha256"
	"encoding/hex"
	"log/slog"

	"claude-memory-sync/internal/domain"
)

const BaseAbsent = "absent"

func ContentSHA256(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

func validateBase(f File) error {
	if f.BaseSHA256 == nil || *f.BaseSHA256 == BaseAbsent {
		return nil
	}
	base := *f.BaseSHA256
	raw, err := hex.DecodeString(base)
	if err != nil || len(raw) != sha256.Size || hex.EncodeToString(raw) != base {
		return domain.Error(domain.ErrValidation, "base_sha256 must be absent or 64 lowercase hex characters", slog.String("target_path", f.TargetPath))
	}
	return nil
}

func checkDeletion(f File, storedDelete bool) error {
	if f.Delete && !storedDelete {
		return domain.Error(domain.ErrValidation, "a revision cannot add a deletion", slog.String("target_path", f.TargetPath))
	}
	if !f.Delete && storedDelete {
		return domain.Error(domain.ErrValidation, "a revision cannot write a file the proposal deletes", slog.String("target_path", f.TargetPath))
	}
	return nil
}

func carryStored(files, stored []File) ([]File, error) {
	bases := make(map[string]*string, len(stored))
	deleted := make(map[string]bool, len(stored))
	notes := make(map[string]string, len(stored))
	for _, f := range stored {
		bases[f.TargetPath] = f.BaseSHA256
		notes[f.TargetPath] = f.Note
		deleted[f.TargetPath] = f.Delete
	}
	kept := make([]File, 0, len(files)+len(stored))
	listed := make(map[string]bool, len(files))
	for _, f := range files {
		listed[f.TargetPath] = true
		if err := checkDeletion(f, deleted[f.TargetPath]); err != nil {
			return nil, err
		}
		if f.BaseSHA256 == nil {
			f.BaseSHA256 = bases[f.TargetPath]
		}
		if f.Note == "" {
			f.Note = notes[f.TargetPath]
		}
		kept = append(kept, f)
	}
	for _, f := range stored {
		if f.Delete && !listed[f.TargetPath] {
			kept = append(kept, f)
		}
	}
	return kept, nil
}
