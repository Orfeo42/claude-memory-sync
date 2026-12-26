package dream

import (
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"time"

	"claude-memory-sync/internal/atomicfile"
	"claude-memory-sync/internal/domain"
)

const SkillsReviewFile = "skills-review.json"

type skillsReview struct {
	ReviewedAt time.Time `json:"reviewed_at"`
}

func LoadSkillsReview(path string) (time.Time, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, domain.Error(err, "read skills review file failed", slog.String("path", path))
	}

	var state skillsReview
	if err := json.Unmarshal(data, &state); err != nil {
		return time.Time{}, domain.Error(err, "decode skills review file failed", slog.String("path", path))
	}
	return state.ReviewedAt, nil
}

func SaveSkillsReview(path string, at time.Time) error {
	data, err := json.Marshal(skillsReview{ReviewedAt: at.UTC()})
	if err != nil {
		return domain.Error(err, "encode skills review file failed")
	}
	return atomicfile.Write(path, data)
}
