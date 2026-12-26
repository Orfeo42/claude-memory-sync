package repeats

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/extractstore"
)

const (
	minimumSessions = 2
	maxPlaces       = 20
	maxReads        = 2
)

type Service struct {
	source        Source
	dismissedFile string

	refreshing chan struct{}
	logs       map[logKey]*findings
	index      *index

	dismissing sync.Mutex
}

type logKey struct {
	session extractstore.Key
	log     string
}

type findings struct {
	size    int64
	modTime time.Time
	errors  []occurrence
	steps   []step
}

func New(source Source, dismissedFile string) *Service {
	return &Service{
		source:        source,
		dismissedFile: dismissedFile,
		refreshing:    make(chan struct{}, 1),
		logs:          map[logKey]*findings{},
	}
}

func (s *Service) Warm(ctx context.Context) error {
	_, err := s.refresh(ctx)
	return domain.WrapError(err)
}

func (s *Service) List(ctx context.Context, query Query) (Listing, error) {
	current, err := s.refresh(ctx)
	if err != nil {
		return Listing{}, domain.WrapError(err)
	}
	dismissed, err := s.readDismissed()
	if err != nil {
		return Listing{}, domain.WrapError(err)
	}

	minSessions := max(query.MinSessions, minimumSessions)
	matched := []Candidate{}
	projects := []string{query.Project}
	for id, detail := range current.details {
		candidate := detail.Candidate
		_, candidate.Dismissed = dismissed.Dismissed[id]
		if candidate.Sessions < minSessions {
			continue
		}
		projects = append(projects, candidate.Projects...)
		if candidate.Dismissed != query.Dismissed || (query.Kind != "" && candidate.Kind != query.Kind) {
			continue
		}
		if query.Project == "" || slices.Contains(candidate.Projects, query.Project) {
			matched = append(matched, candidate)
		}
	}
	slices.SortFunc(matched, compareCandidates)
	slices.Sort(projects)

	return Listing{
		Candidates:   page(matched, query.Offset, query.Limit),
		Total:        len(matched),
		Projects:     slices.DeleteFunc(slices.Compact(projects), func(name string) bool { return name == "" }),
		SessionsRead: current.sessions,
		MinSessions:  minSessions,
	}, nil
}

func compareCandidates(a, b Candidate) int {
	return cmp.Or(
		cmp.Compare(b.Sessions, a.Sessions),
		cmp.Compare(len(b.Projects), len(a.Projects)),
		cmp.Compare(b.Count, a.Count),
		strings.Compare(a.ID, b.ID),
	)
}

func page(candidates []Candidate, offset, limit int) []Candidate {
	rest := candidates[min(max(offset, 0), len(candidates)):]
	if limit > 0 && limit < len(rest) {
		return rest[:limit]
	}
	return rest
}

func (s *Service) Get(ctx context.Context, id string, minSessions int) (Detail, error) {
	current, err := s.refresh(ctx)
	if err != nil {
		return Detail{}, domain.WrapError(err)
	}
	found, ok := current.details[id]
	if !ok || found.Sessions < max(minSessions, minimumSessions) {
		return Detail{}, domain.Error(domain.ErrNotFound, "repeat candidate not found", slog.String("id", id))
	}
	dismissed, err := s.readDismissed()
	if err != nil {
		return Detail{}, domain.WrapError(err)
	}

	detail := *found
	detail.Places = slices.Clone(found.Places)
	_, detail.Dismissed = dismissed.Dismissed[id]
	return detail, nil
}

func (s *Service) refresh(ctx context.Context) (*index, error) {
	select {
	case s.refreshing <- struct{}{}:
	case <-ctx.Done():
		return nil, domain.WrapError(ctx.Err())
	}
	defer func() { <-s.refreshing }()

	refs, err := s.source.Logs(ctx)
	if err != nil {
		return nil, domain.Error(err, "list session logs failed")
	}

	next, pending := s.unchanged(refs)
	changed := len(next) != len(s.logs)
	for i, read := range s.readLogs(ctx, pending) {
		if read != nil {
			next[logKey{session: pending[i].Key, log: pending[i].Log}] = read
			changed = true
		}
	}

	s.logs = next
	if changed || s.index == nil {
		s.index = buildIndex(next)
	}
	if err := ctx.Err(); err != nil {
		return nil, domain.WrapError(err)
	}
	return s.index, nil
}

func (s *Service) unchanged(refs []extractstore.LogRef) (map[logKey]*findings, []extractstore.LogRef) {
	next := make(map[logKey]*findings, len(refs))
	var pending []extractstore.LogRef
	for _, ref := range refs {
		key := logKey{session: ref.Key, log: ref.Log}
		known, ok := s.logs[key]
		if ok && known.size == ref.Size && known.modTime.Equal(ref.ModTime) {
			next[key] = known
			continue
		}
		pending = append(pending, ref)
	}
	return next, pending
}

func (s *Service) readLogs(ctx context.Context, refs []extractstore.LogRef) []*findings {
	read := make([]*findings, len(refs))
	var group errgroup.Group
	group.SetLimit(maxReads)
	for i, ref := range refs {
		group.Go(func() error {
			read[i] = s.readLog(ctx, ref)
			return nil
		})
	}
	_ = group.Wait()
	return read
}

func (s *Service) readLog(ctx context.Context, ref extractstore.LogRef) *findings {
	if ctx.Err() != nil {
		return nil
	}
	entries, err := s.source.ReadLog(ctx, ref)
	if err != nil {
		if !errors.Is(err, domain.ErrNotFound) && ctx.Err() == nil {
			domain.LogWarn(ctx, "read session log for repeats failed", err,
				slog.String("project", ref.Key.Project),
				slog.String("session", ref.Key.Session),
				slog.String("log", ref.Log))
		}
		return nil
	}
	return &findings{size: ref.Size, modTime: ref.ModTime, errors: errorsIn(entries), steps: stepsIn(entries)}
}
