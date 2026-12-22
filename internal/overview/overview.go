package overview

import (
	"context"
	"time"

	"claude-memory-sync/internal/changes"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/runs"
)

type HeldFile struct {
	Machine string `json:"machine"`
	Path    string `json:"path"`
	Reason  string `json:"reason"`
}

type Attention struct {
	PendingProposals     int        `json:"pending_proposals"`
	FailedRuns           []runs.Run `json:"failed_runs"`
	HeldFiles            []HeldFile `json:"held_files"`
	MachinesWithoutToken []string   `json:"machines_without_token"`
	BrokenLinks          int        `json:"broken_links"`
	Total                int        `json:"total"`
}

type Flow struct {
	Name    string     `json:"name"`
	Running bool       `json:"running"`
	LastRun *runs.Run  `json:"last_run"`
	NextRun *time.Time `json:"next_run"`
}

type Machine struct {
	Name        string     `json:"name"`
	LastPush    *time.Time `json:"last_push"`
	Conflict    string     `json:"conflict"`
	ActiveToken bool       `json:"active_token"`
	HeldFiles   int        `json:"held_files"`
}

type Store struct {
	Files             int `json:"files"`
	Topics            int `json:"topics"`
	Projects          int `json:"projects"`
	Bytes             int `json:"bytes"`
	AlwaysLoadedBytes int `json:"always_loaded_bytes"`
}

type Overview struct {
	GeneratedAt   time.Time        `json:"generated_at"`
	Attention     Attention        `json:"attention"`
	Flows         []Flow           `json:"flows"`
	Machines      []Machine        `json:"machines"`
	Store         Store            `json:"store"`
	LatestChanges []changes.Change `json:"latest_changes"`
}

type Service struct{}

func (s Service) Build(_ context.Context, _ time.Time) (Overview, error) {
	return Overview{}, domain.Error(domain.ErrInternal, "overview is not implemented")
}
