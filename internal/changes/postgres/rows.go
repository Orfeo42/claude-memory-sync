package postgres

import (
	"encoding/json"
	"time"

	"claude-memory-sync/internal/changes"
	"claude-memory-sync/internal/domain"
)

type changeRow struct {
	ID        string     `db:"id"`
	RunID     string     `db:"run_id"`
	Flow      string     `db:"flow"`
	Kind      string     `db:"kind"`
	Reason    string     `db:"reason"`
	Summary   string     `db:"summary"`
	Paths     []byte     `db:"paths"`
	CommitSHA string     `db:"commit_sha"`
	CreatedAt time.Time  `db:"created_at"`
	UndoneAt  *time.Time `db:"undone_at"`
	UndoSHA   *string    `db:"undo_sha"`
}

type idArgs struct {
	ID string `db:"id"`
}

type createArgs struct {
	RunID     string `db:"run_id"`
	Flow      string `db:"flow"`
	Kind      string `db:"kind"`
	Reason    string `db:"reason"`
	Summary   string `db:"summary"`
	Paths     string `db:"paths"`
	CommitSHA string `db:"commit_sha"`
}

type undoArgs struct {
	ID      string `db:"id"`
	UndoSHA string `db:"undo_sha"`
}

type listArgs struct {
	RunID  *string    `db:"run_id"`
	Flow   *string    `db:"flow"`
	Undone *bool      `db:"undone"`
	Before *time.Time `db:"before"`
	Limit  int        `db:"limit"`
}

func (r changeRow) toChange() (changes.Change, error) {
	paths := []string{}
	if err := json.Unmarshal(r.Paths, &paths); err != nil {
		return changes.Change{}, domain.Error(err, "decode change paths")
	}
	return changes.Change{
		ID:        r.ID,
		RunID:     r.RunID,
		Flow:      r.Flow,
		Kind:      changes.Kind(r.Kind),
		Reason:    r.Reason,
		Summary:   r.Summary,
		Paths:     paths,
		CommitSHA: r.CommitSHA,
		CreatedAt: r.CreatedAt,
		UndoneAt:  r.UndoneAt,
		UndoSHA:   r.UndoSHA,
	}, nil
}
