package changes

import (
	"time"

	"claude-memory-sync/internal/domain"
)

type Kind string

const (
	KindMerged    Kind = "merged"
	KindMoved     Kind = "moved"
	KindLifted    Kind = "lifted"
	KindArchived  Kind = "archived"
	KindRewritten Kind = "rewritten"
	KindTopics    Kind = "topics"
	KindFacts     Kind = "facts"
	KindLearned   Kind = "learned"
)

func ParseKind(s string) (Kind, error) {
	switch kind := Kind(s); kind {
	case KindMerged, KindMoved, KindLifted, KindArchived, KindRewritten, KindTopics, KindFacts, KindLearned:
		return kind, nil
	default:
		return "", domain.Error(domain.ErrValidation, "unknown change kind")
	}
}

type Change struct {
	ID        string     `json:"id"`
	RunID     string     `json:"run_id"`
	Flow      string     `json:"flow"`
	Kind      Kind       `json:"kind"`
	Reason    string     `json:"reason"`
	Summary   string     `json:"summary"`
	Paths     []string   `json:"paths"`
	CommitSHA string     `json:"commit_sha"`
	CreatedAt time.Time  `json:"created_at"`
	UndoneAt  *time.Time `json:"undone_at,omitempty"`
	UndoSHA   *string    `json:"undo_sha,omitempty"`
}

type NewChange struct {
	RunID     string
	Flow      string
	Kind      Kind
	Reason    string
	Summary   string
	Paths     []string
	CommitSHA string
}

type ListFilter struct {
	RunID  *string
	Flow   *string
	Undone *bool
	Before *time.Time
	Limit  int
}

type Undo struct {
	ID      string
	UndoSHA string
}
