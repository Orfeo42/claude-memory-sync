package repeats

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"regexp"
	"time"

	"claude-memory-sync/internal/atomicfile"
	"claude-memory-sync/internal/domain"
)

var idPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

type dismissals struct {
	Dismissed map[string]string `json:"dismissed"`
}

func (s *Service) Dismiss(ctx context.Context, id string) error {
	if err := checkRequest(ctx, id); err != nil {
		return domain.WrapError(err)
	}
	s.dismissing.Lock()
	defer s.dismissing.Unlock()

	state, err := s.readDismissed()
	if err != nil {
		return domain.WrapError(err)
	}
	if _, ok := state.Dismissed[id]; ok {
		return nil
	}
	state.Dismissed[id] = time.Now().UTC().Format(time.RFC3339)
	return domain.WrapError(s.writeDismissed(state))
}

func (s *Service) Restore(ctx context.Context, id string) error {
	if err := checkRequest(ctx, id); err != nil {
		return domain.WrapError(err)
	}
	s.dismissing.Lock()
	defer s.dismissing.Unlock()

	state, err := s.readDismissed()
	if err != nil {
		return domain.WrapError(err)
	}
	if _, ok := state.Dismissed[id]; !ok {
		return nil
	}
	delete(state.Dismissed, id)
	return domain.WrapError(s.writeDismissed(state))
}

func checkRequest(ctx context.Context, id string) error {
	if !idPattern.MatchString(id) {
		return domain.Error(domain.ErrValidation, "repeat candidate id is not valid")
	}
	return domain.WrapError(ctx.Err())
}

func (s *Service) readDismissed() (dismissals, error) {
	data, err := os.ReadFile(s.dismissedFile)
	if errors.Is(err, os.ErrNotExist) {
		return dismissals{Dismissed: map[string]string{}}, nil
	}
	if err != nil {
		return dismissals{}, domain.Error(err, "read dismissed repeats failed", slog.String("path", s.dismissedFile))
	}
	var state dismissals
	if err := json.Unmarshal(data, &state); err != nil {
		return dismissals{}, domain.Error(err, "decode dismissed repeats failed", slog.String("path", s.dismissedFile))
	}
	if state.Dismissed == nil {
		state.Dismissed = map[string]string{}
	}
	return state, nil
}

func (s *Service) writeDismissed(state dismissals) error {
	data, err := json.Marshal(state)
	if err != nil {
		return domain.Error(err, "encode dismissed repeats failed")
	}
	return domain.WrapError(atomicfile.Write(s.dismissedFile, data))
}
