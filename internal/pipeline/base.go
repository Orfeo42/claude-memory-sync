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

func keepStoredBases(files, stored []File) []File {
	bases := make(map[string]*string, len(stored))
	for _, f := range stored {
		bases[f.TargetPath] = f.BaseSHA256
	}
	kept := make([]File, 0, len(files))
	for _, f := range files {
		if f.BaseSHA256 == nil {
			f.BaseSHA256 = bases[f.TargetPath]
		}
		kept = append(kept, f)
	}
	return kept
}
