package footprint

import (
	"time"

	"claude-memory-sync/internal/usage"
)

const UsageWindowDays = 30

type Project struct {
	Key        string `json:"key"`
	NotesBytes int64  `json:"notes_bytes"`
	Entries    int    `json:"entries"`

	Sessions         int `json:"sessions"`
	StartContextAvg  int `json:"start_context_avg"`
	TokensPerSession int `json:"tokens_per_session"`
}

type RuleEntry struct {
	Path      string   `json:"path"`
	Name      string   `json:"name"`
	Bytes     int      `json:"bytes"`
	AppliesTo []string `json:"applies_to,omitempty"`
}

type Global struct {
	InstructionsBytes       int      `json:"instructions_bytes"`
	RulesUnconditionalBytes int      `json:"rules_unconditional_bytes"`
	RulesScopedBytes        int      `json:"rules_scoped_bytes"`
	RulesUnconditional      []string `json:"rules_unconditional"`
	RulesScoped             []string `json:"rules_scoped"`
	Skills                  int      `json:"skills"`

	UnconditionalRules []RuleEntry `json:"unconditional_rules"`
	ScopedRules        []RuleEntry `json:"scoped_rules"`
}

type Report struct {
	GeneratedAt time.Time `json:"generated_at"`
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
