package lessons

import (
	"context"
	"time"

	"claude-memory-sync/internal/extractstore"
	"claude-memory-sync/internal/sessionextract"
)

type Category string

const (
	CategoryUser    Category = "user"
	CategoryAnswer  Category = "final answer"
	CategoryBetween Category = "between steps"
)

type Passage struct {
	Category Category
	Text     string
}

type Source interface {
	Logs(ctx context.Context) ([]extractstore.LogRef, error)
	ReadLog(ctx context.Context, ref extractstore.LogRef) ([]sessionextract.Entry, error)
}

type PlacedPassage struct {
	At   time.Time
	Text string
}

type Batch struct {
	Project  string
	Text     string
	Passages []PlacedPassage
	Sessions int
	Read     map[string]time.Time
}

type Planned struct {
	Batches    []Batch
	Unreadable int
	Empty      map[string]time.Time
}

type Lesson struct {
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Type        string    `json:"type"`
	Evidence    string    `json:"evidence"`
	Text        string    `json:"text"`
	SaidAt      time.Time `json:"-"`
}

type Dropped struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

type Parsed struct {
	Lessons []Lesson
	Dropped []Dropped
}
