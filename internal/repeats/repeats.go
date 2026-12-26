package repeats

import (
	"context"
	"time"

	"claude-memory-sync/internal/extractstore"
	"claude-memory-sync/internal/sessionextract"
)

type Kind string

const (
	KindError    Kind = "error"
	KindSequence Kind = "sequence"
)

type Candidate struct {
	ID        string    `json:"id"`
	Kind      Kind      `json:"kind"`
	Pattern   string    `json:"pattern"`
	Example   string    `json:"example"`
	Count     int       `json:"count"`
	Sessions  int       `json:"sessions"`
	Projects  []string  `json:"projects"`
	Machines  []string  `json:"machines"`
	FirstAt   time.Time `json:"first_at"`
	LastAt    time.Time `json:"last_at"`
	Dismissed bool      `json:"dismissed"`
}

type Place struct {
	SessionID string    `json:"session_id"`
	Machine   string    `json:"machine"`
	Project   string    `json:"project"`
	Log       string    `json:"log"`
	Entry     int       `json:"entry"`
	Time      time.Time `json:"time"`
	Text      string    `json:"text"`
	Command   string    `json:"command"`
}

type Detail struct {
	Candidate
	Places []Place `json:"places"`
}

type Query struct {
	Kind        Kind
	Project     string
	Dismissed   bool
	MinSessions int
	Offset      int
	Limit       int
}

type Listing struct {
	Candidates   []Candidate `json:"candidates"`
	Total        int         `json:"total"`
	Projects     []string    `json:"projects"`
	SessionsRead int         `json:"sessions_read"`
	MinSessions  int         `json:"min_sessions"`
}

type Source interface {
	Logs(ctx context.Context) ([]extractstore.LogRef, error)
	ReadLog(ctx context.Context, ref extractstore.LogRef) ([]sessionextract.Entry, error)
}

//go:generate go tool moq -out repeats_mock.go . Source:MockSource
