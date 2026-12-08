package footprint

import (
	"time"

	"claude-memory-sync/internal/usage"
)

const (
	MemoryLinesLimit = 200
	MemoryBytesLimit = 25600
	WarnPct          = 80
	UsageWindowDays  = 30
)

type Limits struct {
	MemoryLines int `json:"memory_lines"`
	MemoryBytes int `json:"memory_bytes"`
	WarnPct     int `json:"warn_pct"`
}

type Project struct {
	Key         string `json:"key"`
	MemoryLines int    `json:"memory_lines"`
	MemoryBytes int    `json:"memory_bytes"`
	Entries     int    `json:"entries"`
	PctOfLimit  int    `json:"pct_of_limit"`

	Sessions         int `json:"sessions"`
	StartContextAvg  int `json:"start_context_avg"`
	TokensPerSession int `json:"tokens_per_session"`
}

type Global struct {
	ClaudeMDBytes           int      `json:"claude_md_bytes"`
	RulesUnconditionalBytes int      `json:"rules_unconditional_bytes"`
	RulesScopedBytes        int      `json:"rules_scoped_bytes"`
	RulesUnconditional      []string `json:"rules_unconditional"`
	RulesScoped             []string `json:"rules_scoped"`
	Skills                  int      `json:"skills"`
}

type Report struct {
	GeneratedAt time.Time `json:"generated_at"`
	Limits      Limits    `json:"limits"`
	Projects    []Project `json:"projects"`
	Global      Global    `json:"global"`

	UsageWindowDays int    `json:"usage_window_days"`
	UsageSince      string `json:"usage_since"`
}

func (r *Report) AddUsage(totals usage.Totals) {
	r.UsageWindowDays = UsageWindowDays
	r.UsageSince = totals.Since
	for i := range r.Projects {
		tokens, ok := totals.Projects[r.Projects[i].Key]
		if !ok || tokens.Sessions == 0 {
			continue
		}
		r.Projects[i].Sessions = tokens.Sessions
		r.Projects[i].StartContextAvg = tokens.StartContext / tokens.Sessions
		r.Projects[i].TokensPerSession = (tokens.Input + tokens.CacheWrite + tokens.CacheRead + tokens.Output) / tokens.Sessions
	}
}
