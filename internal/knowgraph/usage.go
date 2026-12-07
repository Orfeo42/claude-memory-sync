package knowgraph

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/usage"
)

//go:generate go tool moq -out usage_mock.go . UsageSource:MockUsageSource

const (
	UsageWindowDays = 90
	forgetAgeDays   = 90
	forgetLimit     = 50
	feedbackType    = "feedback"
)

type UsageSource interface {
	Load(ctx context.Context, now time.Time, windowDays int) (usage.Totals, error)
}

func (s *Store) overlayUsage(ctx context.Context, b *built, now time.Time) usage.Totals {
	totals, err := s.usage.Load(ctx, now, UsageWindowDays)
	if err != nil {
		domain.LogWarn(ctx, "graph usage unavailable", err)
		return usage.Totals{}
	}

	for i := range b.nodes {
		if used, ok := totals.Paths[b.nodes[i].ID]; ok {
			b.nodes[i].Uses = used.Uses
			b.nodes[i].LastUsed = used.LastUsed
		}
	}
	return totals
}

func (s *Store) ForgetCandidates(ctx context.Context) ([]Node, error) {
	snap, err := s.current(ctx)
	if err != nil {
		return nil, err
	}
	now := s.now()
	b := buildGraph(snap.Files)
	totals := s.overlayUsage(ctx, &b, now)
	return append([]Node{}, forgetCandidates(b.nodes, totals, now)...), nil
}

func forgetCandidates(nodes []Node, totals usage.Totals, now time.Time) []Node {
	complete := totals.Since != "" && totals.Since <= now.UTC().AddDate(0, 0, -UsageWindowDays).Format(usage.DayLayout)
	if !complete {
		return nil
	}

	oldest := now.AddDate(0, 0, -forgetAgeDays).Unix()
	var candidates []Node
	for _, node := range nodes {
		if node.Kind == KindMemory && node.Type != feedbackType && node.Uses == 0 && node.InDegree == 0 && node.LastCommit < oldest {
			candidates = append(candidates, node)
		}
	}

	slices.SortStableFunc(candidates, func(x, y Node) int {
		return cmp.Or(cmp.Compare(x.LastCommit, y.LastCommit), strings.Compare(x.ID, y.ID))
	})
	return candidates
}

func (o *Overview) addForget(candidates []Node) {
	o.Counts.ForgetCandidates = len(candidates)
	for _, node := range candidates[:min(len(candidates), forgetLimit)] {
		o.ForgetCandidates = append(o.ForgetCandidates, nodeRef(node))
	}
}
